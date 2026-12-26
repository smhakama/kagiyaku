//go:build interop

// JavaScript の部品との互換を確かめる試験。Node.js と `npm install` 済みの web/ が要る。
// 実行: go test -tags interop ./internal/envelope/
package envelope

import (
	"encoding/base64"
	"encoding/json"
	"os/exec"
	"testing"
)

const webDir = "../../web"

func runNode(t *testing.T, script string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("node", append([]string{script}, args...)...)
	cmd.Dir = webDir
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("node %s が失敗: %v\n%s", script, err, ee.Stderr)
		}
		t.Fatalf("node %s を実行できない: %v", script, err)
	}
	return out
}

func TestJavaScriptSealsAndGoOpens(t *testing.T) {
	priv, pub, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"order_id":"order-0001-abcd","name":"試験 太郎","address":"東京都千代田区 1-2-3"}`

	out := runNode(t, "interop/seal.mjs", base64.StdEncoding.EncodeToString(pub), "k1", testOrderID, want)
	var env Envelope
	if err := json.Unmarshal(out, &env); err != nil {
		t.Fatalf("封を読めない: %v", err)
	}
	got, err := Open(priv, env)

	if err != nil {
		t.Fatalf("JavaScript の封を Go で開けない: %v", err)
	}
	if string(got) != want {
		t.Fatalf("中身が違う: %s", got)
	}
}

func TestJavaScriptSealBoundToOrderID(t *testing.T) {
	priv, pub, _ := GenerateKey()
	out := runNode(t, "interop/seal.mjs", base64.StdEncoding.EncodeToString(pub), "k1", testOrderID, "x")
	var env Envelope
	if err := json.Unmarshal(out, &env); err != nil {
		t.Fatal(err)
	}
	env.OrderID = "order-9999-zzzz"

	if _, err := Open(priv, env); err == nil {
		t.Fatal("別の注文へ付け替えた JavaScript の封が開いた")
	}
}

func TestGoSealsAndJavaScriptOpens(t *testing.T) {
	var keys struct {
		PublicKey  string `json:"public_key"`
		PrivateKey string `json:"private_key"`
	}
	if err := json.Unmarshal(runNode(t, "interop/keygen.mjs"), &keys); err != nil {
		t.Fatal(err)
	}
	pub, err := base64.StdEncoding.DecodeString(keys.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	want := "Go で封をした中身 123"

	env, err := Seal(pub, PurposeShipping, "k1", testOrderID, []byte(want))
	if err != nil {
		t.Fatal(err)
	}
	envJSON, _ := json.Marshal(env)
	got := runNode(t, "interop/open.mjs", keys.PrivateKey, string(envJSON))

	if string(got) != want {
		t.Fatalf("Go の封を JavaScript で開いた中身が違う: %s", got)
	}
}
