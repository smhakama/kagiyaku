package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixedClock(day int) func() time.Time {
	return func() time.Time { return time.Date(2026, 12, day, 10, 0, 0, 0, time.UTC) }
}

func staffReq(actor, order string) Request {
	return Request{Actor: actor, Role: "shipping", OrderID: order,
		Purpose: "shipping", Reason: "今日の出荷", Ref: "ship-20261225"}
}

func newLedger(t *testing.T, limit int, clock func() time.Time) (*Ledger, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	l, err := Open(path, limit, clock)
	if err != nil {
		t.Fatal(err)
	}
	return l, path
}

func TestPermitWritesRecordBeforeReturning(t *testing.T) {
	l, path := newLedger(t, 5, fixedClock(25))

	rec, err := l.Permit(staffReq("sato", "order-0001-abcd"))

	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), rec.Hash) || !strings.Contains(string(raw), "order-0001-abcd") {
		t.Fatal("許可を返したのに、記録がファイルに無い")
	}
}

func TestPermitRefusesOverStaffLimitAndRecordsRefusal(t *testing.T) {
	l, path := newLedger(t, 2, fixedClock(25))
	for _, id := range []string{"order-0001-abcd", "order-0002-abcd"} {
		if _, err := l.Permit(staffReq("sato", id)); err != nil {
			t.Fatal(err)
		}
	}

	_, err := l.Permit(staffReq("sato", "order-0003-abcd"))

	if !errors.Is(err, ErrOverLimit) {
		t.Fatalf("上限を超えた求めが通った: %v", err)
	}
	if n, verr := VerifyFile(path); verr != nil || n != 3 {
		t.Fatalf("断った求めも記録に残るはず: n=%d err=%v", n, verr)
	}
}

func TestStaffLimitIsPerActor(t *testing.T) {
	l, _ := newLedger(t, 1, fixedClock(25))
	if _, err := l.Permit(staffReq("sato", "order-0001-abcd")); err != nil {
		t.Fatal(err)
	}

	_, err := l.Permit(staffReq("suzuki", "order-0002-abcd"))

	if err != nil {
		t.Fatalf("別の担当者まで止まった: %v", err)
	}
}

func TestLimitResetsNextDay(t *testing.T) {
	day := 25
	l, _ := newLedger(t, 1, func() time.Time { return fixedClock(day)() })
	if _, err := l.Permit(staffReq("sato", "order-0001-abcd")); err != nil {
		t.Fatal(err)
	}
	day = 26

	_, err := l.Permit(staffReq("sato", "order-0002-abcd"))

	if err != nil {
		t.Fatalf("翌日になっても上限が戻らない: %v", err)
	}
}

func TestCountsSurviveRestart(t *testing.T) {
	limit := 1
	l, path := newLedger(t, limit, fixedClock(25))
	if _, err := l.Permit(staffReq("sato", "order-0001-abcd")); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path, limit, fixedClock(25))
	if err != nil {
		t.Fatal(err)
	}
	_, err = reopened.Permit(staffReq("sato", "order-0002-abcd"))

	if !errors.Is(err, ErrOverLimit) {
		t.Fatalf("起動し直すと上限が戻ってしまう: %v", err)
	}
}

func TestVerifyDetectsEditedRecord(t *testing.T) {
	l, path := newLedger(t, 5, fixedClock(25))
	_, _ = l.Permit(staffReq("sato", "order-0001-abcd"))
	_, _ = l.Permit(staffReq("sato", "order-0002-abcd"))
	raw, _ := os.ReadFile(path)
	edited := strings.Replace(string(raw), `"actor":"sato"`, `"actor":"nobody"`, 1)
	if edited == string(raw) {
		t.Fatal("試験の前提が成り立っていない: 書き換える場所が無い")
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := VerifyFile(path)

	if !errors.Is(err, ErrBrokenChain) {
		t.Fatalf("書き換えた記録を見つけられない: %v", err)
	}
}

func TestVerifyDetectsDeletedRecord(t *testing.T) {
	l, path := newLedger(t, 5, fixedClock(25))
	for _, id := range []string{"order-0001-abcd", "order-0002-abcd", "order-0003-abcd"} {
		_, _ = l.Permit(staffReq("sato", id))
	}
	raw, _ := os.ReadFile(path)
	lines := strings.SplitAfter(string(raw), "\n")
	withoutSecond := lines[0] + lines[2]
	if err := os.WriteFile(path, []byte(withoutSecond), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := VerifyFile(path)

	if !errors.Is(err, ErrBrokenChain) {
		t.Fatalf("消した記録を見つけられない: %v", err)
	}
}

func TestPermitRejectsInvalidRequests(t *testing.T) {
	l, _ := newLedger(t, 5, fixedClock(25))
	cases := map[string]func(Request) Request{
		"担当者の名前が無い":  func(r Request) Request { r.Actor = ""; return r },
		"突き合わせる値が無い": func(r Request) Request { r.Ref = ""; return r },
		"理由が無い":      func(r Request) Request { r.Reason = ""; return r },
		"注文の番号の形が違う": func(r Request) Request { r.OrderID = "../etc"; return r },
		"理由に制御文字がある": func(r Request) Request { r.Reason = "a\nb"; return r },
		"理由が長すぎる":    func(r Request) Request { r.Reason = strings.Repeat("あ", 201); return r },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := l.Permit(mutate(staffReq("sato", "order-0001-abcd"))); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("はじかれるべき求めが通った: %v", err)
			}
		})
	}
}

