package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func setupUpdate(t *testing.T, build string) {
	statePathOverride = t.TempDir()
	oldBuild, oldURL := appBuild, updURL
	appBuild = build
	S = petState{Bananas: 10, Full: 70, Mood: 70, NoToast: true}
	notices = nil
	updBusy, updManual, updNext = false, false, time.Time{}
	select {
	case <-updInbox:
	default:
	}
	t.Cleanup(func() {
		statePathOverride = ""
		appBuild, updURL = oldBuild, oldURL
		updBusy, updManual, updNext = false, false, time.Time{}
		notices = nil
		S = petState{Bananas: 10, Full: 70, Mood: 70}
	})
}

func nowBuild() int64 { return time.Now().Unix() / 600 }

// version.json 읽기: 정상 · 이상한 값 · 다른 주소로 넘기기
func TestFetchUpdate(t *testing.T) {
	setupUpdate(t, "100")
	body, code := "", 200
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/version.json", http.StatusFound)
			return
		}
		if r.Method != http.MethodGet || r.URL.RawQuery != "" || r.ContentLength > 0 {
			t.Errorf("읽기만 해야 함: %s %s", r.Method, r.URL)
		}
		w.WriteHeader(code)
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	ctx := context.Background()
	nb := nowBuild()

	body = fmt.Sprintf(`{"notes":"꾸미기 7개\n추가\t· 메모리 절약","pc":{"version":"1.2","build":%d},"android":{"build":5}}`, nb-3)
	b, n, err := fetchUpdate(ctx, srv.URL+"/version.json")
	if err != nil || b != nb-3 || n != "꾸미기 7개 추가 · 메모리 절약" {
		t.Fatalf("정상 파일: %d %q %v", b, n, err)
	}
	body = `{"notes":"` + strings.Repeat("가", 300) + `","pc":{"build":7}}`
	if _, n, _ := fetchUpdate(ctx, srv.URL); len([]rune(n)) != updNoteMax+1 {
		t.Fatalf("긴 소식은 잘라야 함: %d자", len([]rune(n)))
	}
	for _, bad := range []string{``, `{`, `[]`, `{"pc":{"build":0}}`, `{"pc":{"build":-4}}`, `{"pc":{"build":"12"}}`, fmt.Sprintf(`{"pc":{"build":%d}}`, nb+100000)} {
		body = bad
		if b, _, err := fetchUpdate(ctx, srv.URL); err == nil {
			t.Errorf("잘못된 파일인데 통과: %q → %d", bad, b)
		}
	}
	body, code = `{"pc":{"build":7}}`, 404
	if _, _, err := fetchUpdate(ctx, srv.URL); err == nil {
		t.Error("404 인데 통과")
	}
	code = 200
	if _, _, err := fetchUpdate(ctx, srv.URL+"/moved"); err == nil {
		t.Error("다른 주소로 넘기는 응답을 따라감")
	}
}

// 새 빌드가 있으면 한 번만 알리고, 메뉴에는 계속 보임
func TestUpdateNotifyOnce(t *testing.T) {
	nb := nowBuild()
	setupUpdate(t, fmt.Sprint(nb-1000))
	now := time.Now()

	updBusy = true
	onUpdateResult(updResult{build: nb - 10, notes: "새 꾸미기"}, now)
	if !hasUpdate() || S.UpdNew != nb-10 || S.UpdTold != nb-10 {
		t.Fatalf("새 빌드를 못 알아봄: %+v", S)
	}
	if len(notices) != 1 || !strings.Contains(notices[0], "새 꾸미기") || !strings.Contains(notices[0], "새 버전 받기") {
		t.Fatalf("알림 문구: %q", notices)
	}
	if updBusy || !updNext.After(now.Add(updEvery-time.Minute)) || S.UpdAt != now.Unix() {
		t.Fatalf("다음 확인 시각이 이상함: busy=%v next=%v", updBusy, updNext)
	}
	// 같은 빌드를 다시 봐도 또 알리지 않음
	onUpdateResult(updResult{build: nb - 10}, now)
	if len(notices) != 1 || !hasUpdate() {
		t.Fatalf("같은 빌드를 또 알림: %q", notices)
	}
	// 더 새 빌드가 올라오면 다시 한 번
	onUpdateResult(updResult{build: nb - 5}, now)
	if len(notices) != 2 || S.UpdNew != nb-5 {
		t.Fatalf("더 새 빌드: %q", notices)
	}
	// 업데이트를 설치한 뒤: 알림 사라짐
	appBuild = fmt.Sprint(nb - 5)
	initUpdate()
	if hasUpdate() || S.UpdNew != 0 {
		t.Fatal("새 빌드를 깔았는데도 새 버전이 있다고 함")
	}
	// 올라온 것이 내 것과 같거나 예전 것
	onUpdateResult(updResult{build: nb - 5}, now)
	onUpdateResult(updResult{build: nb - 900}, now)
	if hasUpdate() || len(notices) != 2 {
		t.Fatal("같은·예전 빌드를 새 버전으로 봄")
	}
	// 못 읽었을 때: 조용히, 조금 있다가 다시
	onUpdateResult(updResult{err: context.DeadlineExceeded}, now)
	if len(notices) != 2 || updNext.After(now.Add(updRetry+time.Minute)) || updNext.Before(now.Add(updRetry-time.Minute)) {
		t.Fatalf("실패 뒤 다음 확인: %v", updNext.Sub(now))
	}
}

