// receiver は、見守りの「知らせの受け口」を 1 つ起こす。2 つ以上を、置き場と合言葉を分けて起こす。
//
// 検討中の見本であり、専門家の点検を受けていない。
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"kagiyaku.example/sample/internal/receiver"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8099", "待ち受ける場所 (この機械の中だけ)")
	data := flag.String("data", "var/receiver-a", "知らせの置き場")
	tokenEnv := flag.String("token-env", "KY_RECEIVER_TOKEN", "内側との合言葉を入れた環境変数の名前 (受け口ごとに別にする)")
	flag.Parse()

	token := os.Getenv(*tokenEnv)
	if token == "" {
		log.Fatalf("%s (内側との合言葉) が無い", *tokenEnv)
	}
	server, err := receiver.New(*data, token)
	if err != nil {
		log.Fatal(err)
	}
	httpServer := &http.Server{Addr: *addr, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("知らせの受け口: http://%s/", *addr)
	log.Fatal(httpServer.ListenAndServe())
}
