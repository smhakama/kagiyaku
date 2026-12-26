// Package ledger は「件数を数えて記録する所」。開封係とは別のプロセスで動かす。
//
// 開封の求めを受けると、上限を確かめ、記録を書いてから許可を返す。
// 記録は前の記録のハッシュを含む。何が分かり、何が分からないかは sample/README.md の「見本の中での仮の選び」。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §2・§5.4
package ledger

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"sealedcheckout.example/sample/internal/inputcheck"
)

const (
	OutcomePermitted = "permitted"
	OutcomeRefused   = "refused"

	maxFieldRunes = 200
	maxLineBytes  = 64 * 1024
)

var (
	ErrOverLimit      = errors.New("ledger: 1 日の件数の上限を超えた")
	ErrInvalidRequest = errors.New("ledger: 求めの形が正しくない")
	ErrBrokenChain    = errors.New("ledger: 記録のつながりが壊れている")
	ErrStopped        = errors.New("ledger: 記録を書けなかったので、許可を止めている")

	orderIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
)

// Request は開封の求め。誰が・どの注文を・どの用途で・何のために、を持つ。
type Request struct {
	Actor   string `json:"actor"`
	Role    string `json:"role"`
	OrderID string `json:"order_id"`
	Purpose string `json:"purpose"`
	Reason  string `json:"reason"`
	// Ref は、ほかの記録と突き合わせられる値 (問い合わせの番号・出荷の番号など)。
	Ref string `json:"ref"`
}

// Record は記録 1 件。開いた中身は入れない。
type Record struct {
	Seq      int     `json:"seq"`
	Time     string  `json:"time"`
	Outcome  string  `json:"outcome"`
	Request  Request `json:"request"`
	PrevHash string  `json:"prev_hash"`
	Hash     string  `json:"hash"`
}

// Ledger は記録のファイルと、今日の件数を持つ。
type Ledger struct {
	mu   sync.Mutex
	path string
	// perActorPerDay は、担当者 1 人が 1 日に開ける件数の上限。
	perActorPerDay int
	now            func() time.Time
	seq            int
	lastHash       string
	counts         map[string]int
	// stopped は、記録の書き込みに 1 度でも失敗したら true になる。その後は許可を出さない。
	stopped bool
}

func validText(s string, required bool) bool {
	if s == "" {
		return !required
	}
	return inputcheck.CleanText(s, maxFieldRunes)
}

func validate(req Request) error {
	if !orderIDPattern.MatchString(req.OrderID) {
		return ErrInvalidRequest
	}
	// 担当者の開封には、突き合わせられる値を必ず添える。
	if !validText(req.Actor, true) || !validText(req.Role, true) || !validText(req.Purpose, true) ||
		!validText(req.Reason, true) || !validText(req.Ref, true) {
		return ErrInvalidRequest
	}
	return nil
}

func hashRecord(rec Record) (string, error) {
	rec.Hash = ""
	raw, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func countKey(day string, req Request) string {
	return day + "|" + req.Actor
}

func dayOf(timestamp string) string {
	if len(timestamp) < 10 {
		return ""
	}
	return timestamp[:10]
}

// readRecords は記録のファイルを読み、つながりを確かめる。
func readRecords(path string) ([]Record, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ledger: 記録を開けない: %w", err)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	// 最後の行が改行で終わっていなければ、次の記録が同じ行につながってしまう。書きかけとして扱う。
	if raw[len(raw)-1] != '\n' {
		return nil, ErrBrokenChain
	}
	var records []Record
	prev := ""
	// 行は改行 1 文字だけで分ける。行の終わりのほかの文字 (復帰など) は、行の中身として比べる。
	for _, line := range bytes.Split(raw[:len(raw)-1], []byte("\n")) {
		if len(line) > maxLineBytes {
			return nil, ErrBrokenChain
		}
		var rec Record
		if err := json.Unmarshal(line, &rec); err != nil {
			return nil, ErrBrokenChain
		}
		want, err := hashRecord(rec)
		if err != nil {
			return nil, err
		}
		if rec.Seq != len(records)+1 || rec.PrevHash != prev || rec.Hash != want { // 守り:記録の鎖
			return nil, ErrBrokenChain
		}
		// 行が、この記録を書き出した形と 1 文字も違わないことを確かめる (知らない項目の足し込みなどを見つける)。
		canonical, err := json.Marshal(rec)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(canonical, line) { // 守り:記録の行の形
			return nil, ErrBrokenChain
		}
		prev = rec.Hash
		records = append(records, rec)
	}
	return records, nil
}

// VerifyFile は記録のつながりを確かめ、件数を返す。ファイルが無いときは、エラーにする
// (場所の打ち間違いを「0 件で正しい」と見せないため)。
func VerifyFile(path string) (int, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, fmt.Errorf("ledger: 記録を開けない: %w", err)
	}
	records, err := readRecords(path)
	return len(records), err
}

// Open は記録のファイルを読み込んで、続きから書けるようにする。壊れていれば始めない。
func Open(path string, perActorPerDay int, now func() time.Time) (*Ledger, error) {
	records, err := readRecords(path)
	if err != nil {
		return nil, err
	}
	l := &Ledger{path: path, perActorPerDay: perActorPerDay, now: now, counts: map[string]int{}}
	for _, rec := range records {
		l.seq = rec.Seq
		l.lastHash = rec.Hash
		if rec.Outcome == OutcomePermitted {
			l.counts[countKey(dayOf(rec.Time), rec.Request)]++
		}
	}
	return l, nil
}

func (l *Ledger) append(rec Record) error {
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("ledger: 記録を書けない: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("ledger: 記録を書けない: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("ledger: 記録を書けない: %w", err)
	}
	if rec.Seq == 1 {
		// 最初の記録では、ファイルを作ったことも、置き場ごと記憶装置に書き切る。
		dir, err := os.Open(filepath.Dir(l.path))
		if err != nil {
			return fmt.Errorf("ledger: 記録を書けない: %w", err)
		}
		defer dir.Close()
		if err := dir.Sync(); err != nil {
			return fmt.Errorf("ledger: 記録を書けない: %w", err)
		}
	}
	return nil
}

// Permit は、上限を確かめ、記録を書いてから許可を返す。
// 記録を書けなければ、許可を返さない。上限で断った求めも記録に残す。
func (l *Ledger) Permit(req Request) (Record, error) {
	if err := validate(req); err != nil {
		return Record{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped {
		return Record{}, ErrStopped
	}

	timestamp := l.now().Format(time.RFC3339)
	key := countKey(dayOf(timestamp), req)
	outcome := OutcomePermitted
	if l.counts[key] >= l.perActorPerDay { // 守り:上限
		outcome = OutcomeRefused
	}
	rec := Record{Seq: l.seq + 1, Time: timestamp, Outcome: outcome, Request: req, PrevHash: l.lastHash}
	hash, err := hashRecord(rec)
	if err != nil {
		return Record{}, err
	}
	rec.Hash = hash
	if err := l.append(rec); err != nil { // 守り:書けなければ許可しない
		// 途中まで書けたかもしれない。記録のつながりを保てないので、以後は許可を出さない。
		l.stopped = true
		return Record{}, fmt.Errorf("%w: %w", ErrStopped, err)
	}
	l.seq = rec.Seq
	l.lastHash = rec.Hash
	if outcome == OutcomeRefused {
		return rec, ErrOverLimit
	}
	l.counts[key]++
	return rec, nil
}
