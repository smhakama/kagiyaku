package envelope

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hpke"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
)

const testOrderID = "order-0001-abcd"

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// RFC 9180 の付録 A.1.1 の値で、Go の HPKE が RFC のとおりに開くことを確かめる。
// (この見本が使う組み合わせは AES-256-GCM だが、RFC の試験用の値があるのは AES-128-GCM。)
func TestGoHPKEMatchesRFC9180VectorA11(t *testing.T) {
	// Arrange
	skR := mustHex(t, "4612c550263fc8ad58375df3f557aac531d26850903e55a9f23f21d8534e8ac8")
	enc := mustHex(t, "37fda3567bdbd628e88668c3c8d7e97d1d1253b6d4ea6d44c150f741f1bf4431")
	info := mustHex(t, "4f6465206f6e2061204772656369616e2055726e")
	aad := mustHex(t, "436f756e742d30")
	ct := mustHex(t, "f938558b5d72f1a23810b4be2ab4f84331acc02fc97babc53a52ae8218a355a96d8770ac83d07bea87e13c512a")
	wantPT := mustHex(t, "4265617574792069732074727574682c20747275746820626561757479")
	priv, err := hpke.DHKEM(ecdh.X25519()).NewPrivateKey(skR)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	r, err := hpke.NewRecipient(enc, priv, hpke.HKDFSHA256(), hpke.AES128GCM(), info)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Open(aad, ct)

	// Assert
	if err != nil {
		t.Fatalf("RFC の値を開けない: %v", err)
	}
	if !bytes.Equal(got, wantPT) {
		t.Fatalf("中身が RFC と違う: %x", got)
	}
}

func TestSealThenOpenReturnsPlaintext(t *testing.T) {
	priv, pub, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	want := []byte(`{"name":"試験 太郎"}`)

	env, err := Seal(pub, PurposeShipping, "k1", testOrderID, want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(priv, env)

	if err != nil {
		t.Fatalf("開けない: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("中身が違う: %s", got)
	}
}

func TestSealedValueDoesNotContainPlaintext(t *testing.T) {
	_, pub, _ := GenerateKey()
	secret := []byte("tokyo-secret-address-12345")

	env, err := Seal(pub, PurposeShipping, "k1", testOrderID, secret)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(env.Sealed)

	if bytes.Contains(raw, secret) {
		t.Fatal("封の中に平文がそのまま入っている")
	}
}

func TestOpenFailsWithAnotherKey(t *testing.T) {
	_, pub, _ := GenerateKey()
	otherPriv, _, _ := GenerateKey()
	env, _ := Seal(pub, PurposeShipping, "k1", testOrderID, []byte("x"))

	_, err := Open(otherPriv, env)

	if !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("別の鍵で開いてはいけない: %v", err)
	}
}

func TestOpenFailsWhenSealedIsTampered(t *testing.T) {
	priv, pub, _ := GenerateKey()
	env, _ := Seal(pub, PurposeShipping, "k1", testOrderID, []byte("x"))
	raw, _ := base64.StdEncoding.DecodeString(env.Sealed)
	raw[len(raw)-1] ^= 0x01
	tampered := env
	tampered.Sealed = base64.StdEncoding.EncodeToString(raw)

	_, err := Open(priv, tampered)

	if !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("書き換えた封を開いてはいけない: %v", err)
	}
}

func TestOpenFailsWhenMovedToAnotherOrder(t *testing.T) {
	priv, pub, _ := GenerateKey()
	env, _ := Seal(pub, PurposeShipping, "k1", testOrderID, []byte("x"))
	moved := env
	moved.OrderID = "order-9999-zzzz"

	_, err := Open(priv, moved)

	if !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("別の注文へ付け替えた封を開いてはいけない: %v", err)
	}
}

func TestOpenFailsWhenKeyIDIsChanged(t *testing.T) {
	priv, pub, _ := GenerateKey()
	env, _ := Seal(pub, PurposeShipping, "k1", testOrderID, []byte("x"))
	changed := env
	changed.KeyID = "k2"

	_, err := Open(priv, changed)

	if !errors.Is(err, ErrOpenFailed) {
		t.Fatalf("鍵の名前を変えた封を開いてはいけない: %v", err)
	}
}

