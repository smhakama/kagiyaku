//go:build fakeclock

package clock

import (
	"fmt"
	"log"
	"os"
	"time"
)

// Fake は、確認用のビルドかどうか。
const Fake = true

// Now は、機械の時計に、環境変数の長さを足した時刻を返す。値を読めないときは、その場で終わる。
func Now() time.Time {
	t, err := now()
	if err != nil {
		log.Fatal(err)
	}
	return t
}

func now() (time.Time, error) {
	value := os.Getenv(OffsetEnv)
	if value == "" {
		return time.Now(), nil
	}
	add, err := time.ParseDuration(value)
	if err != nil {
		return time.Time{}, fmt.Errorf("clock: %s を読めない: %q", OffsetEnv, value)
	}
	if add < 0 {
		return time.Time{}, fmt.Errorf("clock: %s は、先へ進める長さだけを受ける: %q", OffsetEnv, value)
	}
	return time.Now().Add(add), nil
}

func init() {
	// 確認用のビルドを、ふつうのビルドと取り違えないようにする。
	fmt.Fprintf(os.Stderr, "注意: 確認用のビルド (fakeclock) である。時計を %s で先へ進められる。確認のほかには使わない。\n", OffsetEnv)
}
