// watchsign は、見守りの「人の鍵」の仕事を行う。鍵を作る・プログラムの一覧に署名する・内側の署名の鍵を期限つきで認める。
// 設計では、この鍵を、ふだんつながっていない所に置き、人が更新を確かめてから署名する。
// 見本では、同じ機械のファイルに置く (取り出せない置き場は示さない)。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §10.2
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kagiyaku.example/sample/internal/clock"
	"kagiyaku.example/sample/internal/watchlist"
)

const usage = `使い方: watchsign <命令>
  keygen    人の鍵を作り、公開鍵を表示する          -key ファイル
  pubkey    人の鍵の公開鍵を表示する                -key ファイル
  programs  画面のファイルの一覧に署名する          -key ファイル -web 画面の場所 -shop 店 -version 版 -days 期限の日数 -out 出す先 [-page-config 画面の検査の設定]
  page-config 画面に入れる検査の設定を作る          -key ファイル -receivers 受け口,受け口 -out 出す先
  endorse   内側の署名の鍵を、期限つきで認める      -key ファイル -shop 店 -inner-pub 内側の公開鍵 -days 期限の日数 -out 出す先
  registry  見本の拡張が読む、手元の登録簿を作る    -key ファイル -shop 店 -receivers 受け口,受け口 -out 出す先`

// Registry は、見本の拡張が読む、手元の登録簿。設計の「店の登録簿」を、手元のファイルで代えたもの。
// 管理者の署名・待ち時間・履歴は、入れていない。
type Registry struct {
	Shops map[string]RegistryShop `json:"shops"`
}

// RegistryShop は、店 1 つ。元になる公開鍵 (人の鍵の公開鍵) と、知らせの受け口の宛先。
type RegistryShop struct {
	RootPublicKey string   `json:"root_public_key"`
	Receivers     []string `json:"receivers"`
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func validDays(days int) error {
	if days < 1 || days > 400 {
		return errors.New("期限の日数は 1〜400 で指定する")
	}
	return nil
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	keyPath := fs.String("key", "", "人の鍵のファイル")
	web := fs.String("web", "web", "画面のファイルの場所")
	shop := fs.String("shop", "", "店 (顧客が開く宛先。例 http://127.0.0.1:8098)")
	version := fs.Int("version", 1, "一覧の版")
	days := fs.Int("days", 0, "期限の日数")
	innerPub := fs.String("inner-pub", "", "内側の署名の鍵の公開鍵 (base64)")
	receivers := fs.String("receivers", "", "知らせの受け口の宛先 (カンマ区切り)")
	pageConfig := fs.String("page-config", "", "画面に入れる検査の設定のファイル (一覧に載せる)")
	out := fs.String("out", "", "出す先のファイル")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 || *keyPath == "" {
		return errors.New(usage)
	}
	if args[0] == "keygen" {
		pub, err := watchlist.GenerateKeyFile(*keyPath)
		if err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return nil
	}
	key, err := watchlist.LoadKeyFile(*keyPath)
	if err != nil {
		return err
	}
	rootPub := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	now := clock.Now().UTC().Truncate(time.Second) // 秒より細かい時刻は、JavaScript の側で読み方が分かれるので、落とす
	switch args[0] {
	case "pubkey":
		fmt.Println(rootPub)
		return nil
	case "programs":
		if *shop == "" || *out == "" || *version < 1 {
			return errors.New(usage)
		}
		if err := validDays(*days); err != nil {
			return err
		}
		files, err := watchlist.CollectFiles(*web)
		if err != nil {
			return err
		}
		if *pageConfig != "" {
			// 設定も、プログラムの 1 つとして一覧に載せる (配るときの形のハッシュ)。
			raw, err := os.ReadFile(*pageConfig)
			if err != nil {
				return err
			}
			var config watchlist.PageConfig
			if err := json.Unmarshal(raw, &config); err != nil {
				return err
			}
			module, err := watchlist.PageConfigModule(config)
			if err != nil {
				return err
			}
			files[watchlist.PageConfigPath] = watchlist.HashHex(module)
		}
		signed, err := watchlist.Sign(watchlist.KindPrograms, watchlist.Programs{
			Kind: watchlist.KindPrograms, Shop: *shop, Version: *version, IssuedAt: now, ExpiresAt: now.AddDate(0, 0, *days), Files: files,
		}, key)
		if err != nil {
			return err
		}
		fmt.Printf("プログラムの一覧に署名した: %d 個のファイル・版 %d\n", len(files), *version)
		return writeJSON(*out, signed)
	case "endorse":
		raw, err := base64.StdEncoding.DecodeString(*innerPub)
		if err != nil || len(raw) != ed25519.PublicKeySize || *shop == "" || *out == "" {
			return errors.New(usage)
		}
		if err := validDays(*days); err != nil {
			return err
		}
		signed, err := watchlist.Sign(watchlist.KindEndorsement, watchlist.Endorsement{
			Kind: watchlist.KindEndorsement, Shop: *shop, InnerPublicKey: *innerPub, ExpiresAt: now.AddDate(0, 0, *days),
		}, key)
		if err != nil {
			return err
		}
		return writeJSON(*out, signed)
	case "page-config":
		if *out == "" || *receivers == "" {
			return errors.New(usage)
		}
		config := watchlist.PageConfig{RootPublicKey: rootPub, Receivers: strings.Split(*receivers, ",")}
		if err := config.Validate(); err != nil {
			return err
		}
		return writeJSON(*out, config)
	case "registry":
		if *shop == "" || *out == "" || *receivers == "" {
			return errors.New(usage)
		}
		list := strings.Split(*receivers, ",")
		distinct := map[string]bool{}
		for _, receiver := range list {
			if receiver == "" {
				return errors.New("知らせの受け口の宛先が空")
			}
			distinct[receiver] = true
		}
		if len(distinct) < 2 || len(distinct) != len(list) { // 守り:受け口は別々のものを 2 つ以上
			return errors.New("知らせの受け口は、別々のものを 2 つ以上にする")
		}
		return writeJSON(*out, Registry{Shops: map[string]RegistryShop{*shop: {RootPublicKey: rootPub, Receivers: list}}})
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
