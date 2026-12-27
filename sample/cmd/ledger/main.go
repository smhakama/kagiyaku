// ledger は「件数を数えて記録する所」を動かす。開封係とは別のプロセスにする。
//
// 検討中の見本であり、専門家の点検を受けていない。
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"kagiyaku.example/sample/internal/clock"
	"kagiyaku.example/sample/internal/ledger"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8097", "待ち受ける場所 (この機械の中だけ)")
	file := flag.String("file", "var/ledger/ledger.jsonl", "記録のファイル")
	staffCap := flag.Int("staff-cap", 20, "担当者 1 人が 1 日に開ける件数")
	verify := flag.Bool("verify", false, "記録のつながりを確かめて終わる")
	flag.Parse()

	if *verify {
		n, err := ledger.VerifyFile(*file)
		if err != nil {
			log.Fatalf("記録が壊れている: %v", err)
		}
		fmt.Printf("記録は %d 件。つながりは正しい。\n", n)
		return
	}
	token := os.Getenv("KY_LEDGER_TOKEN")
	if token == "" {
		log.Fatal("KY_LEDGER_TOKEN (開封係との合言葉) が無い")
	}
	if err := os.MkdirAll(filepath.Dir(*file), 0o700); err != nil {
		log.Fatal(err)
	}
	l, err := ledger.Open(*file, *staffCap, clock.Now)
	if err != nil {
		log.Fatalf("記録を読み込めないので始めない: %v", err)
	}
	server := &http.Server{Addr: *addr, Handler: ledger.Handler(l, token), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("数えて記録する所: %s", *addr)
	log.Fatal(server.ListenAndServe())
}
