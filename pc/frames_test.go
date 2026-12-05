package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// 테스트 동안만 축소 단계를 바꿈 (끝나면 원본 그대로로 되돌림)
func withFrameShift(t *testing.T, sh uint32) {
	t.Helper()
	old := frameShift.Swap(sh)
	dropFrames()
	t.Cleanup(func() {
		frameShift.Store(old)
		dropFrames()
	})
}

// 프레임 한 장을 키 outH 로 그림 (render 와 같은 방식: 원본 좌표로 sample)
func drawFrameAt(f *Sprite, outH int) *image.NRGBA {
	base := float64(outH) / float64(f.H)
	outW := int(float64(f.W)*base + 0.5)
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for py := 0; py < outH; py++ {
		for px := 0; px < outW; px++ {
			c := sample(f, (float64(px)+0.5)/base-0.5, (float64(py)+0.5)/base-0.5)
			o := out.PixOffset(px, py)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = clampB(c[2]), clampB(c[1]), clampB(c[0]), clampB(c[3]) // premultiplied 그대로 비교
		}
	}
	return out
}

// 기준 그림: 화면 한 칸이 덮는 원본 넓이를 8×8 번 찍어 평균 (가장 정확한 축소)
func drawFrameExact(full *Sprite, outH int) *image.NRGBA {
	base := float64(outH) / float64(full.H)
	outW := int(float64(full.W)*base + 0.5)
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	const n = 8
	for py := 0; py < outH; py++ {
		for px := 0; px < outW; px++ {
			var acc [4]float64
			for j := 0; j < n; j++ {
				for i := 0; i < n; i++ {
					x := int((float64(px) + (float64(i)+0.5)/n) / base)
					y := int((float64(py) + (float64(j)+0.5)/n) / base)
					if x < 0 || y < 0 || x >= full.W || y >= full.H {
						continue
					}
					o := (y*full.W + x) * 4
					for k := 0; k < 4; k++ {
						acc[k] += float64(full.Pix[o+k])
					}
				}
			}
			o := out.PixOffset(px, py)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = uint8(acc[2]/(n*n)+0.5), uint8(acc[1]/(n*n)+0.5), uint8(acc[0]/(n*n)+0.5), uint8(acc[3]/(n*n)+0.5)
		}
	}
	return out
}

func meanAbsDiff(a, b *image.NRGBA) float64 {
	var s float64
	for i := range a.Pix {
		s += math.Abs(float64(a.Pix[i]) - float64(b.Pix[i]))
	}
	return s / float64(len(a.Pix))
}

// 필요할 때만 풀고, 줄여서 들고 있는지
func TestFramesLazy(t *testing.T) {
	withFrameShift(t, 2)
	loadSeq("idle")
	loadSeq("walk")
	if n, b := frameStats(); n != 0 || b != 0 {
		t.Fatalf("읽기만 했는데 벌써 풀려 있음: %d장 %d바이트", n, b)
	}
	f := seqs["idle"][0]
	if f.W != 480 || f.H != 600 || f.Pix != nil {
		t.Fatalf("프레임 크기 %dx%d, Pix %d", f.W, f.H, len(f.Pix))
	}
	if c := sample(f, 240, 250); c[3] < 200 { // 머리 한가운데는 불투명
		t.Fatalf("머리 가운데가 비어 있음: %v", c)
	}
	n, b := frameStats()
	if n != 1 || b != 120*150*4 {
		t.Fatalf("한 장만 1/4 크기로 풀려야 함: %d장 %d바이트", n, b)
	}
	if c := sample(f, -5, -5); c[3] != 0 {
		t.Fatal("그림 밖은 투명해야 함")
	}
}

// 화면 크기에 맞는 축소 단계
func TestFrameDetail(t *testing.T) {
	loadSeq("idle")
	old := frameShift.Load()
	defer func() { frameShift.Store(old); dropFrames() }()
	for _, c := range []struct {
		canvasH int
		want    uint32
	}{{112, 2}, {150, 2}, {202, 1}, {304, 1}, {405, 0}, {60, 3}} {
		setFrameDetail(float64(c.canvasH) * 0.98)
		if got := frameShift.Load(); got != c.want {
			t.Errorf("캔버스 %dpx: 단계 %d, 기대 %d", c.canvasH, got, c.want)
		}
	}
}

