// watchdesk は、店の内側で、知らせから対応までを進める。
//
//	watchdesk run     受け口へ知らせを取りに行き、店の端末の見回りの結果を受け、受付を止めるかを決める
//	watchdesk state   動いている机の状態を表示する
//	watchdesk resume  受付を再開する (-yes が要る。人の操作でだけ行う)
//
// 検討中の見本であり、専門家の点検を受けていない。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kagiyaku.example/sample/internal/clock"
	"kagiyaku.example/sample/internal/watchdesk"
)

const usage = `使い方: watchdesk <run|state|resume> [引数]
環境変数: KY_WATCH_SHOP KY_RECEIVER_TOKENS (受け口の順に、カンマ区切り) KY_HALT_TOKEN KY_PATROL_TOKEN KY_DESK_TOKEN KY_INNER_DATA (既定 var/inner)`

func requireEnv(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s が無い", name)
	}
	return value, nil
}

func innerData() string {
	if dir := os.Getenv("KY_INNER_DATA"); dir != "" {
		return dir
	}
	return "var/inner"
}

// receivers は、宛先と合言葉を、順に組にする。数が合わなければ断る。受け口は 2 つ以上にする。
func receivers(urls, tokens string) ([]watchdesk.Receiver, error) {
	u, t := strings.Split(urls, ","), strings.Split(tokens, ",")
	if len(u) < 2 || len(u) != len(t) { // 守り:受け口は 2 つ以上
		return nil, errors.New("知らせの受け口は 2 つ以上にし、合言葉を同じ数だけ渡す")
	}
	var out []watchdesk.Receiver
	seen := map[string]bool{}
	for i := range u {
		if u[i] == "" || t[i] == "" {
			return nil, errors.New("受け口の宛先か合言葉が空")
		}
		if seen[u[i]] { // 守り:机の受け口は別々のもの
			return nil, errors.New("知らせの受け口は、別々のものを 2 つ以上にする")
		}
		seen[u[i]] = true
		out = append(out, watchdesk.Receiver{URL: u[i], Token: t[i]})
	}
	return out, nil
}

func runDesk(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8101", "待ち受ける場所 (この機械の中だけ)")
	data := fs.String("data", "var/watchdesk", "机の置き場")
	frontURL := fs.String("front", "http://127.0.0.1:8098", "手前の入口")
	receiverURLs := fs.String("receivers", "http://127.0.0.1:8099,http://127.0.0.1:8100", "知らせの受け口 (カンマ区切り)")
	interval := fs.Duration("interval", 2*time.Second, "受け口へ取りに行く間隔")
	clean := fs.Int("clean", watchdesk.DefaultCleanNeeded, "知らせの後に、正しい見回りが何回つづけば「再現しない」とするか")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := watchdesk.Config{FrontURL: *frontURL, DataDir: *data, HaltMark: filepath.Join(innerData(), "watch", "halted"), CleanNeeded: *clean, Now: clock.Now}
	var err error
	var tokens string
	for name, target := range map[string]*string{"KY_WATCH_SHOP": &cfg.Shop, "KY_HALT_TOKEN": &cfg.HaltToken, "KY_PATROL_TOKEN": &cfg.PatrolToken, "KY_DESK_TOKEN": &cfg.AdminToken, "KY_RECEIVER_TOKENS": &tokens} {
		if *target, err = requireEnv(name); err != nil {
			return err
		}
	}
	if cfg.Receivers, err = receivers(*receiverURLs, tokens); err != nil {
		return err
	}
	desk, err := watchdesk.New(cfg)
	if err != nil {
		return err
	}
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if err := desk.Poll(ctx); err != nil {
				log.Printf("知らせを取りに行けなかった所がある: %v", err)
			}
			cancel()
			time.Sleep(*interval)
		}
	}()
	httpServer := &http.Server{Addr: *addr, Handler: desk.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("見守りの机: http://%s/", *addr)
	return httpServer.ListenAndServe()
}

func callDesk(args []string, method, path string, needYes bool) error {
	fs := flag.NewFlagSet(path, flag.ContinueOnError)
	deskURL := fs.String("url", "http://127.0.0.1:8101", "動いている机")
	yes := fs.Bool("yes", false, "本当に行う")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return errors.New(usage)
	}
	if needYes && !*yes {
		return errors.New("再開は、-yes を付けて行う。実際の店では、この前に、外向きのサーバーを信頼できる元から作り直し、配送の公開鍵を替え、一覧と合うことを確かめる (見本は、その手順を示さない)")
	}
	token, err := requireEnv("KY_DESK_TOKEN")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	raw, err := watchdesk.Call(ctx, method, *deskURL+path, token)
	if err != nil {
		return err
	}
	if len(raw) > 0 {
		fmt.Print(string(raw))
	} else {
		fmt.Println("再開した")
	}
	return nil
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "run":
		return runDesk(args[1:])
	case "state":
		return callDesk(args[1:], http.MethodGet, "/state", false)
	case "resume":
		return callDesk(args[1:], http.MethodPost, "/resume", true)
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
