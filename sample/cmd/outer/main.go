// outer は「外向きのサーバー」を動かす。封を開く鍵は持たない。
//
// 検討中の見本であり、専門家の点検を受けていない。
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"kagiyaku.example/sample/internal/clock"
	"kagiyaku.example/sample/internal/outer"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8096", "待ち受ける場所 (この機械の中だけ)")
	data := flag.String("data", "var/outer", "封と注文の置き場")
	web := flag.String("web", "web", "画面のファイルの場所")
	flag.Parse()

	token := os.Getenv("KY_INNER_TOKEN")
	if token == "" {
		log.Fatal("KY_INNER_TOKEN (内側との合言葉) が無い")
	}
	server, err := outer.New(*data, *web, token, clock.Now)
	if err != nil {
		log.Fatal(err)
	}
	httpServer := &http.Server{Addr: *addr, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("外向きのサーバー: http://%s/", *addr)
	log.Fatal(httpServer.ListenAndServe())
}
