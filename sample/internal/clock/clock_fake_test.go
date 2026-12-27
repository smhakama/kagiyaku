//go:build fakeclock

package clock

import (
	"testing"
	"time"
)

func TestNowAddsOffsetInFakeBuild(t *testing.T) {
	t.Setenv(OffsetEnv, "840h")

	got, err := now()
	if err != nil {
		t.Fatal(err)
	}

	want := time.Now().Add(840 * time.Hour)
	if diff := want.Sub(got); diff < -time.Minute || diff > time.Minute {
		t.Fatalf("時計が 840 時間進んでいない: %v", diff)
	}
	if !Fake {
		t.Fatal("確認用のビルドなのに、ふつうのビルドだと答えた")
	}
}

func TestNowWithoutOffsetIsRealTime(t *testing.T) {
	t.Setenv(OffsetEnv, "")

	got, err := now()
	if err != nil {
		t.Fatal(err)
	}

	if diff := time.Since(got); diff < -time.Minute || diff > time.Minute {
		t.Fatalf("ずらしていないのに、時計がずれている: %v", diff)
	}
}

// 読めない値や、戻す向きの値は、黙って今の時刻にしない。
func TestNowRefusesBadOffset(t *testing.T) {
	for _, value := range []string{"35d", "abc", "-1h"} {
		t.Setenv(OffsetEnv, value)
		if _, err := now(); err == nil {
			t.Fatalf("%q: 断るはず", value)
		}
	}
}
