//go:build !fakeclock

package clock

import "time"

// Fake は、確認用のビルドかどうか。
const Fake = false

// Now は、機械の時計を返す。
func Now() time.Time { return time.Now() }
