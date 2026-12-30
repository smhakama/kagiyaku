package watchdesk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kagiyaku.example/sample/internal/front"
	"kagiyaku.example/sample/internal/receiver"
)

const testShop = "http://127.0.0.1:8098"

var testNow = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

type world struct {
	t         *testing.T
	desk      *Desk
	cfg       Config
	front     *httptest.Server
	frontSrv  *front.Server
	receivers []*httptest.Server
	n         int
	now       time.Time // 机の時計
}

// newWorld は、本物の受け口 2 つと、本物の手前の入口を起こして、机をつなぐ。
func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, now: testNow}
	outer := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { fmt.Fprint(rw, "outer") }))
	t.Cleanup(outer.Close)
	target, _ := url.Parse(outer.URL)
	var err error
	if w.frontSrv, err = front.New(target, t.TempDir(), "halt-token"); err != nil {
		t.Fatal(err)
	}
	w.front = httptest.NewServer(w.frontSrv.Handler())
	t.Cleanup(w.front.Close)
	var rcs []Receiver
	for i := range 2 {
		token := fmt.Sprintf("receiver-token-%d", i)
		server, err := receiver.New(t.TempDir(), token)
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(server.Handler())
		t.Cleanup(srv.Close)
		w.receivers = append(w.receivers, srv)
		rcs = append(rcs, Receiver{URL: srv.URL, Token: token})
	}
	dir := t.TempDir()
	w.cfg = Config{
		Shop: testShop, Receivers: rcs, FrontURL: w.front.URL, HaltToken: "halt-token", PatrolToken: "patrol-token",
		AdminToken: "admin-token", DataDir: filepath.Join(dir, "desk"), HaltMark: filepath.Join(dir, "inner", "watch", "halted"),
		Now: func() time.Time { return w.now },
	}
	if w.desk, err = New(w.cfg); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) report(shop string) receiver.Report {
	w.n++
	return receiver.Report{
		ID: fmt.Sprintf("%032x", w.n), Shop: shop, Kind: receiver.KindMismatch, Path: "/app.js",
		SHA256: strings.Repeat("0", 64), ListVersion: 1, At: testNow,
	}
}

func (w *world) send(report receiver.Report, to ...int) {
	w.t.Helper()
	raw, _ := json.Marshal(report)
	for _, i := range to {
		resp, err := http.Post(w.receivers[i].URL+"/reports", "application/json", bytes.NewReader(raw))
		if err != nil {
			w.t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			w.t.Fatalf("受け口 %d が知らせを受けなかった: %d", i, resp.StatusCode)
		}
	}
}

