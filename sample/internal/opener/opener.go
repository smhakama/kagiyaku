// Package opener は「開封係」。頼まれた 1 件だけを開き、開く前に、数えて記録する所から許可を取る。
//
// 見本の限界: 秘密鍵は、このプログラムが読めるファイルに置く。同じ利用者のほかのプログラムも読める。
// 開封係を乗っ取られると、許可を取らずに開ける。
// 鍵を、回数の制限を自分で持つ装置に置く形は未決 (PROGRESS.md の Q10)。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §5.4
package opener

import (
	"bytes"
	"context"
	"crypto/hpke"
	"errors"
	"fmt"

	"sealedcheckout.example/sample/internal/envelope"
	"sealedcheckout.example/sample/internal/inputcheck"
	"sealedcheckout.example/sample/internal/ledger"
)

const maxFieldRunes = 200

var (
	ErrNotPermitted = errors.New("opener: 許可が取れないので開かない")
	ErrBadContent   = errors.New("opener: 封の中身の形が正しくない")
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

// EnvelopeStore は、封を封のまま返す保管場所。
type EnvelopeStore interface {
	Get(orderID string) (envelope.Envelope, error)
}

// Permitter は、数えて記録する所。許可を返すか、エラーを返す。
type Permitter interface {
	Permit(ctx context.Context, req ledger.Request) (ledger.Record, error)
}

// Opener は開封係。
type Opener struct {
	priv   hpke.PrivateKey
	store  EnvelopeStore
	permit Permitter
}

func New(priv hpke.PrivateKey, store EnvelopeStore, permit Permitter) *Opener {
	return &Opener{priv: priv, store: store, permit: permit}
}

// parseAddress は封の中身を読む。中身は外から来た入力なので、信用しない。
// 知らない項目・後ろの余り・長すぎる値・目に見えない文字があれば受け付けない。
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

// Open は 1 件の封を開く。順番は、封を取る → 許可を取る (記録が先に書かれる) → 開く。
func (o *Opener) Open(ctx context.Context, req Request) (Address, error) {
	env, err := o.store.Get(req.OrderID)
	if err != nil {
		return Address{}, err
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
		return Address{}, fmt.Errorf("%w: %w", ErrNotPermitted, err)
	}
	plaintext, err := envelope.Open(o.priv, env)
	if err != nil {
		return Address{}, err
	}
	addr, err := parseAddress(plaintext)
	if err != nil {
		return Address{}, err
	}
	if addr.OrderID != req.OrderID { // 守り:中身の注文番号
		return Address{}, ErrBadContent
	}
	return addr, nil
}
