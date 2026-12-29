package watchlist

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 拡張 (JavaScript) と Go が、同じ一覧に同じ答えを出すことを見るための、固定の材料。
// 材料のファイルは extension/test/vectors.json。拡張の試験 (extension/test/verify.test.mjs) が同じファイルを読む。
// 作り直すとき: UPDATE_VECTORS=1 go test ./internal/watchlist -run TestVectors

const vectorsPath = "../../extension/test/vectors.json"

type vector struct {
	Name          string        `json:"name"`
	Type          string        `json:"type"` // programs か pubkeys
	Signed        *Signed       `json:"signed,omitempty"`
	Bundle        *PubKeyBundle `json:"bundle,omitempty"`
	RootPublicKey string        `json:"root_public_key"`
	Shop          string        `json:"shop"`
	Now           time.Time     `json:"now"`
	Want          string        `json:"want"` // ok・signature・expired・shop・format
}

func seedKey(b byte) (ed25519.PublicKey, ed25519.PrivateKey) {
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{b}, ed25519.SeedSize))
	return priv.Public().(ed25519.PublicKey), priv
}

func mustSign(t *testing.T, kind string, payload any, key ed25519.PrivateKey) Signed {
	t.Helper()
	s, err := Sign(kind, payload, key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func buildVectors(t *testing.T) []vector {
	t.Helper()
	rootPub, rootPriv := seedKey(1)
	innerPub, innerPriv := seedKey(2)
	_, otherPriv := seedKey(3)
	root := base64.StdEncoding.EncodeToString(rootPub)
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	const shop = "http://127.0.0.1:8098"

	programs := Programs{Kind: KindPrograms, Shop: shop, Version: 3, IssuedAt: now.Add(-time.Hour), ExpiresAt: now.Add(24 * time.Hour),
		Files: map[string]string{"/": HashHex([]byte("<html>")), "/app.js": HashHex([]byte("app"))}}
	good := mustSign(t, KindPrograms, programs, rootPriv)
	tampered := good
	raw, _ := base64.StdEncoding.DecodeString(good.Payload)
	tampered.Payload = base64.StdEncoding.EncodeToString([]byte(strings.Replace(string(raw), `"version":3`, `"version":4`, 1)))
	noFiles := programs
	noFiles.Files = nil

	list := PubKeys{Kind: KindPubKeys, Shop: shop, IssuedAt: now.Add(-time.Hour), ExpiresAt: now.Add(24 * time.Hour),
		Keys: []Key{{KeyID: "order-2026-12", Purpose: "shipping", PublicKey: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))}}}
	endorse := Endorsement{Kind: KindEndorsement, Shop: shop, InnerPublicKey: base64.StdEncoding.EncodeToString(innerPub), ExpiresAt: now.Add(48 * time.Hour)}
	bundle := func(l PubKeys, lk ed25519.PrivateKey, e Endorsement, ek ed25519.PrivateKey) *PubKeyBundle {
		return &PubKeyBundle{List: mustSign(t, KindPubKeys, l, lk), Endorsement: mustSign(t, KindEndorsement, e, ek)}
	}
	shortEndorse := endorse
	shortEndorse.ExpiresAt = now.Add(time.Minute)
	otherShopList := list
	otherShopList.Shop = "http://other.example"
	asPubkeys := mustSign(t, KindPubKeys, programs, rootPriv)

	p := func(name string, s Signed, shop string, at time.Time, want string) vector {
		return vector{Name: name, Type: "programs", Signed: &s, RootPublicKey: root, Shop: shop, Now: at, Want: want}
	}
	k := func(name string, b *PubKeyBundle, at time.Time, want string) vector {
		return vector{Name: name, Type: "pubkeys", Bundle: b, RootPublicKey: root, Shop: shop, Now: at, Want: want}
	}
	return []vector{
		p("プログラムの一覧: 正しい", good, shop, now, "ok"),
		p("プログラムの一覧: 中身を書き換えた", tampered, shop, now, "signature"),
		p("プログラムの一覧: 別の鍵で署名した", mustSign(t, KindPrograms, programs, otherPriv), shop, now, "signature"),
		p("プログラムの一覧: 別の種類として署名した", asPubkeys, shop, now, "signature"),
		p("プログラムの一覧: 別の店", good, "http://127.0.0.1:9999", now, "shop"),
		p("プログラムの一覧: 期限のちょうどの時刻", good, shop, now.Add(24*time.Hour), "expired"),
		p("プログラムの一覧: 期限の 1 秒前", good, shop, now.Add(24*time.Hour-time.Second), "ok"),
		p("プログラムの一覧: ファイルが無い", mustSign(t, KindPrograms, noFiles, rootPriv), shop, now, "format"),
		p("プログラムの一覧: payload が base64 でない", Signed{Payload: "***", Signature: good.Signature}, shop, now, "format"),
		k("公開鍵の一覧: 正しい", bundle(list, innerPriv, endorse, rootPriv), now, "ok"),
		k("公開鍵の一覧: 認めていない鍵で署名した", bundle(list, otherPriv, endorse, rootPriv), now, "signature"),
		k("公開鍵の一覧: 人の鍵で署名した", bundle(list, rootPriv, endorse, rootPriv), now, "signature"),
		k("公開鍵の一覧: 認めた者が人の鍵でない", bundle(list, innerPriv, endorse, otherPriv), now, "signature"),
		k("公開鍵の一覧: 認めた期限が切れた", bundle(list, innerPriv, shortEndorse, rootPriv), now.Add(time.Hour), "expired"),
		k("公開鍵の一覧: 一覧の期限が切れた", bundle(list, innerPriv, endorse, rootPriv), now.Add(25*time.Hour), "expired"),
		k("公開鍵の一覧: 別の店の一覧", bundle(otherShopList, innerPriv, endorse, rootPriv), now, "shop"),
	}
}

func verdict(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrSignature):
		return "signature"
	case errors.Is(err, ErrExpired):
		return "expired"
	case errors.Is(err, ErrShop):
		return "shop"
	case errors.Is(err, ErrFormat):
		return "format"
	}
	return "other: " + err.Error()
}

func TestVectors(t *testing.T) {
	vectors := buildVectors(t)
	want, err := json.MarshalIndent(vectors, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("UPDATE_VECTORS") == "1" {
		if err := os.MkdirAll(filepath.Dir(vectorsPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(vectorsPath, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatalf("材料のファイルが無い (UPDATE_VECTORS=1 で作る): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("材料のファイルが、今のコードが作るものと違う。拡張の試験が、古い材料を見ている (UPDATE_VECTORS=1 で作り直す)")
	}
	// ファイルから読み直したものを、Go で確かめる (拡張の試験と同じ入口)。
	var loaded []vector
	if err := json.Unmarshal(got, &loaded); err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 16 {
		t.Fatalf("材料の件数が変わった: %d", len(loaded))
	}
	for _, v := range loaded {
		root, _ := base64.StdEncoding.DecodeString(v.RootPublicKey)
		var err error
		if v.Type == "programs" {
			_, err = VerifyPrograms(*v.Signed, root, v.Shop, v.Now)
		} else {
			_, err = VerifyPubKeys(*v.Bundle, root, v.Shop, v.Now)
		}
		if got := verdict(err); got != v.Want {
			t.Errorf("%s: got %s, want %s", v.Name, got, v.Want)
		}
	}
}