func TestHTTPClientGetsPermitAndRespectsLimitAndToken(t *testing.T) {
	l, _ := newLedger(t, 1, fixedClock(25))
	srv := httptest.NewServer(Handler(l, "test-token"))
	defer srv.Close()
	ctx := context.Background()

	rec, err := NewClient(srv.URL, "test-token").Permit(ctx, staffReq("sato", "order-0001-abcd"))
	if err != nil || rec.Outcome != OutcomePermitted {
		t.Fatalf("許可が返らない: %v", err)
	}
	if _, err := NewClient(srv.URL, "test-token").Permit(ctx, staffReq("sato", "order-0002-abcd")); !errors.Is(err, ErrOverLimit) {
		t.Fatalf("HTTP 経由で上限が効いていない: %v", err)
	}
	if _, err := NewClient(srv.URL, "wrong-token").Permit(ctx, staffReq("suzuki", "order-0003-abcd")); err == nil {
		t.Fatal("合言葉が違うのに許可が返った")
	}
	if _, err := NewClient(srv.URL, "").Permit(ctx, staffReq("suzuki", "order-0003-abcd")); err == nil {
		t.Fatal("合言葉が空なのに許可が返った")
	}
}

func TestHTTPClientFailsClosedWhenLedgerIsDown(t *testing.T) {
	srv := httptest.NewServer(nil)
	url := srv.URL
	srv.Close()

	_, err := NewClient(url, "test-token").Permit(context.Background(), staffReq("sato", "order-0001-abcd"))

	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("数える所が止まっているのに、エラーにならない: %v", err)
	}
}

// 記録を書けなければ、許可を返さない。1 度書けなかったら、その後も許可を出さない。
func TestPermitStopsWhenRecordCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	// 記録の場所をフォルダにしておく。読むときは「記録なし」と同じに見えるが、書くことはできない。
	path := filepath.Join(dir, "is-a-directory")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	l := &Ledger{path: path, perActorPerDay: 5, now: fixedClock(25), counts: map[string]int{}}

	rec, err := l.Permit(staffReq("sato", "order-0001-abcd"))

	if err == nil || rec != (Record{}) {
		t.Fatalf("記録を書けないのに許可を返した: %+v", rec)
	}
	if len(l.counts) != 0 {
		t.Fatalf("書けなかった求めを数えた: %v", l.counts)
	}
	l.path = filepath.Join(dir, "ledger.jsonl")
	if _, err := l.Permit(staffReq("sato", "order-0002-abcd")); !errors.Is(err, ErrStopped) {
		t.Fatalf("1 度書けなかった後も、許可を出している: %v", err)
	}
}

