package main

// 새 버전 알림
//
// 버전 이름은 그대로 두고(1.2) "빌드 번호"로 새 빌드를 알아봅니다. 빌드 번호는 만든 시각을 10분 단위로 센 숫자
// (폰 앱의 버전 코드와 같은 방식)이고, build.py 가 exe 에 넣어 줍니다.
//
//   - 하루에 한 번쯤, 저장소에 올려 둔 작은 글 파일(version.json) 하나를 읽어 옵니다 (GET 한 번).
//     보내는 정보는 없습니다. 인터넷이 안 되면 조용히 넘어가고 나중에 다시 봅니다.
//   - 내 빌드보다 새 빌드가 올라와 있으면 말풍선·윈도우 알림으로 한 번 알려 주고,
//     메뉴 아래쪽에 "새 버전 받기"가 생깁니다.
//   - 파일을 받아 오거나 실행하지 않습니다. "새 버전 받기"는 브라우저로 받는 곳을 열어 줄 뿐이고,
//     그 주소는 프로그램 안에 고정되어 있습니다 (받아 온 파일에 적힌 주소는 쓰지 않음).
//   - 메뉴 → 알림 → "새 버전 알림"으로 끌 수 있습니다.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	updateManifestURL = "https://raw.githubusercontent.com/yungi1013-netizen/woottangi/main/version.json"
	updatePageURL     = "https://github.com/yungi1013-netizen/woottangi/releases/latest"

	updEvery    = 20 * time.Hour // 확인 간격 (하루에 한 번쯤)
	updRetry    = 3 * time.Hour  // 못 읽었을 때 다시 볼 때까지
	updNoteMax  = 90             // 소식 글자 수 한도
	idUpdateOn  = 1500
	idUpdateNow = 1501
	idUpdateGet = 1502
)

// 빌드 번호: build.py 가 -ldflags "-X main.appBuild=..." 로 넣음. 비어 있으면 개발용 빌드라 확인하지 않음
var appBuild = ""