// 확인 시각: 개발용 빌드 · 꺼 둠 · 하루 한 번
func TestUpdateSchedule(t *testing.T) {
	setupUpdate(t, "")
	initUpdate()
	if !updNext.IsZero() || myBuild() != 0 || hasUpdate() {
		t.Fatal("개발용 빌드는 확인하지 않아야 함")
	}
	if got := versionLine(); got != "우땅이 v"+appVersion {
		t.Fatalf("버전 줄: %q", got)
	}

	nb := nowBuild()
	setupUpdate(t, fmt.Sprint(nb-50))
	if !strings.Contains(versionLine(), buildDate(nb-50)) {
		t.Fatalf("버전 줄에 날짜가 없음: %q", versionLine())
	}
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		fmt.Fprintf(w, `{"notes":"소식","pc":{"build":%d}}`, nb-1)
	}))
	defer srv.Close()
	updURL = srv.URL

	now := time.Now()
	initUpdate()
	if d := updNext.Sub(now); d < 60*time.Second || d > 3*time.Minute {
		t.Fatalf("처음 확인은 켜고 조금 뒤: %v", d)
	}
	updateTick(now) // 아직 때가 아님
	if updBusy {
		t.Fatal("너무 일찍 확인함")
	}
	S.NoUpdate = true
	updateTick(updNext.Add(time.Second))
	if updBusy {
		t.Fatal("꺼 두었는데 확인함")
	}
	S.NoUpdate = false
	at := updNext.Add(time.Second)
	updateTick(at)
	if !updBusy {
		t.Fatal("때가 됐는데 확인을 안 함")
	}
	for i := 0; i < 300 && updBusy; i++ {
		time.Sleep(10 * time.Millisecond)
		updateTick(at)
	}
	if updBusy || hits != 1 || !hasUpdate() || len(notices) != 1 {
		t.Fatalf("확인 결과: busy=%v hits=%d new=%d notices=%q", updBusy, hits, S.UpdNew, notices)
	}
	updateTick(at.Add(time.Hour)) // 한 번 본 뒤에는 하루쯤 쉼
	if updBusy || hits != 1 {
		t.Fatal("너무 자주 확인함")
	}
	// 껐다 켜도 마지막 확인에서 하루쯤 지나야 다시 봄
	S.UpdAt = time.Now().Add(-time.Hour).Unix()
	initUpdate()
	if d := updNext.Sub(time.Unix(S.UpdAt, 0)); d < updEvery-time.Minute || d > updEvery+time.Minute {
		t.Fatalf("다시 켠 뒤 다음 확인: %v", d)
	}
	S.UpdAt = time.Now().Add(-48 * time.Hour).Unix() // 오래 안 켰으면 켜고 조금 뒤에 바로
	initUpdate()
	if d := time.Until(updNext); d < 60*time.Second || d > 3*time.Minute {
		t.Fatalf("오랜만에 켠 뒤 다음 확인: %v", d)
	}
	if !hasUpdate() { // 새 버전 받기 메뉴는 다시 켜도 그대로
		t.Fatal("다시 켜면 새 버전 표시가 사라짐")
	}
}
