//go:build !fakeclock

package clock

import (
	"testing"
	"time"
)

// ふつうのビルドでは、環境変数で時計をずらせない。
func TestNowIgnoresOffsetInNormalBuild(t *testing.T) {
	t.Setenv(OffsetEnv, "10000h")

	got := Now()

	if diff := time.Since(got); diff < -time.Minute || diff > time.Minute {
		t.Fatalf("ふつうのビルドなのに、時計がずれている: %v", diff)
	}
	if Fake {
		t.Fatal("ふつうのビルドなのに、確認用のビルドだと答えた")
	}
}