var (
	updURL    = updateManifestURL // 테스트에서 바꿔 끼움
	updInbox  = make(chan updResult, 1)
	updNext   time.Time // 다음에 확인할 때 (비어 있으면 확인 안 함)
	updBusy   bool
	updManual bool // 메뉴에서 직접 누른 확인 (결과를 꼭 말해 줌)
	updClient = &http.Client{
		Timeout: 15 * time.Second,
		// 다른 주소로 넘기는 응답은 따라가지 않음
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

type updResult struct {
	build int64
	notes string
	err   error
}

func myBuild() int64 {
	n, err := strconv.ParseInt(appBuild, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// 빌드 번호 → 만든 날짜
func buildDate(b int64) string { return time.Unix(b*600, 0).Format("2006.01.02") }

// 메뉴 맨 아래 버전 줄
func versionLine() string {
	s := "우땅이 v" + appVersion
	if b := myBuild(); b != 0 {
		s += " (" + buildDate(b) + ")"
	}
	return s
}

// 소식 글 다듬기: 한 줄로, 너무 길면 자름
func cleanNotes(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsControl(r) || r == ' ' || r == ' ' }), " ")
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > updNoteMax {
		s = string(r[:updNoteMax]) + "…"
	}
	return s
}

// version.json 읽기 → 올라와 있는 PC 빌드 번호 · 소식
func fetchUpdate(ctx context.Context, url string) (int64, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "Woottangi")
	resp, err := updClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return 0, "", err
	}
	var m struct {
		Notes string `json:"notes"`
		PC    struct {
			Build int64 `json:"build"`
		} `json:"pc"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return 0, "", err
	}
	// 아직 오지 않은 날짜의 빌드는 잘못된 값으로 봄 (하루 여유)
	if m.PC.Build <= 0 || m.PC.Build > time.Now().Unix()/600+144 {
		return 0, "", errors.New("bad build number")
	}
	return m.PC.Build, cleanNotes(m.Notes), nil
}

// 시작할 때: 다음 확인 시각 정하기 (저장된 기록 읽은 뒤에 부름)
func initUpdate() {
	updNext = time.Time{}
	mine := myBuild()
	if mine == 0 {
		return
	}
	if S.UpdNew <= mine { // 이미 그 빌드(나 더 새것)를 쓰는 중
		S.UpdNew = 0
	}
	now := time.Now()
	updNext = now.Add(90 * time.Second) // 켜자마자는 바쁘니 조금 있다가
	if last := time.Unix(S.UpdAt, 0); S.UpdAt > 0 && !last.After(now) && last.Add(updEvery).After(updNext) {
		updNext = last.Add(updEvery)
	}
}

// tick 에서: 확인 결과 받기 · 때가 되면 확인 시작
func updateTick(now time.Time) {
	select {
	case r := <-updInbox:
		onUpdateResult(r, now)
	default:
	}
	if updBusy || S.NoUpdate || updNext.IsZero() || now.Before(updNext) {
		return
	}
	startUpdateCheck(false)
}

func startUpdateCheck(manual bool) {
	if updBusy {
		updManual = updManual || manual
		return
	}
	updBusy, updManual = true, manual
	url := updURL
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		b, n, err := fetchUpdate(ctx, url)
		updInbox <- updResult{b, n, err}
	}()
}

// 확인 결과 (UI 스레드)
func onUpdateResult(r updResult, now time.Time) {
	manual := updManual
	updBusy, updManual = false, false
	if r.err != nil {
		updNext = now.Add(updRetry)
		if manual {
			say("지금은 확인을 못 했어…\n인터넷이 되는지 봐 줘!", 4*time.Second)
		}
		return
	}
	S.UpdAt = now.Unix()
	updNext = now.Add(updEvery)
	if r.build <= myBuild() {
		S.UpdNew = 0
		saveState()
		if manual {
			say("지금 쓰는 게 가장 새 우땅이야!", 4*time.Second)
		}
		return
	}
	S.UpdNew = r.build
	if r.build > S.UpdTold || manual { // 같은 빌드는 한 번만 알림
		S.UpdTold = r.build
		s := "새 우땅이가 나왔어! (" + buildDate(r.build) + ")"
		if r.notes != "" {
			s += "\n" + r.notes
		}
		s += "\n우클릭 → '새 버전 받기'를 눌러 줘!"
		if manual {
			say(s, 7*time.Second)
		} else {
			notices = append(notices, s)
		}
		toast("우땅이 새 버전이 나왔어요", "우땅이 우클릭 → 새 버전 받기 (기록은 그대로예요)")
	}
	saveState()
}

func hasUpdate() bool {
	b := myBuild()
	return b != 0 && S.UpdNew > b
}

// 알림 메뉴 안
func appendUpdateNotify(nt uintptr) {
	if myBuild() == 0 {
		return
	}
	appendMenu(nt, MF_SEPARATOR, 0, "")
	f := uintptr(MF_STRING)
	if !S.NoUpdate {
		f |= MF_CHECKED
	}
	appendMenu(nt, f, idUpdateOn, "새 버전 알림 (하루 한 번 확인)")
	appendMenu(nt, MF_STRING, idUpdateNow, "지금 새 버전 확인하기")
}

// 메뉴 맨 아래: 새 버전이 있을 때만
func appendUpdateGet(m uintptr) {
	if hasUpdate() {
		appendMenu(m, MF_STRING, idUpdateGet, "★ 새 버전 받기 ("+buildDate(S.UpdNew)+")…")
	}
}

func onUpdateCmd(cmd uintptr) bool {
	switch cmd {
	case idUpdateOn:
		S.NoUpdate = !S.NoUpdate
		saveState()
		if S.NoUpdate {
			say("알았어! 새 버전은 이제 안 찾아볼게", 3*time.Second)
		} else {
			say("새 버전이 나오면 알려 줄게!", 3*time.Second)
		}
	case idUpdateNow:
		say("새 버전이 있나 보고 올게!", 3*time.Second)
		startUpdateCheck(true)
	case idUpdateGet:
		openUpdatePage()
	default:
		return false
	}
	return true
}

// 받는 곳(GitHub 릴리스)을 기본 브라우저로 열기. 받고 설치하는 것은 사용자가 직접
func openUpdatePage() {
	if exec.Command("rundll32", "url.dll,FileProtocolHandler", updatePageURL).Start() != nil {
		say("받는 곳을 못 열었어… 흑", 3*time.Second)
		return
	}
	setMode("laugh", rd(2, 3))
	say("받는 곳을 열었어!\n'Woottangi_Setup'을 받아서 설치하면 돼.\n기록은 그대로야!", 7*time.Second)
	nextTalk = time.Now().Add(rd(90, 150))
}
