// Package innerstore は「内側の保管場所」。外向きのサーバーから取ってきた封を、封のまま置く。
// ここには鍵も平文も置かない。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §2・§5.1
package innerstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kagiyaku.example/sample/internal/envelope"
)

// sinceFile は、保管場所をいつから使っているかの目印。名前が ".json" で終わらないので、封としては読まれない。
const sinceFile = ".since"

// leftoverAge は、書きかけを「前の回の残り」と見なすまでの時間。
const leftoverAge = time.Hour

// incomingPrefix は、書きかけのファイルの名前の前半。incomingPattern は、CreateTemp に渡す形。
const (
	incomingPrefix  = ".incoming-"
	incomingPattern = incomingPrefix + "*"
)

var (
	ErrDuplicate = errors.New("innerstore: 同じ注文の番号の封がすでにある")
	ErrNotFound  = errors.New("innerstore: その注文の封が無い")
	ErrCorrupt   = errors.New("innerstore: 保管してある封の形が正しくない")
	ErrChanged   = errors.New("innerstore: 置き換える相手の封が、保管してある封と違う")
	ErrNoStore   = errors.New("innerstore: 封の保管場所が無い")
	ErrBadMark   = errors.New("innerstore: 保管場所をいつから使っているかの目印を読めない")
)

// Store は封をファイルで保管する。1 つの注文に 1 つのファイル。
type Store struct {
	dir string
}

// Open は、すでにある保管場所を開く。無ければ作らずに ErrNoStore を返す。
// 鍵を捨てる前の確かめに使う: 保管場所が無いことを、封が無いことと読み違えないため。
func Open(dir string) (*Store, error) {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.IsDir()) { // 守り:保管場所が無ければ開かない
		return nil, fmt.Errorf("%w: %s", ErrNoStore, dir)
	}
	if err != nil {
		return nil, fmt.Errorf("innerstore: 保管場所を調べられない: %w", err)
	}
	return New(dir)
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("innerstore: 保管場所を作れない: %w", err)
	}
	// 保管場所を作ったことを、親の置き場に書き切る (親より上を作った場合は見ていない)。
	if err := syncDir(filepath.Dir(dir)); err != nil {
		return nil, err
	}
	// 前に途中で止まったときの書きかけを消す。いま別のプログラムが書いている最中のものを消さないように、
	// 古いものだけを消す。
	// 保管場所の名前に記号 ("[" など) があっても動くように、名前の前半を自分で比べる。
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("innerstore: 保管場所を調べられない: %w", err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), incomingPrefix) { // 守り:保管場所の書きかけだけを消す
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) || (err == nil && time.Since(info.ModTime()) < leftoverAge) {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("innerstore: 書きかけを消せない: %w", err)
		}
	}
	return &Store{dir: dir}, nil
}

// path は注文の番号からファイルの場所を作る。番号の形は Validate で絞ってあるので、
// 保管場所の外を指す名前 ("../" など) は入らない。
func (s *Store) path(orderID string) string {
	return filepath.Join(s.dir, orderID+".json")
}

// writeTemp は、封を別の名前で書き終えて、その名前を返す。使い終えたら、呼ぶ側が消す。
func (s *Store) writeTemp(env envelope.Envelope) (string, error) {
	raw, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.dir, incomingPattern)
	if err != nil {
		return "", fmt.Errorf("innerstore: 封を書けない: %w", err)
	}
	_, writeErr := tmp.Write(raw)
	if err := errors.Join(writeErr, tmp.Sync(), tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return "", fmt.Errorf("innerstore: 封を書けない: %w", err)
	}
	return tmp.Name(), nil
}

// Put は封を保管する。同じ注文の番号の封が 2 度来たら受けない。前の封は書き換えない。
//
// 書きかけのファイルを残さないために、いったん別の名前で書き終えてから、注文の番号の名前を付ける。
// 途中で失敗しても、注文の番号の名前のファイルは、書き終えた封だけになる。
func (s *Store) Put(env envelope.Envelope) error {
	if err := envelope.Validate(env); err != nil {
		return err
	}
	tmpName, err := s.writeTemp(env)
	if err != nil {
		return err
	}
	defer os.Remove(tmpName)
	// Link は、同じ名前のファイルがすでにあれば失敗する。前の封を書き換えない。
	if err := os.Link(tmpName, s.path(env.OrderID)); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrDuplicate
		}
		return fmt.Errorf("innerstore: 封を置けない: %w", err)
	}
	return s.Sync()
}

// Replace は、保管してある封 old を、封をし直した next に置き換える。old のファイルは next に置き換わる
// (記憶装置の中に残るかは見ていない)。
// 名前の付け替え 1 回で置き換えるので、途中で止まっても、old か next のどちらかが残る。
func (s *Store) Replace(old, next envelope.Envelope) error {
	if err := envelope.Validate(next); err != nil {
		return err
	}
	kept, err := s.Get(old.OrderID)
	if err != nil {
		return err
	}
	if kept != old || next.OrderID != old.OrderID { // 守り:置き換える相手
		return ErrChanged
	}
	tmpName, err := s.writeTemp(next)
	if err != nil {
		return err
	}
	defer os.Remove(tmpName)
	if err := os.Rename(tmpName, s.path(old.OrderID)); err != nil {
		return fmt.Errorf("innerstore: 封を置き換えられない: %w", err)
	}
	return s.Sync()
}

