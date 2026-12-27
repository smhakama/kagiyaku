// Package opener は「開封係」。頼まれた 1 件だけを開き、開く前に、数えて記録する所から許可を取る。
// 発送のときは、開いた後に、発送の月の鍵で封をし直す。
//
// 見本の限界: 秘密鍵は、このプログラムが読めるファイルに置く。同じ利用者のほかのプログラムも読める。
// 開封係を乗っ取られると、許可を取らずに開ける。
// 設計では、鍵の前に、回数を数えて止める鍵係のプログラムを置く (docs/decisions/ADR-016)。見本には入れていない。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §5.1 の 7・§5.4
package opener

import (
	"bytes"
	"context"
	"crypto/hpke"
	"errors"
	"fmt"

	"kagiyaku.example/sample/internal/envelope"
	"kagiyaku.example/sample/internal/inputcheck"
	"kagiyaku.example/sample/internal/keyring"
	"kagiyaku.example/sample/internal/ledger"
)

const maxFieldRunes = 200

var (
	ErrNotPermitted = errors.New("opener: 許可が取れないので開かない")
	ErrBadContent   = errors.New("opener: 封の中身の形が正しくない")
	ErrNotResealed  = errors.New("opener: 封をし直せないので、届け先を渡さない")
)

// Address は届け先。封の中身であり、保管場所には書き戻さない。
type Address struct {
	OrderID string `json:"order_id"`
	Name    string `json:"name"`
	Postal  string `json:"postal"`
	Address string `json:"address"`
	Phone   string `json:"phone"`
}

// Request は開封の求め。誰が・どの注文を・何のために、を持つ。
type Request struct {
	OrderID string
	Actor   string
	Role    string
	Reason  string
	Ref     string
}

// EnvelopeStore は、封を封のまま返し、封をし直した封に置き換える保管場所。
type EnvelopeStore interface {
	Get(orderID string) (envelope.Envelope, error)
	Replace(old, next envelope.Envelope) error
}

// Keys は鍵の置き場。
type Keys interface {
	PrivateKey(name string) (hpke.PrivateKey, error)
	// ShipKey は、今月の発送用の鍵の名前と公開鍵を返す。
	ShipKey() (string, []byte, error)
}

// Permitter は、数えて記録する所。許可を返すか、エラーを返す。
type Permitter interface {
	Permit(ctx context.Context, req ledger.Request) (ledger.Record, error)
}

// Opener は開封係。
type Opener struct {
	keys   Keys
	store  EnvelopeStore
	permit Permitter
}

func New(keys Keys, store EnvelopeStore, permit Permitter) *Opener {
	return &Opener{keys: keys, store: store, permit: permit}
}

// parseAddress は封の中身を読む。中身は外から来た入力なので、信用しない。
// 知らない項目・後ろの余り・長すぎる値・制御文字・書式文字・行と段落の区切りがあれば受け付けない。
// 目に見えない文字を全部断るわけではない (inputcheck の説明)。
func parseAddress(plaintext []byte) (Address, error) {
	var addr Address
	if err := inputcheck.DecodeStrict(bytes.NewReader(plaintext), &addr); err != nil {
		return Address{}, ErrBadContent
	}
	for _, field := range []string{addr.OrderID, addr.Name, addr.Postal, addr.Address, addr.Phone} {
		if !inputcheck.CleanText(field, maxFieldRunes) { // 守り:中身を信用しない
			return Address{}, ErrBadContent
		}
	}
	if addr.Name == "" || addr.Address == "" {
		return Address{}, ErrBadContent
	}
	return addr, nil
}

// opened は、開いた封と、その中身。
type opened struct {
	env       envelope.Envelope
	plaintext []byte
	addr      Address
}

// open は、封を取る → 許可を取る (記録が先に書かれる) → 鍵を取る → 開く、の順に行う。
func (o *Opener) open(ctx context.Context, req Request) (opened, error) {
	env, err := o.store.Get(req.OrderID)
	if err != nil {
		return opened{}, err
	}
	_, err = o.permit.Permit(ctx, ledger.Request{
		Actor:   req.Actor,
		Role:    req.Role,
		OrderID: req.OrderID,
		Purpose: env.Purpose,
		Reason:  req.Reason,
		Ref:     req.Ref,
	})
	if err != nil { // 守り:記録が先
		return opened{}, fmt.Errorf("%w: %w", ErrNotPermitted, err)
	}
	priv, err := o.keys.PrivateKey(env.KeyID)
	if err != nil {
		return opened{}, err
	}
	plaintext, err := envelope.Open(priv, env)
	if err != nil {
		return opened{}, err
	}
	addr, err := parseAddress(plaintext)
	if err != nil {
		return opened{}, err
	}
	if addr.OrderID != req.OrderID { // 守り:中身の注文番号
		return opened{}, ErrBadContent
	}
	return opened{env: env, plaintext: plaintext, addr: addr}, nil
}

// Open は 1 件の封を開く。封はし直さない。
func (o *Opener) Open(ctx context.Context, req Request) (Address, error) {
	got, err := o.open(ctx, req)
	return got.addr, err
}

// Ship は、発送のために 1 件の封を開き、今月の発送用の鍵で封をし直して、元の封と置き換える。
// 置き換えが終わるまで、届け先を渡さない。
// すでに発送用の鍵で封をしてある注文は、開くだけにする (し直すと、鍵を捨てる時期が延びるため)。
// 2 つ目の値は、この呼び出しで封をし直したかどうか。
func (o *Opener) Ship(ctx context.Context, req Request) (Address, bool, error) {
	got, err := o.open(ctx, req)
	if err != nil {
		return Address{}, false, err
	}
	if keyring.IsShipKey(got.env.KeyID) { // 守り:期限を延ばさない
		return got.addr, false, nil
	}
	if err := o.reseal(got); err != nil { // 守り:し直せなければ渡さない
		return Address{}, false, fmt.Errorf("%w: %w", ErrNotResealed, err)
	}
	return got.addr, true, nil
}

func (o *Opener) reseal(got opened) error {
	name, pub, err := o.keys.ShipKey()
	if err != nil {
		return err
	}
	next, err := envelope.Seal(pub, got.env.Purpose, name, got.env.OrderID, got.plaintext)
	if err != nil {
		return err
	}
	return o.store.Replace(got.env, next)
}
