// inner は、内側の仕事 (鍵を作る・公開鍵を届ける・封を取りに行く・1 件開く・状態を返す) を行う。
//
// 検討中の見本であり、専門家の点検を受けていない。
package main

import (
	"context"
	"crypto/hpke"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"sealedcheckout.example/sample/internal/envelope"
	"sealedcheckout.example/sample/internal/innerstore"
	"sealedcheckout.example/sample/internal/ledger"
	"sealedcheckout.example/sample/internal/opener"
	"sealedcheckout.example/sample/internal/puller"
)

const usage = `使い方: inner <命令>
  init          鍵を作る (すでにあれば何もしない)
  publish-key   公開鍵を外向きのサーバーへ届ける
  pull          外向きのサーバーへ封を取りに行く (封は開かない)
  open          1 件の封を開く  -order ID -actor 名前 -role 係 -reason 理由 -ref 突き合わせる値
  status        注文の状態を外向きのサーバーへ返す  -order ID -status shipped

環境変数: SC_OUTER_URL SC_INNER_TOKEN SC_LEDGER_URL SC_LEDGER_TOKEN SC_INNER_DATA (既定 var/inner)`

type storedKey struct {
	KeyID      string `json:"key_id"`
	PrivateKey string `json:"private_key"`
}

func dataDir() string {
	if dir := os.Getenv("SC_INNER_DATA"); dir != "" {
		return dir
	}
	return "var/inner"
}

func keyPath() string { return filepath.Join(dataDir(), "keys", "current.json") }

func requireEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s が無い", name)
	}
	return value
}

func loadKey() (string, hpke.PrivateKey, error) {
	raw, err := os.ReadFile(keyPath())
	if err != nil {
		return "", nil, fmt.Errorf("鍵を読めない (先に init を行う): %w", err)
	}
	var stored storedKey
	if err := json.Unmarshal(raw, &stored); err != nil {
		return "", nil, err
	}
	rawKey, err := base64.StdEncoding.DecodeString(stored.PrivateKey)
	if err != nil {
		return "", nil, err
	}
	priv, err := envelope.ParsePrivateKey(rawKey)
	return stored.KeyID, priv, err
}

// initKey は鍵を作る。鍵のファイルは、持ち主だけが読める権限にする。画面には公開鍵も出さない。
func initKey() error {
	// 前に途中で止まったときの書きかけ (秘密鍵の写し) が残っていれば、消す。
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(keyPath()), ".key-*"))
	if err != nil {
		return err
	}
	for _, path := range leftovers {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if _, err := os.Stat(keyPath()); err == nil {
		fmt.Println("鍵はすでにある。")
		return nil
	}
	priv, _, err := envelope.GenerateKey()
	if err != nil {
		return err
	}
	rawKey, err := priv.Bytes()
	if err != nil {
		return err
	}
	stored := storedKey{KeyID: "k-" + time.Now().Format("200601"), PrivateKey: base64.StdEncoding.EncodeToString(rawKey)}
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath()), 0o700); err != nil {
		return err
	}
	// 別の名前で書き終えてから、鍵の名前を付ける。書きかけのファイルが「鍵」として残らないようにする。
	tmp, err := os.CreateTemp(filepath.Dir(keyPath()), ".key-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Link は、鍵がすでにあれば失敗する。前の鍵を書き換えない。
	if err := os.Link(tmpName, keyPath()); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(keyPath()))
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return err
	}
	fmt.Printf("鍵を作った: %s\n", stored.KeyID)
	return nil
}

func outerClient() *puller.OuterClient {
	return puller.NewOuterClient(requireEnv("SC_OUTER_URL"), requireEnv("SC_INNER_TOKEN"))
}

func openStore() (*innerstore.Store, error) {
	return innerstore.New(filepath.Join(dataDir(), "envelopes"))
}

func publishKey(ctx context.Context) error {
	keyID, priv, err := loadKey()
	if err != nil {
		return err
	}
	if err := outerClient().PublishKey(ctx, keyID, priv.PublicKey().Bytes()); err != nil {
		return err
	}
	fmt.Printf("公開鍵を届けた: %s\n", keyID)
	return nil
}

func pull(ctx context.Context) error {
	store, err := openStore()
	if err != nil {
		return err
	}
	result, err := puller.Pull(ctx, outerClient(), store)
	fmt.Printf("保管した: %d 件 / 保管済みだった: %d 件 / 同じ番号の別の封なので受けなかった: %d 件 / 形が正しくないので受けなかった: %d 件 / 外向きに残した: %d 件 / 保管したが知らせられなかった: %d 件\n",
		len(result.Taken), len(result.AlreadyStored), len(result.Duplicates), len(result.Invalid), len(result.Failed), len(result.AckFailed))
	// 受けなかった注文と残した注文は、人が確かめられるように番号を出す (番号は秘密ではない)。
	for label, ids := range map[string][]string{"同じ番号の別の封": result.Duplicates, "形が正しくない": result.Invalid, "外向きに残した": result.Failed, "保管したが知らせられなかった": result.AckFailed} {
		for _, id := range ids {
			fmt.Printf("  %s: %q\n", label, id)
		}
	}
	return err
}

func openOne(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("open", flag.ExitOnError)
	order := fs.String("order", "", "注文の番号")
	actor := fs.String("actor", "", "開く人の名前")
	role := fs.String("role", "", "係")
	reason := fs.String("reason", "", "何のために開くか")
	ref := fs.String("ref", "", "ほかの記録と突き合わせられる値")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_, priv, err := loadKey()
	if err != nil {
		return err
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	permitter := ledger.NewClient(requireEnv("SC_LEDGER_URL"), requireEnv("SC_LEDGER_TOKEN"))
	addr, err := opener.New(priv, store, permitter).Open(ctx, opener.Request{
		OrderID: *order, Actor: *actor, Role: *role, Reason: *reason, Ref: *ref,
	})
	if err != nil {
		return err
	}
	// 開いた中身は、頼んだ人の画面にだけ出す。ファイルには書かない。
	return json.NewEncoder(os.Stdout).Encode(addr)
}

func setStatus(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	order := fs.String("order", "", "注文の番号")
	status := fs.String("status", "", "shipped")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return outerClient().SetStatus(ctx, *order, *status)
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch args[0] {
	case "init":
		return initKey()
	case "publish-key":
		return publishKey(ctx)
	case "pull":
		return pull(ctx)
	case "open":
		return openOne(ctx, args[1:])
	case "status":
		return setStatus(ctx, args[1:])
	default:
		return errors.New(usage)
	}
}

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
