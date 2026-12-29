// front は、見守りの「手前の入口」を起こす。顧客は、ここを通って外向きのサーバーに届く。
// 受付を止める札が立つと、外向きのサーバーへ通さない。
//
// 検討中の見本であり、専門家の点検を受けていない。
package main

import (
	"flag"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"kagiyaku.example/sample/internal/front"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8098", "待ち受ける場所 (この機械の中だけ)")
	outer := flag.String("outer", "http://127.0.0.1:8096", "外向きのサーバー")
	data := flag.String("data", "var/front", "止める札の置き場")
	flag.Parse()

	token := os.Getenv("KY_HALT_TOKEN")
	if token == "" {
		log.Fatal("KY_HALT_TOKEN (受付を止める合言葉) が無い")
	}
	target, err := url.Parse(*outer)
	if err != nil || target.Host == "" {
		log.Fatalf("外向きのサーバーの宛先が正しくない: %q", *outer)
	}
	server, err := front.New(target, *data, token)
	if err != nil {
		log.Fatal(err)
	}
	httpServer := &http.Server{Addr: *addr, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("手前の入口: http://%s/ → %s", *addr, *outer)
	log.Fatal(httpServer.ListenAndServe())
}
