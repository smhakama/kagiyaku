// Package watchdesk は、店の内側で「知らせから対応まで」を進める。
// 受け口へ知らせを取りに行き、店の端末の見回りの結果を受け、受付を止めるかを決める。
//
//   - 見回りで食い違いが出たら、受付を止める (知らせが無くても)。
//   - 顧客の知らせだけでは、止めない。知らせの後の見回りが、決めた回数つづけて正しければ、「再現しない」として係に回す。
//   - 見回りが、決めた回数つづけて終わらなければ、受付を止める (ユーザー 2026-12-29。ADR-028 の 11)。
//   - 再開は、人の操作でだけ行う。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §10.3
package watchdesk

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"kagiyaku.example/sample/internal/inputcheck"
	"kagiyaku.example/sample/internal/receiver"
)

const (
	maxResponseBytes = 4 * 1024 * 1024
	maxBodyBytes     = 16 * 1024
	maxFindings      = 100
	// DefaultCleanNeeded は、知らせの後に、正しい見回りが何回つづけば「再現しない」とするかの既定。
	DefaultCleanNeeded = 3
)

// Receiver は、受け口 1 つの宛先と合言葉。合言葉は、受け口ごとに別にする。
type Receiver struct {
	URL   string
	Token string
}

// Config は、机の設定。
type Config struct {
	Shop        string
	Receivers   []Receiver
	FrontURL    string
	HaltToken   string // 手前の入口を止める合言葉
	PatrolToken string // 店の端末が、見回りの結果を届ける合言葉
	AdminToken  string // 係が、状態を見て、再開する合言葉
	DataDir     string
	HaltMark    string // 内側が「封を取りに行かない」と知るための札の場所
	CleanNeeded int
	Now         func() time.Time
}

