package main

// 프레임 보관 (메모리 절약)
//
// 예전에는 프레임 240장을 원본 크기(480×600)로 모두 풀어 들고 있어서 메모리를 300MB 가까이 썼습니다.
// 지금은
//   ① 처음 그릴 때 그 프레임만 풀고 (시작도 빨라짐)
//   ② 화면에 보이는 크기에 맞춰 1/2 · 1/4 · 1/8 로 줄여서 들고 있고 (블록 평균이라 그림도 덜 자글거림)
//   ③ 그래도 많아지면 오래 안 쓴 것부터 버립니다 (다시 필요하면 다시 풉니다).
// 좌표는 전부 원본 크기 기준 그대로라서 그리는 쪽 코드(sample 을 부르는 곳)는 바뀐 것을 몰라도 됩니다.

import (
	"cmp"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// 줄여서 들고 있는 프레임 한 장
type frameMip struct {
	w, h  int
	shift uint    // 원본을 2^shift 로 나눈 크기
	pix   []uint8 // premultiplied BGRA
}

// 프레임 한 장의 보관 상태 (Sprite.lazy)
type lazyFrame struct {
	path string
	mip  atomic.Pointer[frameMip] // nil = 아직 안 풀었거나 버림
	used atomic.Uint32            // 마지막으로 쓴 때 (frameClock)
}

const maxFrameShift = 3 // 1/8 까지 (480×600 이 딱 나눠지는 한도)

var (
	frameMu     sync.Mutex
	frameSet    = map[*lazyFrame]struct{}{} // 모든 프레임 (frameMu)
	frameBytes  int                         // 지금 들고 있는 픽셀 바이트 (frameMu)
	frameSrcH   = 600                       // 원본 프레임 키
	frameShift  atomic.Uint32               // 새로 풀 때 쓸 축소 단계 (0 = 원본 그대로: 테스트 기본값)
	frameClock  atomic.Uint32               // tick 마다 +1
	frameBudget = 48 << 20                  // 이보다 많이 들고 있으면 오래 안 쓴 것부터 버림 (크게 + 고배율 화면일 때만 닿음)
)

// 동작 하나의 프레임 목록 만들기. 그림은 여기서 풀지 않고 크기만 읽어 둠
func loadSeq(name string) {
	frameMu.Lock()
	for _, s := range seqs[name] { // 다시 읽는 경우: 예전 것 정리
		if s.lazy != nil {
			if m := s.lazy.mip.Load(); m != nil {
				frameBytes -= len(m.pix)
			}
			delete(frameSet, s.lazy)
		}
	}
	frameMu.Unlock()
	seqs[name] = nil
	for k := 0; ; k++ {
		p := fmt.Sprintf("frames/%s_%d.png", name, k)
		f, err := frameFS.Open(p)
		if err != nil {
			break
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			panic(err)
		}
		lf := &lazyFrame{path: p}
		frameMu.Lock()
		frameSet[lf] = struct{}{}
		frameSrcH = cfg.Height
		frameMu.Unlock()
		seqs[name] = append(seqs[name], &Sprite{W: cfg.Width, H: cfg.Height, lazy: lf})
	}
}

// 그릴 그림 얻기 (없으면 지금 풂). 여러 고루틴에서 불러도 됨: 받은 그림은 버려져도 그대로 쓸 수 있음
func (lf *lazyFrame) get() *frameMip {
	if c := frameClock.Load(); lf.used.Load() != c {
		lf.used.Store(c)
	}
	if m := lf.mip.Load(); m != nil {
		return m
	}
	return lf.load()
}

func (lf *lazyFrame) load() *frameMip {
	frameMu.Lock()
	defer frameMu.Unlock()
	if m := lf.mip.Load(); m != nil {
		return m
	}
	m := decodeFrame(lf.path, uint(frameShift.Load()))
	lf.mip.Store(m)
	frameBytes += len(m.pix)
	if frameBytes > frameBudget {
		trimFramesLocked(lf)
	}
	return m
}

// 오래 안 쓴 프레임부터 버려서 한도의 3/4 까지 줄임 (방금 쓴 것과 keep 은 남김)
func trimFramesLocked(keep *lazyFrame) {
	now := frameClock.Load()
	type ent struct {
		lf  *lazyFrame
		age uint32
		n   int
	}
	var es []ent
	for lf := range frameSet {
		if m := lf.mip.Load(); m != nil && lf != keep {
			es = append(es, ent{lf, now - lf.used.Load(), len(m.pix)})
		}
	}
	slices.SortFunc(es, func(a, b ent) int { return cmp.Compare(b.age, a.age) })
	for _, e := range es {
		if frameBytes <= frameBudget*3/4 || e.age < 2 {
			break
		}
		e.lf.mip.Store(nil)
		frameBytes -= e.n
	}
}

// 화면에 그려지는 키(px)에 맞는 축소 단계 고르기: 줄인 그림이 화면 크기보다 작아지지 않는 가장 큰 단계.
// 단계가 바뀌면 들고 있던 그림을 모두 버림 (필요한 것부터 새 크기로 다시 풂)
func setFrameDetail(dispH float64) {
	frameMu.Lock()
	srcH := frameSrcH
	frameMu.Unlock()
	sh := uint32(0)
	for s := uint32(maxFrameShift); s > 0; s-- {
		if float64(srcH>>s) >= dispH {
			sh = s
			break
		}
	}
	if frameShift.Swap(sh) == sh {
		return
	}
	dropFrames()
}

func dropFrames() {
	frameMu.Lock()
	for lf := range frameSet {
		lf.mip.Store(nil)
	}
	dropped := frameBytes
	frameBytes = 0
	frameMu.Unlock()
	if dropped >= 8<<20 { // 큰 그림을 들고 있었을 때만 바로 돌려줌 (크기를 바꿨을 때)
		go debug.FreeOSMemory()
	}
}

// 시작하면서 그림들을 풀 때 잠깐 쓴 메모리를 조금 뒤에 윈도우에 돌려줌 (그냥 두면 한참 뒤에야 돌아감)
func releaseStartupMemory() {
	go func() {
		time.Sleep(15 * time.Second)
		debug.FreeOSMemory()
	}()
}

// 지금 들고 있는 프레임 수 · 바이트 (테스트 · 확인용)
func frameStats() (n, bytes int) {
	frameMu.Lock()
	defer frameMu.Unlock()
	for lf := range frameSet {
		if lf.mip.Load() != nil {
			n++
		}
	}
	return n, frameBytes
}

// 수첩 그림처럼 원본 해상도가 필요한 곳에서 씀 (보관하지 않음)
func fullFrame(s *Sprite) *Sprite {
	if s.lazy == nil {
		return s
	}
	m := decodeFrame(s.lazy.path, 0)
	return &Sprite{W: s.W, H: s.H, Pix: m.pix, Seq: s.Seq, Anc: s.Anc}
}

func decodeNRGBA(r io.Reader) *image.NRGBA {
	img, err := png.Decode(r)
	if err != nil {
		panic(err)
	}
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	n := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(n, n.Bounds(), img, b.Min, draw.Src)
	return n
}

// PNG 하나를 풀어 premultiplied BGRA 로. shift > 0 이면 2^shift 칸씩 평균 내어 줄임
func decodeFrame(path string, shift uint) *frameMip {
	f, err := frameFS.Open(path)
	if err != nil {
		panic(err)
	}
	src := decodeNRGBA(f)
	f.Close()
	W, H := src.Rect.Dx(), src.Rect.Dy()
	if shift == 0 {
		return &frameMip{w: W, h: H, pix: premultiply(src)}
	}
	n := 1 << shift
	w, h := (W+n-1)>>shift, (H+n-1)>>shift
	pix := make([]uint8, w*h*4)
	area := uint32(n * n)
	den := area * 255
	for y := 0; y < h; y++ {
		y1 := min((y+1)<<shift, H)
		for x := 0; x < w; x++ {
			x1 := min((x+1)<<shift, W)
			var sb, sg, sr, sa uint32
			for yy := y << shift; yy < y1; yy++ {
				row := src.Pix[yy*src.Stride:]
				for xx := x << shift; xx < x1; xx++ {
					o := xx * 4
					a := uint32(row[o+3])
					if a == 0 {
						continue
					}
					sr += uint32(row[o]) * a
					sg += uint32(row[o+1]) * a
					sb += uint32(row[o+2]) * a
					sa += a
				}
			}
			if sa == 0 {
				continue
			}
			o := (y*w + x) * 4
			pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8((sb+den/2)/den), uint8((sg+den/2)/den), uint8((sr+den/2)/den), uint8((sa+area/2)/area)
		}
	}
	return &frameMip{w: w, h: h, shift: shift, pix: pix}
}

func premultiply(src *image.NRGBA) []uint8 {
	W, H := src.Rect.Dx(), src.Rect.Dy()
	pix := make([]uint8, W*H*4)
	for y := 0; y < H; y++ {
		row := src.Pix[y*src.Stride:]
		out := pix[y*W*4:]
		for x := 0; x < W; x++ {
			o := x * 4
			R, G, B, A := float32(row[o]), float32(row[o+1]), float32(row[o+2]), row[o+3]
			k := float32(A) / 255
			out[o], out[o+1], out[o+2], out[o+3] = uint8(B*k+0.5), uint8(G*k+0.5), uint8(R*k+0.5), A
		}
	}
	return pix
}
