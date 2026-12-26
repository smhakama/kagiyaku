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
	"time"

	"sealedcheckout.example/sample/internal/envelope"
)

// leftoverAge は、書きかけを「前の回の残り」と見なすまでの時間。
const leftoverAge = time.Hour

var (
	ErrDuplicate = errors.New("innerstore: 同じ注文の番号の封がすでにある")
	ErrNotFound  = errors.New("innerstore: その注文の封が無い")
	ErrCorrupt   = errors.New("innerstore: 保管してある封の形が正しくない")
)

// Store は封をファイルで保管する。1 つの注文に 1 つのファイル。
type Store struct {
	dir string
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("innerstore: 保管場所を作れない: %w", err)
	}
	// 前に途中で止まったときの書きかけを消す。いま別のプログラムが書いている最中のものを消さないように、
	// 古いものだけを消す。
	leftovers, err := filepath.Glob(filepath.Join(dir, ".incoming-*"))
	if err != nil {
		return nil, fmt.Errorf("innerstore: 保管場所を調べられない: %w", err)
	}
	for _, path := range leftovers {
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

// Put は封を保管する。同じ注文の番号の封が 2 度来たら受けない。前の封は書き換えない。
//
// 書きかけのファイルを残さないために、いったん別の名前で書き終えてから、注文の番号の名前を付ける。
// 途中で失敗しても、注文の番号の名前のファイルは、書き終えた封だけになる。
func (s *Store) Put(env envelope.Envelope) error {
	if err := envelope.Validate(env); err != nil {
		return err
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".incoming-*")
	if err != nil {
		return fmt.Errorf("innerstore: 封を書けない: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("innerstore: 封を書けない: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("innerstore: 封を書けない: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("innerstore: 封を書けない: %w", err)
	}
	// Link は、同じ名前のファイルがすでにあれば失敗する。前の封を書き換えない。
	if err := os.Link(tmpName, s.path(env.OrderID)); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrDuplicate
		}
		return fmt.Errorf("innerstore: 封を置けない: %w", err)
	}
	return s.Sync()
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
