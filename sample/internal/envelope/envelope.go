// Package envelope は、届け先などのデータに「封」をする処理と、封を開く処理を持つ。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §4・§5.1
package envelope

import (
	"crypto/ecdh"
	"crypto/hpke"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
)

// Version は封の形式の版。info に入るので、版が違う封は開かない。
const Version = 1

// MaxSealedBytes は封 1 つの大きさの上限。外から来る入力なので上限を置く。
const MaxSealedBytes = 8 * 1024

// PurposeShipping は配送用の封を表す。見本の第 1 段ではこれだけを使う。
const PurposeShipping = "shipping"

var (
	// 区切り文字 "|" を含まない形に絞り、info の読み違いを防ぐ。
	orderIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
	keyIDPattern   = regexp.MustCompile(`^[A-Za-z0-9-]{1,32}$`)

	ErrInvalidField = errors.New("envelope: 封の項目の形が正しくない")
	ErrTooLarge     = errors.New("envelope: 封が大きすぎる")
	ErrOpenFailed   = errors.New("envelope: 封を開けない")
)

// Envelope は封 1 つ。中身 (Sealed) のほかは、外向きのサーバーが読める。
type Envelope struct {
	V       int    `json:"v"`
	Purpose string `json:"purpose"`
	KeyID   string `json:"key_id"`
	OrderID string `json:"order_id"`
	// Sealed は、HPKE の enc と暗号文をつなげたものを base64 にした値。
	Sealed string `json:"sealed"`
}

func kem() hpke.KEM   { return hpke.DHKEM(ecdh.X25519()) }
func kdf() hpke.KDF   { return hpke.HKDFSHA256() }
func aead() hpke.AEAD { return hpke.AES256GCM() }

// Info は、封を用途・鍵・注文の番号に結び付ける値を作る。
// 別の注文や別の用途へ付け替えた封は、この値が合わずに開かない。
func Info(purpose, keyID, orderID string) ([]byte, error) {
	if purpose != PurposeShipping || !keyIDPattern.MatchString(keyID) || !orderIDPattern.MatchString(orderID) {
		return nil, ErrInvalidField
	}
	return fmt.Appendf(nil, "sealed-checkout/v%d|%s|%s|%s", Version, purpose, keyID, orderID), nil
}

// GenerateKey は、封を開く鍵と、封をするための公開鍵を作る。
func GenerateKey() (hpke.PrivateKey, []byte, error) {
	priv, err := kem().GenerateKey()
	if err != nil {
		return nil, nil, fmt.Errorf("envelope: 鍵を作れない: %w", err)
	}
	return priv, priv.PublicKey().Bytes(), nil
}

// ParsePrivateKey は、保存してあった鍵を読み込む。
func ParsePrivateKey(raw []byte) (hpke.PrivateKey, error) {
	priv, err := kem().NewPrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("envelope: 鍵を読めない: %w", err)
	}
	return priv, nil
}

// Seal は公開鍵で封をする。公開鍵だけで行えるので、端末でも同じことができる。
func Seal(publicKey []byte, purpose, keyID, orderID string, plaintext []byte) (Envelope, error) {
	info, err := Info(purpose, keyID, orderID)
	if err != nil {
		return Envelope{}, err
	}
	pub, err := kem().NewPublicKey(publicKey)
	if err != nil {
		return Envelope{}, fmt.Errorf("envelope: 公開鍵を読めない: %w", err)
	}
	sealed, err := hpke.Seal(pub, kdf(), aead(), info, plaintext)
	if err != nil {
		return Envelope{}, fmt.Errorf("envelope: 封をできない: %w", err)
	}
	if len(sealed) > MaxSealedBytes {
		return Envelope{}, ErrTooLarge
	}
	return Envelope{
		V:       Version,
		Purpose: purpose,
		KeyID:   keyID,
		OrderID: orderID,
		Sealed:  base64.StdEncoding.EncodeToString(sealed),
	}, nil
}

// Validate は、封を開かずに分かる範囲で形を確かめる。外向きのサーバーも使う。
func Validate(env Envelope) error {
	if env.V != Version {
		return ErrInvalidField
	}
	if _, err := Info(env.Purpose, env.KeyID, env.OrderID); err != nil {
		return err
	}
	// 先に文字の長さで絞ってから戻す。上限は、戻した後の長さで比べる (Seal と同じ数え方)。
	if len(env.Sealed) > base64.StdEncoding.EncodedLen(MaxSealedBytes) {
		return ErrTooLarge
	}
	sealed, err := base64.StdEncoding.DecodeString(env.Sealed)
	if err != nil || len(sealed) == 0 {
		return ErrInvalidField
	}
	if len(sealed) > MaxSealedBytes {
		return ErrTooLarge
	}
	return nil
}

// Open は封を開く。失敗の理由は細かく返さない (外から来た封への手がかりにしない)。
func Open(priv hpke.PrivateKey, env Envelope) ([]byte, error) {
	if err := Validate(env); err != nil {
		return nil, err
	}
	info, err := Info(env.Purpose, env.KeyID, env.OrderID)
	if err != nil {
		return nil, err
	}
	sealed, err := base64.StdEncoding.DecodeString(env.Sealed)
	if err != nil {
		return nil, ErrInvalidField
	}
	plaintext, err := hpke.Open(priv, kdf(), aead(), info, sealed)
	if err != nil {
		return nil, ErrOpenFailed
	}
	return plaintext, nil
}