func (w *world) poll() {
	w.t.Helper()
	if err := w.desk.Poll(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) patrol(ok bool) {
	w.t.Helper()
	p := Patrol{Shop: testShop, At: testNow, OK: ok, Checked: 5, ListVersion: 1}
	if !ok {
		p.Findings = []Finding{{Kind: receiver.KindMismatch, Path: "/app.js", SHA256: strings.Repeat("0", 64)}}
	}
	if err := w.desk.TakePatrol(context.Background(), p); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) markExists() bool {
	_, err := os.Stat(w.cfg.HaltMark)
	return err == nil
}

func (w *world) assertHalted(want bool) {
	w.t.Helper()
	s := w.desk.Snapshot()
	if s.Halted != want || w.frontSrv.Halted() != want || w.markExists() != want {
		w.t.Fatalf("止まっているか: 机 %v・手前の入口 %v・内側の札 %v (want %v)", s.Halted, w.frontSrv.Halted(), w.markExists(), want)
	}
}

// 条件 2 の鎖: 知らせ → 見直しで同じ食い違い → 受付を止める。
func TestReportThenBadPatrolHalts(t *testing.T) {
	w := newWorld(t)
	w.send(w.report(testShop), 0, 1)
	w.poll()
	if s := w.desk.Snapshot(); !s.Pending || s.Reports != 1 {
		t.Fatalf("2 つの受け口に届いた同じ知らせを、1 件として見直しに入っていない: %+v", s)
	}
	w.assertHalted(false)
	w.patrol(false)
	w.assertHalted(true)
	resp, err := http.Get(w.front.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("止めた後に、手前の入口が通した: %d", resp.StatusCode)
	}
}

// 嘘の知らせだけでは、店を止めない。正しい見回りが決めた回数つづいたら、係に回す。
func TestReportAloneDoesNotHaltAndEscalatesAfterCleanPatrols(t *testing.T) {
	w := newWorld(t)
	for range 20 {
		w.send(w.report(testShop), 0, 1)
	}
	w.poll()
	w.assertHalted(false)
	for i := 1; i < DefaultCleanNeeded; i++ {
		w.patrol(true)
		if s := w.desk.Snapshot(); !s.Pending || s.Escalations != 0 {
			t.Fatalf("正しい見回り %d 回で、見直しを終えた: %+v", i, s)
		}
	}
	w.patrol(true)
	s := w.desk.Snapshot()
	if s.Pending || s.Escalations != 1 || s.Reports != 20 {
		t.Fatalf("係に回していない: %+v", s)
	}
	w.assertHalted(false)
}

func TestNewReportRestartsCleanCount(t *testing.T) {
	w := newWorld(t)
	w.send(w.report(testShop), 0)
	w.poll()
	w.patrol(true)
	w.patrol(true)
	w.send(w.report(testShop), 1)
	w.poll()
	w.patrol(true)
	if s := w.desk.Snapshot(); !s.Pending || s.Escalations != 0 {
		t.Fatalf("新しい知らせの後に、数え直していない: %+v", s)
	}
}

// 知らせが 1 件も無くても、見回りで食い違いが出たら止める。
func TestBadPatrolWithoutReportHalts(t *testing.T) {
	w := newWorld(t)
	w.patrol(true)
	w.assertHalted(false)
	w.patrol(false)
	w.assertHalted(true)
}

func TestPatrolThatCheckedNothingIsNotClean(t *testing.T) {
	w := newWorld(t)
	if err := w.desk.TakePatrol(context.Background(), Patrol{Shop: testShop, At: testNow, OK: true, Checked: 0}); err != nil {
		t.Fatal(err)
	}
	w.assertHalted(true)
}

// 受け口を 1 つ落としても、残りの受け口から届いて、止まる。
func TestOneReceiverDownStillHalts(t *testing.T) {
	w := newWorld(t)
	w.send(w.report(testShop), 1)
	w.receivers[0].Close()
	if err := w.desk.Poll(context.Background()); err == nil {
		t.Fatal("届かない受け口があるのに、エラーにならなかった")
	}
	if s := w.desk.Snapshot(); !s.Pending || s.Reports != 1 {
		t.Fatalf("残りの受け口の知らせを受けていない: %+v", s)
	}
	w.patrol(false)
	w.assertHalted(true)
}

func TestIgnoresReportsForOtherShop(t *testing.T) {
	w := newWorld(t)
	w.send(w.report("http://other.example"), 0, 1)
	w.poll()
	if s := w.desk.Snapshot(); s.Pending || s.Reports != 0 {
		t.Fatalf("別の店の知らせで、見直しに入った: %+v", s)
	}
}

func TestDoesNotReadSameReportTwiceAcrossPollsAndRestart(t *testing.T) {
	w := newWorld(t)
	w.send(w.report(testShop), 0, 1)
	w.poll()
	w.poll()
	again, err := New(w.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := again.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := again.Snapshot(); s.Reports != 1 {
		t.Fatalf("同じ知らせを %d 件に数えた", s.Reports)
	}
}

// 手前の入口に届かなくても、内側の札は置く。届くようになったら、止める操作を届け直す。
func TestHaltRetriesFrontAndKeepsInnerMark(t *testing.T) {
	w := newWorld(t)
	good := w.cfg.FrontURL
	w.desk.cfg.FrontURL = "http://127.0.0.1:1"
	p := Patrol{Shop: testShop, At: testNow, OK: false, Checked: 5}
	if err := w.desk.TakePatrol(context.Background(), p); err == nil {
		t.Fatal("手前の入口に届かないのに、エラーにならなかった")
	}
	if s := w.desk.Snapshot(); !s.Halted || s.FrontHalted || !w.markExists() {
		t.Fatalf("内側の札を置いていない: %+v", s)
	}
	w.desk.cfg.FrontURL = good
	w.poll()
	w.assertHalted(true)
}

// 2026-12-29 の 2 回目の点検 (B1): 止める操作が 1 度届いた後に、手前の札が消えても、机は止め直す。
func TestHaltIsSentAgainWhenFrontMarkDisappears(t *testing.T) {
	w := newWorld(t)
	w.patrol(false)
	w.assertHalted(true)
	// 手前の入口が、止める合言葉で再開された (机の「止めている」は、そのまま)。
	req, _ := http.NewRequest(http.MethodPost, w.front.URL+"/front-admin/resume", nil)
	req.Header.Set("Authorization", "Bearer halt-token")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if w.frontSrv.Halted() {
		t.Fatalf("前提: 手前の札を外せていない (%d)", res.StatusCode)
	}
	w.poll()
	w.assertHalted(true)
	w.poll() // 札がある回は、止め直しとして記録しない
	raw, err := os.ReadFile(filepath.Join(w.cfg.DataDir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `"type":"halt_front_again"`); n != 1 {
		t.Fatalf("止め直しの記録が %d 件 (1 件のはず)", n)
	}
}

// 1 度届いた後に、手前の入口に届かなくなったら、「届いている」のままにしない。
func TestFrontHaltedGoesFalseWhenFrontBecomesUnreachable(t *testing.T) {
	w := newWorld(t)
	w.patrol(false)
	w.assertHalted(true)
	w.desk.cfg.FrontURL = "http://127.0.0.1:1"
	if err := w.desk.Poll(context.Background()); err == nil {
		t.Fatal("手前の入口に届かないのに、エラーにならなかった")
	}
	if s := w.desk.Snapshot(); !s.Halted || s.FrontHalted {
		t.Fatalf("届かなくなったのに、届いている扱いのまま: %+v", s)
	}
}

func TestResumeOnlyByCommandAndPatrolDoesNotResume(t *testing.T) {
	w := newWorld(t)
	w.patrol(false)
	for range DefaultCleanNeeded + 1 {
		w.patrol(true)
	}
	w.assertHalted(true)
	if err := w.desk.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.assertHalted(false)
}

func TestHTTPNeedsTokens(t *testing.T) {
	w := newWorld(t)
	srv := httptest.NewServer(w.desk.Handler())
	defer srv.Close()
	do := func(method, path, token string, body string) int {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	bad, _ := json.Marshal(Patrol{Shop: testShop, At: testNow, OK: false, Checked: 5})
	for _, token := range []string{"", "wrong", "admin-token"} {
		if code := do(http.MethodPost, "/patrol", token, string(bad)); code != http.StatusUnauthorized {
			t.Errorf("合言葉 %q で見回りの結果を届けられた: %d", token, code)
		}
	}
	for _, token := range []string{"", "wrong", "patrol-token"} {
		if code := do(http.MethodPost, "/resume", token, ""); code != http.StatusUnauthorized {
			t.Errorf("合言葉 %q で再開できた: %d", token, code)
		}
	}
	w.assertHalted(false)
	if code := do(http.MethodPost, "/patrol", "patrol-token", string(bad)); code != http.StatusNoContent {
		t.Fatalf("店の端末の結果を受けなかった: %d", code)
	}
	w.assertHalted(true)
	if code := do(http.MethodPost, "/patrol", "patrol-token", `{"shop":"x"}`); code == http.StatusNoContent {
		t.Fatal("形の正しくない結果を受けた")
	}
	raw, err := Call(context.Background(), http.MethodGet, srv.URL+"/state", "admin-token")
	if err != nil || !strings.Contains(string(raw), `"halted":true`) {
		t.Fatalf("状態を読めない: %v %s", err, raw)
	}
	if _, err := Call(context.Background(), http.MethodPost, srv.URL+"/resume", "admin-token"); err != nil {
		t.Fatal(err)
	}
	w.assertHalted(false)
}

// 嘘の知らせを送りつづけられても、いつかは係に回る。
func TestSteadyFalseReportsStillEscalate(t *testing.T) {
	w := newWorld(t)
	for i := 0; i < 3*DefaultCleanNeeded; i++ {
		w.send(w.report(testShop), 0, 1)
		w.poll()
		if s := w.desk.Snapshot(); s.Escalations != 0 {
			t.Fatalf("%d 回目の前に、係に回した", i+1)
		}
		w.patrol(true)
	}
	if s := w.desk.Snapshot(); s.Escalations != 1 || s.Pending {
		t.Fatalf("知らせが来つづけると、係に回らない: %+v", s)
	}
	w.assertHalted(false)
}

// 終わらなかった見回りは、合った回に数えない。決めた回数つづいたら、受付を止める。
func TestIncompletePatrolIsNotCleanAndHaltsWhenRepeated(t *testing.T) {
	w := newWorld(t)
	w.send(w.report(testShop), 0)
	w.poll()
	incomplete := Patrol{Shop: testShop, At: testNow, Incomplete: true, Checked: 1}
	take := func(p Patrol) {
		t.Helper()
		if err := w.desk.TakePatrol(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i < DefaultCleanNeeded; i++ {
		take(incomplete)
		if s := w.desk.Snapshot(); !s.Pending || s.PatrolsOK != 0 || s.PatrolsIncomplete != i || s.Escalations != 0 {
			t.Fatalf("%d 回目: %+v", i, s)
		}
		w.assertHalted(false)
	}
	// 合った見回りが 1 回はさまると、つづきを数え直す。
	w.patrol(true)
	if s := w.desk.Snapshot(); s.IncompleteRun != 0 {
		t.Fatalf("合った見回りの後も、つづきを数えている: %+v", s)
	}
	for i := 1; i < DefaultCleanNeeded; i++ {
		take(incomplete)
	}
	w.assertHalted(false)
	take(incomplete)
	w.assertHalted(true)
	if s := w.desk.Snapshot(); s.PatrolsBad != 0 || s.HaltReason != "店の端末の見回りが、つづけて終わらなかった" {
		t.Fatalf("止めた理由が違う: %+v", s)
	}
	// 再開したら、つづきは 0 から数える。
	if err := w.desk.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	take(incomplete)
	w.assertHalted(false)
}

// 終わらなかった見回りでも、食い違いを 1 つでも見つけていれば、すぐ止める。
func TestIncompletePatrolWithFindingHaltsAtOnce(t *testing.T) {
	w := newWorld(t)
	p := Patrol{Shop: testShop, At: testNow, Incomplete: true, Checked: 1, Findings: []Finding{{Kind: receiver.KindPubKey, Path: "/api/pubkey"}}}
	if err := w.desk.TakePatrol(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	w.assertHalted(true)
	if s := w.desk.Snapshot(); s.PatrolsBad != 1 {
		t.Fatalf("食い違いの見回りに数えていない: %+v", s)
	}
}

// 手前の入口を再開した後に、内側の札を消せなかったら、入口を止め直す。
func TestResumeThatCannotRemoveMarkHaltsFrontAgain(t *testing.T) {
	w := newWorld(t)
	w.patrol(false)
	w.assertHalted(true)
	// 札を、消せない形 (中身のあるフォルダ) に置き換える。
	if err := os.Remove(w.cfg.HaltMark); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(w.cfg.HaltMark, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := w.desk.Resume(context.Background()); err == nil {
		t.Fatal("札を消せないのに、再開できたことにした")
	}
	if s := w.desk.Snapshot(); !s.Halted || s.FrontHalted {
		t.Fatalf("止め直す用意ができていない: %+v", s)
	}
	_ = w.desk.Poll(context.Background()) // 札は書けないのでエラーになるが、入口は止め直す。
	if !w.frontSrv.Halted() {
		t.Fatal("手前の入口が、通したままになっている")
	}
}

func TestNewNeedsShopAndMark(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("設定が空でも作れた")
	}
}

// haltAndResume は、食い違いの見回りで止めてから、人の操作で再開する。
func (w *world) haltAndResume() {
	w.t.Helper()
	w.patrol(false)
	if !w.desk.Snapshot().Halted {
		w.t.Fatal("食い違いの見回りで止まらなかった")
	}
	if err := w.desk.Resume(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

// badPatrol は、食い違いを見つけた見回り。時刻は、店の端末の時計 (机の時計と skew だけずれている) で付ける。
func (w *world) badPatrol(took, skew time.Duration) Patrol {
	at := w.now.Add(skew)
	p := Patrol{
		Shop: testShop, At: at, Checked: 5, ListVersion: 1,
		Findings: []Finding{{Kind: receiver.KindMismatch, Path: "/", SHA256: strings.Repeat("0", 64)}},
	}
	if took != 0 {
		p.Started = at.Add(-took)
	}
	return p
}

func TestPatrolStartedBeforeResumeIsNotCounted(t *testing.T) {
	// 店の端末の時計が、机より進んでいても、遅れていても、同じ結果になる。
	for _, skew := range []time.Duration{0, time.Hour, -time.Hour} {
		w := newWorld(t)
		w.haltAndResume()
		before := w.desk.Snapshot()
		// 止めている間に始まり、再開の 1 分後に終わった見回り (2 分かかった)。「止めています」の画面を見ているので、食い違いになる。
		w.now = w.now.Add(time.Minute)
		if err := w.desk.TakePatrol(context.Background(), w.badPatrol(2*time.Minute, skew)); err != nil {
			t.Fatal(err)
		}
		after := w.desk.Snapshot()
		if after.Halted {
			t.Fatalf("時計のずれ %v: 再開より前に始まった見回りで、止まり直した", skew)
		}
		if after.PatrolsStale != before.PatrolsStale+1 || after.PatrolsBad != before.PatrolsBad || after.PatrolsOK != before.PatrolsOK {
			t.Fatalf("時計のずれ %v: 再開より前に始まった見回りを、数えた: %+v", skew, after)
		}
	}
}

func TestPatrolStartedAfterResumeStillHalts(t *testing.T) {
	for _, skew := range []time.Duration{0, time.Hour, -time.Hour} {
		w := newWorld(t)
		w.haltAndResume()
		// 再開の 1 分後に終わった見回り (30 秒かかった)。再開の後に始まっている。
		w.now = w.now.Add(time.Minute)
		if err := w.desk.TakePatrol(context.Background(), w.badPatrol(30*time.Second, skew)); err != nil {
			t.Fatal(err)
		}
		if !w.desk.Snapshot().Halted {
			t.Fatalf("時計のずれ %v: 再開の後に始まった見回りの食い違いで、止まらなかった", skew)
		}
	}
}

func TestPatrolWithoutStartIsJudgedByItsEndTime(t *testing.T) {
	w := newWorld(t)
	w.haltAndResume()
	// 始めた時刻の無い結果 (古い形) は、終わった時刻で比べる。
	if err := w.desk.TakePatrol(context.Background(), w.badPatrol(0, -time.Second)); err != nil {
		t.Fatal(err)
	}
	if w.desk.Snapshot().Halted {
		t.Fatal("再開より前に終わった見回りで、止まり直した")
	}
	if err := w.desk.TakePatrol(context.Background(), w.badPatrol(0, time.Second)); err != nil {
		t.Fatal(err)
	}
	if !w.desk.Snapshot().Halted {
		t.Fatal("始めた時刻の無い見回りの食い違いで、止まらなかった")
	}
}

func TestPatrolWhoseClockWentBackwardsIsStillCounted(t *testing.T) {
	w := newWorld(t)
	w.haltAndResume()
	w.now = w.now.Add(time.Minute)
	// 見回りの途中で、店の端末の時計が後ろに直されると、始めた時刻が、終わった時刻より後になる。食い違いは、捨てない。
	if err := w.desk.TakePatrol(context.Background(), w.badPatrol(-time.Minute, 0)); err != nil {
		t.Fatal(err)
	}
	if !w.desk.Snapshot().Halted {
		t.Fatal("時計が後ろに直された見回りの食い違いで、止まらなかった")
	}
}

func TestResumeWhileNotHaltedDoesNotDropRunningPatrol(t *testing.T) {
	w := newWorld(t)
	w.haltAndResume()
	w.now = w.now.Add(time.Hour)
	// 止めていないのに、再開の操作をした。そのとき進んでいた見回り (2 分かかった) の食い違いは、数える。
	if err := w.desk.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(time.Minute)
	if err := w.desk.TakePatrol(context.Background(), w.badPatrol(2*time.Minute, 0)); err != nil {
		t.Fatal(err)
	}
	if !w.desk.Snapshot().Halted {
		t.Fatal("止めていないときの再開の操作で、進んでいた見回りの食い違いを捨てた")
	}
}

func TestPatrolThatClaimsToHaveTakenTooLongIsStillCounted(t *testing.T) {
	// 1 日かかったと言う結果。始めた時刻が遠い昔・遠い先の結果 (時刻の差の計算があふれる)。どれも、捨てずに数える。
	starts := map[string]func(at time.Time) time.Time{
		"1 日前":   func(at time.Time) time.Time { return at.Add(-24 * time.Hour) },
		"1700 年": func(time.Time) time.Time { return time.Date(1700, 1, 1, 0, 0, 0, 0, time.UTC) },
		"2400 年": func(time.Time) time.Time { return time.Date(2400, 1, 1, 0, 0, 0, 0, time.UTC) },
	}
	for name, start := range starts {
		w := newWorld(t)
		w.haltAndResume()
		w.now = w.now.Add(time.Minute)
		p := w.badPatrol(0, 0)
		p.Started = start(p.At)
		if err := w.desk.TakePatrol(context.Background(), p); err != nil {
			t.Fatal(err)
		}
		if !w.desk.Snapshot().Halted {
			t.Fatalf("始めた時刻が %s の見回りの食い違いを、再開より前のものとして捨てた", name)
		}
	}
}