// OrdersByKey は、保管してある封を、封をした鍵の名前ごとに分けて、注文の番号を返す。
// 読めない封が 1 つでもあれば、エラーにする (その封の鍵が分からないまま、鍵を捨てさせないため)。
func (s *Store) OrdersByKey() (map[string][]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("innerstore: 保管場所を読めない: %w", err)
	}
	byKey := map[string][]string{}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		env, err := s.Get(id)
		if err != nil { // 守り:読めない封を飛ばさない
			return nil, fmt.Errorf("innerstore: 封 %q を読めない: %w", id, err)
		}
		byKey[env.KeyID] = append(byKey[env.KeyID], id)
	}
	return byKey, nil
}

// Since は、この保管場所をいつから使っているかを返す。目印が無ければ、now を書いて返す。
//
// 鍵を捨てる前の確かめに使う。保管場所が失われて作り直されると、目印も新しくなるので、
// 「作り直す前に受けた封は、ここには無いかもしれない」と分かる。
// 古い控えから戻した場合は、目印も古いまま戻るので、見分けられない。
func (s *Store) Since(now time.Time) (time.Time, error) {
	since, err := s.readSince()
	if !errors.Is(err, os.ErrNotExist) {
		return since, err
	}
	since = now.UTC().Truncate(time.Second)
	tmp, err := os.CreateTemp(s.dir, incomingPattern)
	if err != nil {
		return time.Time{}, fmt.Errorf("innerstore: 目印を書けない: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.WriteString(since.Format(time.RFC3339) + "\n")
	if err := errors.Join(writeErr, tmp.Sync(), tmp.Close()); err != nil {
		return time.Time{}, fmt.Errorf("innerstore: 目印を書けない: %w", err)
	}
	// Link は、目印がすでにあれば失敗する。別のプログラムが先に書いていれば、そちらを 1 度だけ読み直す。
	if err := os.Link(tmp.Name(), filepath.Join(s.dir, sinceFile)); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return time.Time{}, fmt.Errorf("innerstore: 目印を置けない: %w", err)
		}
		if since, err = s.readSince(); err != nil {
			return time.Time{}, fmt.Errorf("%w: %w", ErrBadMark, err)
		}
		return since, nil
	}
	return since, s.Sync()
}

// readSince は、目印を読む。無ければ os.ErrNotExist を、形が正しくなければ ErrBadMark を返す。
func (s *Store) readSince() (time.Time, error) {
	raw, err := os.ReadFile(filepath.Join(s.dir, sinceFile))
	if errors.Is(err, os.ErrNotExist) {
		return time.Time{}, os.ErrNotExist
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("innerstore: 目印を読めない: %w", err)
	}
	since, err := time.Parse(time.RFC3339, strings.TrimSuffix(string(raw), "\n"))
	if err != nil || !strings.HasSuffix(string(raw), "\n") { // 守り:目印の形
		return time.Time{}, fmt.Errorf("%w: %s", ErrBadMark, sinceFile)
	}
	return since, nil
}

// Sync は、封を置いたことを、保管場所ごと記憶装置に書き切る。
func (s *Store) Sync() error {
	return syncDir(s.dir)
}

// syncDir は、ファイルを置いたことを、置き場ごと記憶装置に書き切る。
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("innerstore: 置き場を開けない: %w", err)
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("innerstore: 置き場を書き切れない: %w", err)
	}
	return nil
}

// Get は封を封のまま返す。保管してあるファイルも信用しない。形と注文の番号を確かめてから返す。
func (s *Store) Get(orderID string) (envelope.Envelope, error) {
	// 注文の番号の形を確かめてから、ファイルの場所を作る。保管場所の外を指す名前は受け付けない。
	if _, err := envelope.Info(envelope.PurposeShipping, "k", orderID); err != nil { // 守り:保管場所の外を読まない
		return envelope.Envelope{}, ErrNotFound
	}
	raw, err := os.ReadFile(s.path(orderID))
	if errors.Is(err, os.ErrNotExist) {
		return envelope.Envelope{}, ErrNotFound
	}
	if err != nil {
		return envelope.Envelope{}, fmt.Errorf("innerstore: 封を読めない: %w", err)
	}
	var env envelope.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return envelope.Envelope{}, fmt.Errorf("innerstore: 封を読めない: %w", err)
	}
	if envelope.Validate(env) != nil || env.OrderID != orderID { // 守り:保管した封の形
		return envelope.Envelope{}, ErrCorrupt
	}
	return env, nil
}