// 줄인 그림으로 그려도 화면에서는 예전(원본에서 바로 찍기)보다 기준 그림에 가까워야 함
func TestFrameMipQuality(t *testing.T) {
	loadSeq("idle")
	loadSeq("laugh")
	dir := os.Getenv("WOO_PREVIEW_DIR") // 정해 두면 비교 그림을 저장
	for _, c := range []struct {
		outH  int
		shift uint32
	}{{110, 2}, {147, 2}, {198, 1}} {
		for _, name := range []string{"idle", "laugh"} {
			f := seqs[name][0]
			frameShift.Store(0)
			dropFrames()
			exact := drawFrameExact(fullFrame(f), c.outH)
			before := drawFrameAt(f, c.outH)
			frameShift.Store(c.shift)
			dropFrames()
			after := drawFrameAt(f, c.outH)
			eb, ea := meanAbsDiff(before, exact), meanAbsDiff(after, exact)
			t.Logf("%s 키 %dpx: 예전 오차 %.2f → 지금 %.2f (1/%d 로 보관)", name, c.outH, eb, ea, 1<<c.shift)
			if ea > eb*1.05 {
				t.Errorf("%s 키 %dpx: 줄인 그림이 예전보다 나빠짐 (%.2f > %.2f)", name, c.outH, ea, eb)
			}
			if dir != "" {
				savePreview(t, filepath.Join(dir, name+"_"+itoa(c.outH)+".png"), before, after, exact)
			}
		}
	}
	frameShift.Store(0)
	dropFrames()
}

// 한도를 넘으면 오래 안 쓴 것부터 버리고, 버린 것도 다시 쓰면 다시 풀림
func TestFrameBudget(t *testing.T) {
	withFrameShift(t, 0)
	for _, n := range []string{"idle", "walk", "laugh", "sit"} {
		loadSeq(n)
	}
	one := 480 * 600 * 4
	oldBudget := frameBudget
	frameBudget = one * 6
	defer func() { frameBudget = oldBudget }()
	first := seqs["idle"][0]
	total := 0
	for _, n := range []string{"idle", "walk", "laugh", "sit"} {
		for _, f := range seqs[n] {
			frameClock.Add(3)
			sample(f, 240, 300)
			total++
			if _, b := frameStats(); b > frameBudget {
				t.Fatalf("한도 초과: %d > %d", b, frameBudget)
			}
		}
	}
	if total <= 6 {
		t.Skip("프레임이 너무 적어 확인할 수 없음")
	}
	if first.lazy.mip.Load() != nil {
		t.Fatal("가장 오래된 프레임이 그대로 남아 있음")
	}
	if c := sample(first, 240, 250); c[3] < 200 {
		t.Fatal("버린 프레임을 다시 못 풂")
	}
}

// 모든 동작을 한 번씩 다 그린 뒤의 메모리: 예전(원본 그대로 전부) 대비
func TestFrameMemory(t *testing.T) {
	withFrameShift(t, 2) // 작게·보통 크기(100% 화면)에서 쓰는 단계
	names := []string{"walk", "idle", "blink", "laugh", "sit", "sitblink", "sleep", "eat", "eat_milk", "eat_cake", "shy", "punish", "st_surprise", "st_lounge", "st_cry", "st_me", "st_bow", "wave",
		"clap", "cheer", "heart", "angry", "dance", "huh", "v", "thumb", "sing", "no", "flower", "yum", "what", "cute"}
	frames, before := 0, 0
	for _, n := range names {
		loadSeq(n)
		for _, f := range seqs[n] {
			sample(f, 240, 300)
			frames++
			before += f.W * f.H * 4
		}
	}
	_, after := frameStats()
	t.Logf("프레임 %d장: 예전 %.0f MB → 지금 %.1f MB", frames, float64(before)/(1<<20), float64(after)/(1<<20))
	if after*8 > before {
		t.Fatalf("기대만큼 줄지 않음: %d → %d", before, after)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// 예전 · 지금 · 기준 그림을 나란히 (4배 확대, 밝은 바탕)
func savePreview(t *testing.T, path string, imgs ...*image.NRGBA) {
	const z = 4
	w, h := imgs[0].Rect.Dx(), imgs[0].Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w*z*len(imgs), h*z))
	for i, im := range imgs {
		for y := 0; y < h*z; y++ {
			for x := 0; x < w*z; x++ {
				o := im.PixOffset(x/z, y/z)
				a := float64(im.Pix[o+3]) / 255
				bg := 236.0 * (1 - a)
				out.SetNRGBA(i*w*z+x, y, color.NRGBA{uint8(float64(im.Pix[o]) + bg), uint8(float64(im.Pix[o+1]) + bg), uint8(float64(im.Pix[o+2]) + bg), 255})
			}
		}
	}
	fp, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fp.Close()
	png.Encode(fp, out)
}