// 同時に多くの求めが来ても、上限を超えて許可しない。記録のつながりも壊れない。
func TestConcurrentPermitsNeverExceedLimit(t *testing.T) {
	const limit, requests = 7, 60
	l, path := newLedger(t, limit, fixedClock(25))
	var wg sync.WaitGroup
	var mu sync.Mutex
	permitted := 0
	for i := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := "order-" + strings.Repeat("0", 4) + "-" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + "cd"
			if _, err := l.Permit(staffReq("sato", id)); err == nil {
				mu.Lock()
				permitted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if permitted != limit {
		t.Fatalf("許可した件数が上限と違う: %d (上限 %d)", permitted, limit)
	}
	if n, err := VerifyFile(path); err != nil || n != requests {
		t.Fatalf("同時の求めで記録が壊れた: n=%d err=%v", n, err)
	}
}

// 行に知らない項目を足すと、ハッシュは合っていても見つかる。
func TestVerifyDetectsExtraFieldInLine(t *testing.T) {
	l, path := newLedger(t, 5, fixedClock(25))
	_, _ = l.Permit(staffReq("sato", "order-0001-abcd"))
	raw, _ := os.ReadFile(path)
	edited := strings.Replace(string(raw), `{"seq":1,`, `{"note":"added","seq":1,`, 1)
	if edited == string(raw) {
		t.Fatal("試験の前提が成り立っていない: 書き換える場所が無い")
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := VerifyFile(path)

	if !errors.Is(err, ErrBrokenChain) {
		t.Fatalf("知らない項目を足した行を見つけられない: %v", err)
	}
}

// 見本の記録の限界: ファイルを書ける者が、書き換えた所から後ろのハッシュを計算し直せば、確かめを通る。
// この試験は、その限界が実際にあることを示す (README の説明と合わせるため)。
func TestVerifyCannotDetectRecomputedChain(t *testing.T) {
	l, path := newLedger(t, 5, fixedClock(25))
	_, _ = l.Permit(staffReq("sato", "order-0001-abcd"))
	_, _ = l.Permit(staffReq("sato", "order-0002-abcd"))
	records, err := readRecords(path)
	if err != nil || len(records) != 2 {
		t.Fatal("試験の前提が成り立っていない")
	}
	var forged strings.Builder
	prev := ""
	for i, rec := range records[1:] { // 1 件目を消し、残りを作り直す
		rec.Seq = i + 1
		rec.PrevHash = prev
		rec.Hash, _ = hashRecord(rec)
		prev = rec.Hash
		line, _ := json.Marshal(rec)
		forged.Write(line)
		forged.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(forged.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	n, err := VerifyFile(path)

	if err != nil || n != 1 {
		t.Fatalf("計算し直した記録は確かめを通るはず (これが見本の限界): n=%d err=%v", n, err)
	}
}

func TestHTTPRejectsTrailingDataAndFollowsNoRedirect(t *testing.T) {
	l, _ := newLedger(t, 5, fixedClock(25))
	srv := httptest.NewServer(Handler(l, "test-token"))
	defer srv.Close()
	body := `{"actor":"sato","role":"shipping","order_id":"order-0001-abcd","purpose":"shipping","reason":"x","ref":"y"}{}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/permit", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("後ろに余りのある求めを受け付けた: %d", resp.StatusCode)
	}

	reached := false
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/permit", http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	_, err = NewClient(redirector.URL, "test-token").Permit(context.Background(), staffReq("sato", "order-0001-abcd"))

	if err == nil || reached {
		t.Fatalf("別の宛先へ回されて、ついて行った: err=%v reached=%v", err, reached)
	}
}

// 数える所を装う相手が、200 で「断った」や別の注文の記録を返しても、許可として受け取らない。
func TestClientRejectsResponseThatDoesNotMatchRequest(t *testing.T) {
	req := staffReq("sato", "order-0001-abcd")
	other := staffReq("sato", "order-0002-abcd")
	cases := map[string]Record{
		"断ったという記録": {Seq: 1, Outcome: OutcomeRefused, Request: req},
		"別の注文の記録":  {Seq: 1, Outcome: OutcomePermitted, Request: other},
	}
	for name, rec := range cases {
		t.Run(name, func(t *testing.T) {
			fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(rec)
			}))
			defer fake.Close()

			_, err := NewClient(fake.URL, "test-token").Permit(context.Background(), req)

			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("求めと合わない返事を、許可として受け取った: %v", err)
			}
		})
	}
}

func TestVerifyFailsWhenFileIsMissing(t *testing.T) {
	_, err := VerifyFile(filepath.Join(t.TempDir(), "no-such.jsonl"))

	if err == nil {
		t.Fatal("無いファイルを「正しい」と答えた")
	}
}

// 最後の行が改行で終わっていない記録は、書きかけとして扱い、続きを書かない。
func TestOpenRejectsRecordWithoutTrailingNewline(t *testing.T) {
	l, path := newLedger(t, 5, fixedClock(25))
	_, _ = l.Permit(staffReq("sato", "order-0001-abcd"))
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, bytes.TrimSuffix(raw, []byte("\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Open(path, 5, fixedClock(25))

	if !errors.Is(err, ErrBrokenChain) {
		t.Fatalf("改行で終わっていない記録を受け付けた: %v", err)
	}
}

// 行の終わりを書き換えた記録 (復帰の文字を足したもの) は、書き出した形と違うので受け付けない。
func TestVerifyDetectsChangedLineEndings(t *testing.T) {
	l, path := newLedger(t, 5, fixedClock(25))
	_, _ = l.Permit(staffReq("sato", "order-0001-abcd"))
	_, _ = l.Permit(staffReq("sato", "order-0002-abcd"))
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := VerifyFile(path)

	if !errors.Is(err, ErrBrokenChain) {
		t.Fatalf("行の終わりを書き換えた記録を受け付けた: %v", err)
	}
}