func TestValidateRejectsBadFields(t *testing.T) {
	_, pub, _ := GenerateKey()
	good, _ := Seal(pub, PurposeShipping, "k1", testOrderID, []byte("x"))
	cases := map[string]func(Envelope) Envelope{
		"版が違う":          func(e Envelope) Envelope { e.V = 2; return e },
		"用途が違う":         func(e Envelope) Envelope { e.Purpose = "billing"; return e },
		"注文の番号に区切り文字":   func(e Envelope) Envelope { e.OrderID = "order|0001|x"; return e },
		"注文の番号が短い":      func(e Envelope) Envelope { e.OrderID = "abc"; return e },
		"鍵の名前が空":        func(e Envelope) Envelope { e.KeyID = ""; return e },
		"封が空":           func(e Envelope) Envelope { e.Sealed = ""; return e },
		"封が base64 でない": func(e Envelope) Envelope { e.Sealed = "***"; return e },
		"封が大きすぎる": func(e Envelope) Envelope {
			e.Sealed = base64.StdEncoding.EncodeToString(make([]byte, MaxSealedBytes+1))
			return e
		},
	}
	if err := Validate(good); err != nil {
		t.Fatalf("正しい封がはじかれた: %v", err)
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			if err := Validate(mutate(good)); err == nil {
				t.Fatal("はじかれるべき封が通った")
			}
		})
	}
}

func TestSavedKeyOpensAfterReload(t *testing.T) {
	priv, pub, _ := GenerateKey()
	raw, err := priv.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	env, _ := Seal(pub, PurposeShipping, "k1", testOrderID, []byte("x"))

	reloaded, err := ParsePrivateKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(reloaded, env)

	if err != nil || string(got) != "x" {
		t.Fatalf("保存した鍵を読み直すと開けない: %v", err)
	}
}

func TestParsePrivateKeyRejectsGarbage(t *testing.T) {
	if _, err := ParsePrivateKey([]byte("short")); err == nil {
		t.Fatal("鍵でない値を鍵として読んだ")
	}
}

func TestSealRejectsBadInputs(t *testing.T) {
	_, pub, _ := GenerateKey()
	if _, err := Seal([]byte("not-a-key"), PurposeShipping, "k1", testOrderID, []byte("x")); err == nil {
		t.Fatal("公開鍵でない値で封をした")
	}
	if _, err := Seal(pub, PurposeShipping, "k1", "bad|order", []byte("x")); !errors.Is(err, ErrInvalidField) {
		t.Fatalf("形の正しくない注文の番号で封をした: %v", err)
	}
	if _, err := Seal(pub, PurposeShipping, "k1", testOrderID, make([]byte, MaxSealedBytes)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("大きすぎる中身に封をした: %v", err)
	}
}

func TestOpenRejectsInvalidEnvelopeBeforeDecrypting(t *testing.T) {
	priv, pub, _ := GenerateKey()
	env, _ := Seal(pub, PurposeShipping, "k1", testOrderID, []byte("x"))
	env.V = 99

	if _, err := Open(priv, env); !errors.Is(err, ErrInvalidField) {
		t.Fatalf("版の違う封を開こうとした: %v", err)
	}
}

// Seal が作れる一番大きい封は、Validate も通る。1 バイト大きい中身は、Seal が断る。
func TestSealAndValidateAgreeOnSizeLimit(t *testing.T) {
	_, pub, _ := GenerateKey()
	const overhead = 32 + 16 // HPKE の enc (X25519) と AEAD のタグ
	biggest := make([]byte, MaxSealedBytes-overhead)

	env, err := Seal(pub, PurposeShipping, "k1", testOrderID, biggest)

	if err != nil {
		t.Fatalf("上限ちょうどの封を作れない: %v", err)
	}
	raw, _ := base64.StdEncoding.DecodeString(env.Sealed)
	if len(raw) != MaxSealedBytes {
		t.Fatalf("試験の前提が成り立っていない: 封の大きさ=%d", len(raw))
	}
	if err := Validate(env); err != nil {
		t.Fatalf("Seal が作った封を Validate が断った: %v", err)
	}
	if _, err := Seal(pub, PurposeShipping, "k1", testOrderID, make([]byte, MaxSealedBytes-overhead+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("上限を超える封を作れた: %v", err)
	}
}