// Finding は、見回りで見つけた食い違い 1 件。
type Finding struct {
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Patrol は、店の端末の見回り 1 回の結果。Checked は、比べたものの数。
// Started は、見回りを始めた時刻 (店の端末の時計)。At は、終わった時刻。机は、2 つの差 (かかった時間) だけを使う。Started の無い結果は、At で比べる。
type Patrol struct {
	Shop        string    `json:"shop"`
	Started     time.Time `json:"started"`
	At          time.Time `json:"at"`
	OK          bool      `json:"ok"`
	Incomplete  bool      `json:"incomplete"` // 画面の読み込みが終わらなかった・本文を比べられなかった (食い違いは見つけていない)
	Checked     int       `json:"checked"`
	ListVersion int       `json:"list_version"`
	Findings    []Finding `json:"findings"`
}

// State は、机の今の状態。数は、確認の記録に使う。
type State struct {
	Halted            bool           `json:"halted"`
	FrontHalted       bool           `json:"front_halted"` // 手前の入口に、止める操作が届いたか
	HaltReason        string         `json:"halt_reason"`
	Pending           bool           `json:"pending"` // 知らせを受けて、見直しの途中か
	CleanCount        int            `json:"clean_count"`
	Reports           int            `json:"reports"` // 重なりを除いた知らせの数
	PatrolsOK         int            `json:"patrols_ok"`
	PatrolsBad        int            `json:"patrols_bad"`
	Escalations       int            `json:"escalations"`        // 「再現しない」として係に回した回数
	PendingTotal      int            `json:"pending_total"`      // 見直しに入ってからの、合った見回りの数 (知らせが来つづけても増える)
	PatrolsIncomplete int            `json:"patrols_incomplete"` // 終わらなかった見回りの数
	IncompleteRun     int            `json:"incomplete_run"`     // 終わらなかった見回りが、つづいている回数
	PatrolsStale      int            `json:"patrols_stale"`      // 再開より前に始まっていたので、数えなかった見回りの数
	ResumedAt         time.Time      `json:"resumed_at"`         // 最後に再開した時刻 (机の時計)
	Cursors           map[string]int `json:"cursors,omitempty"`
	SeenReportID      []string       `json:"seen_report_ids,omitempty"`
}

type event struct {
	At     time.Time        `json:"at"`
	Type   string           `json:"type"`
	Detail string           `json:"detail,omitempty"`
	Report *receiver.Report `json:"report,omitempty"`
	Patrol *Patrol          `json:"patrol,omitempty"`
}

// Desk は、机。
type Desk struct {
	mu    sync.Mutex
	cfg   Config
	state State
	seen  map[string]bool
	http  *http.Client
}

// New は、置き場に残した状態を読んで、机を作る。
func New(cfg Config) (*Desk, error) {
	if cfg.Shop == "" || cfg.HaltMark == "" || cfg.DataDir == "" {
		return nil, errors.New("watchdesk: 店・札の場所・置き場が要る")
	}
	if cfg.CleanNeeded < 1 {
		cfg.CleanNeeded = DefaultCleanNeeded
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	d := &Desk{cfg: cfg, seen: map[string]bool{}, state: State{Cursors: map[string]int{}}, http: &http.Client{
		Timeout: 10 * time.Second,
		// 別の宛先へ回されても、ついて行かない (合言葉を別の宛先へ送らない)。
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	raw, err := os.ReadFile(d.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &d.state); err != nil {
		return nil, fmt.Errorf("watchdesk: 状態を読めない: %w", err)
	}
	if d.state.Cursors == nil {
		d.state.Cursors = map[string]int{}
	}
	for _, id := range d.state.SeenReportID {
		d.seen[id] = true
	}
	return d, nil
}

func (d *Desk) statePath() string { return filepath.Join(d.cfg.DataDir, "state.json") }

func (d *Desk) save() error {
	raw, err := json.Marshal(d.state)
	if err != nil {
		return err
	}
	tmp := d.statePath() + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, d.statePath())
}

func (d *Desk) record(e event) {
	e.At = d.cfg.Now()
	raw, err := json.Marshal(e)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(d.cfg.DataDir, "events.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(raw, '\n'))
}

// Snapshot は、今の状態の写しを返す。
func (d *Desk) Snapshot() State {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.state
	s.SeenReportID = nil
	s.Cursors = nil
	return s
}

func (d *Desk) call(ctx context.Context, method, url, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxResponseBytes || (resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent) {
		return nil, fmt.Errorf("watchdesk: %s %s が status %d を返した", method, url, resp.StatusCode)
	}
	return raw, nil
}

// haltLocked は、受付を止める。内側の札を先に置き、それから手前の入口を止める。
// 手前の入口に届かなくても、止めたことにして、Poll のたびに届け直す。
func (d *Desk) haltLocked(ctx context.Context, reason string) error {
	if !d.state.Halted {
		d.state.Halted = true
		d.state.HaltReason = reason
		d.state.Pending = false
		d.record(event{Type: "halt", Detail: reason})
	}
	var errs []error
	if err := os.MkdirAll(filepath.Dir(d.cfg.HaltMark), 0o700); err != nil {
		errs = append(errs, err)
	} else if err := os.WriteFile(d.cfg.HaltMark, []byte(reason+"\n"), 0o600); err != nil { // 守り:内側の札を置く
		errs = append(errs, err)
	}
	// 手前の入口には、届いた後も、呼ばれるたびに送り直す (札を置くだけなので、何度送っても同じ)。
	// 1 度届いた後に、手前の札が消えること (置き場の作り直し・入口の入れ替え・止める合言葉での再開) があるためである。
	// 届いているはずの札が消えていたら、止め直したことを記録に残す (誰かが、手前の入口だけを再開した跡である)。
	if d.state.FrontHalted {
		var front struct {
			Halted *bool `json:"halted"`
		}
		raw, err := d.call(ctx, http.MethodGet, d.cfg.FrontURL+"/front-admin/state", d.cfg.HaltToken)
		if err == nil && json.Unmarshal(raw, &front) == nil && front.Halted != nil && !*front.Halted { // 守り:止め直したことを記録に残す
			d.record(event{Type: "halt_front_again", Detail: "手前の入口の札が消えていたので、止め直した"})
		}
	}
	if _, err := d.call(ctx, http.MethodPost, d.cfg.FrontURL+"/front-admin/halt", d.cfg.HaltToken); err != nil {
		d.record(event{Type: "halt_front_failed", Detail: err.Error()})
		d.state.FrontHalted = false // 守り:届かなくなったら、届いている扱いにしない
		errs = append(errs, err)
	} else {
		d.state.FrontHalted = true
	}
	return errors.Join(append(errs, d.save())...)
}

// Poll は、全部の受け口へ知らせを取りに行く。届かない受け口があっても、ほかの受け口は見る。
func (d *Desk) Poll(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var errs []error
	// 止め直しは、受け口を見に行くより前に行う (返事をしない受け口に時間を使い切られても、止め直しが届くように)。
	if d.state.Halted { // 守り:止めている間は、手前の入口を止め直す
		errs = append(errs, d.haltLocked(ctx, d.state.HaltReason))
	}
	for _, rc := range d.cfg.Receivers {
		raw, err := d.call(ctx, http.MethodGet, fmt.Sprintf("%s/inner/reports?after=%d", rc.URL, d.state.Cursors[rc.URL]), rc.Token)
		if err != nil {
			errs = append(errs, fmt.Errorf("受け口 %s: %w", rc.URL, err))
			continue
		}
		var page receiver.Page
		if err := json.Unmarshal(raw, &page); err != nil {
			errs = append(errs, fmt.Errorf("受け口 %s: 返事を読めない", rc.URL))
			continue
		}
		for _, report := range page.Reports {
			d.takeLocked(report, rc.URL)
		}
		d.state.Cursors[rc.URL] = page.Next
	}
	return errors.Join(append(errs, d.save())...)
}

// takeLocked は、知らせ 1 件を受ける。受け口は中身を判断しないので、ここで形と店を確かめ、重なりを除く。
func (d *Desk) takeLocked(report receiver.Report, from string) {
	if report.Validate() != nil || report.Shop != d.cfg.Shop { // 守り:知らせの形と店を確かめる
		d.record(event{Type: "report_ignored", Detail: from})
		return
	}
	if d.seen[report.ID] { // 守り:知らせの重なりを除く
		return
	}
	d.seen[report.ID] = true
	d.state.SeenReportID = append(d.state.SeenReportID, report.ID)
	d.state.Reports++
	d.record(event{Type: "report", Detail: from, Report: &report})
	if !d.state.Halted {
		// 顧客の知らせだけでは、止めない。店の端末の見直しを待つ。新しい知らせが来たら、数え直す。
		if !d.state.Pending {
			d.state.PendingTotal = 0
		}
		d.state.Pending = true
		d.state.CleanCount = 0
	}
}

// maxPatrolTook は、見回り 1 回の長さとして信じる上限。これより長いと言う結果は、再開より前に始まったものとして捨てない。
const maxPatrolTook = 10 * time.Minute

// TakePatrol は、店の端末の見回りの結果を受ける。
func (d *Desk) TakePatrol(ctx context.Context, p Patrol) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p.Shop != d.cfg.Shop || p.At.IsZero() || len(p.Findings) > maxFindings {
		return errors.New("watchdesk: 見回りの結果の形が正しくない")
	}
	d.record(event{Type: "patrol", Patrol: &p})
	// 止めている間に始まった見回りは、手前の入口の「止めています」の画面を見ている。再開の後に届いても、数えない (記録には残す)。
	// 始めた時刻は、机の時計で数え直す (届いた時刻から、かかった時間を引く)。店の端末の時計が、机とずれていても、変わらない。
	// 届くのが遅れた分は、始めた時刻が後ろにずれるので、数える側 (止まる側) に倒れる。
	// 始めた時刻の無い結果 (古い形) は、終わった時刻をそのまま使う (店の端末の時計なので、ずれの分だけ狂う)。
	began := p.At
	if !p.Started.IsZero() { // 守り:かかった時間は机の時計で数え直す
		took := p.At.Sub(p.Started)
		// 負の長さ (端末の時計が途中で戻された) と、見回りとしては長すぎる長さは、信じない。届いた時に始まったものとして、数える。
		if took < 0 || took > maxPatrolTook { // 守り:長すぎる見回りの長さを信じない
			took = 0
		}
		began = d.cfg.Now().Add(-took)
	}
	if began.Before(d.state.ResumedAt) { // 守り:再開より前に始まった見回りを数えない
		d.state.PatrolsStale++
		d.record(event{Type: "stale", Detail: "再開より前に始まった見回りなので、数えない"})
		return d.save()
	}
	// 終わらなかった見回りは、合ったとも、食い違ったとも数えない。決めた回数つづいたら、受付を止める。
	// すり替えた画面を全部送って、返事を終わらせない攻撃は、比べる所まで進ませないので、ここでしか止められない。
	// 店の画面が遅いだけのときも止まる (店の端末から開けない状態が、つづいているとき)。
	if p.Incomplete && len(p.Findings) == 0 { // 守り:終わらなかった見回りを合った回に数えない
		d.state.PatrolsIncomplete++
		d.state.IncompleteRun++
		if d.state.IncompleteRun >= d.cfg.CleanNeeded { // 守り:終わらない見回りがつづいたら止める
			return d.haltLocked(ctx, "店の端末の見回りが、つづけて終わらなかった")
		}
		return d.save()
	}
	d.state.IncompleteRun = 0
	// 比べたものが 0 の見回りは、「合っていた」に数えない (何も見ていないため)。
	if !p.OK || len(p.Findings) > 0 || p.Checked < 1 { // 守り:食い違いの見回りで止める
		d.state.PatrolsBad++
		return d.haltLocked(ctx, "店の端末の見回りで、食い違いが出た")
	}
	d.state.PatrolsOK++
	if d.state.Pending {
		d.state.CleanCount++
		d.state.PendingTotal++
		// 知らせが来るたびに数え直すので、嘘の知らせを送りつづけられると、いつまでも終わらない。
		// 見直しに入ってからの合った見回りが、決めた回数の 3 倍になったら、数え直しの途中でも係に回す。
		if d.state.CleanCount >= d.cfg.CleanNeeded || d.state.PendingTotal >= 3*d.cfg.CleanNeeded { // 守り:1 回の正しい画面で異常なしとしない
			d.state.Pending = false
			d.state.CleanCount = 0
			d.state.PendingTotal = 0
			d.state.Escalations++
			d.record(event{Type: "escalate", Detail: "知らせは再現しない。狙い撃ち・嘘の知らせ・更新の途中のずれのどれかを、係が調べる"})
		}
	}
	return d.save()
}

// Resume は、受付を再開する。人の操作でだけ呼ぶ。
// 実際の店では、この前に、外向きのサーバーを作り直して、配送の公開鍵を替える。見本は、その手順を示さない。
func (d *Desk) Resume(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	wasHalted := d.state.Halted
	if _, err := d.call(ctx, http.MethodPost, d.cfg.FrontURL+"/front-admin/resume", d.cfg.HaltToken); err != nil {
		return err
	}
	if err := os.Remove(d.cfg.HaltMark); err != nil && !errors.Is(err, os.ErrNotExist) {
		// 手前の入口は再開したのに、内側の札を消せなかった。止まったままの扱いに戻す (次の Poll が、入口を止め直す)。
		d.state.FrontHalted = false // 守り:再開で札を消せなければ止め直す
		return errors.Join(err, d.save())
	}
	d.state.Halted, d.state.FrontHalted, d.state.Pending = false, false, false
	d.state.HaltReason, d.state.CleanCount, d.state.PendingTotal, d.state.IncompleteRun = "", 0, 0, 0
	if wasHalted { // 守り:止めていないときの再開で時刻を進めない
		d.state.ResumedAt = d.cfg.Now() // 守り:再開の時刻を覚える
	}
	d.record(event{Type: "resume", Detail: "人の操作"})
	return d.save()
}

func (d *Desk) require(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		want := "Bearer " + token
		if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 { // 守り:机の合言葉
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (d *Desk) handlePatrol(w http.ResponseWriter, r *http.Request) {
	var p Patrol
	if err := inputcheck.DecodeStrict(http.MaxBytesReader(w, r.Body, maxBodyBytes), &p); err != nil {
		http.Error(w, "invalid", http.StatusBadRequest)
		return
	}
	if err := d.TakePatrol(r.Context(), p); err != nil {
		// 止める途中で失敗したときも、札は置いてある。店の端末には、失敗を返す。
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Desk) handleState(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(d.Snapshot())
}

func (d *Desk) handleResume(w http.ResponseWriter, r *http.Request) {
	if err := d.Resume(r.Context()); err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Handler は、机の口をまとめる。店の中だけで使う。
func (d *Desk) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /patrol", d.require(d.cfg.PatrolToken, d.handlePatrol))
	mux.HandleFunc("GET /state", d.require(d.cfg.AdminToken, d.handleState))
	mux.HandleFunc("POST /resume", d.require(d.cfg.AdminToken, d.handleResume))
	return mux
}

// Call は、動いている机の口を呼ぶ (命令から使う)。
func Call(ctx context.Context, method, url, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(nil))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return nil, fmt.Errorf("watchdesk: status %d", resp.StatusCode)
	}
	return raw, nil
}
