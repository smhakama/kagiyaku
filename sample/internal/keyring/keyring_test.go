package keyring

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sealedcheckout.example/sample/internal/envelope"
)

// testClock は、試験の中で月を進めるための時計。
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time { return c.t }

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 0, 0, 0, time.UTC) }

func newRing(t *testing.T, at time.Time) (*Ring, *testClock, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "keys")
	clock := &testClock{at}
	ring, err := New(dir, clock.now)
	if err != nil {
		t.Fatal(err)
	}
	return ring, clock, dir
}

func TestCurrentMakesSeparateKeysForOrderAndShipInSameMonth(t *testing.T) {
	ring, _, dir := newRing(t, day(2026, 12, 26))

	orderName, orderPub, err := ring.Current(KindOrder)
	if err != nil {
		t.Fatal(err)
	}
	shipName, shipPub, err := ring.Current(KindShip)
	if err != nil {
		t.Fatal(err)
	}

	if orderName != "order-202612" || shipName != "ship-202612" || bytes.Equal(orderPub, shipPub) {
		t.Fatalf("注文用と発送用の鍵が分かれていない: %s %s", orderName, shipName)
	}
	info, err := os.Stat(filepath.Join(dir, "order-202612.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("鍵のファイルの権限が 600 でない: %v %v", info, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("鍵のほかのファイルが残っている: %v", entries)
	}
}

func TestCurrentKeepsKeyWithinMonthAndMakesNewOneNextMonth(t *testing.T) {
	ring, clock, _ := newRing(t, day(2026, 12, 1))
	_, first, err := ring.Current(KindOrder)
	if err != nil {
		t.Fatal(err)
	}
	clock.t = day(2026, 12, 31)
	_, same, err := ring.Current(KindOrder)
	if err != nil || !bytes.Equal(first, same) {
		t.Fatalf("同じ月の中で鍵が変わった: %v", err)
	}
	clock.t = day(2027, 1, 1)

	name, next, err := ring.Current(KindOrder)

	if err != nil || name != "order-202701" || bytes.Equal(first, next) {
		t.Fatalf("月が変わったのに新しい鍵にならない: %s %v", name, err)
	}
	if _, err := ring.PrivateKey("order-202612"); err != nil {
		t.Fatalf("前の月の鍵が使えなくなった: %v", err)
	}
}

func TestPrivateKeyOpensWhatPublicKeySealed(t *testing.T) {
	ring, _, _ := newRing(t, day(2026, 12, 26))
	name, pub, err := ring.Current(KindShip)
	if err != nil {
		t.Fatal(err)
	}
	env, err := envelope.Seal(pub, envelope.PurposeShipping, name, "order-0001-abcd", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	priv, err := ring.PrivateKey(name)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := envelope.Open(priv, env); err != nil || string(got) != "x" {
		t.Fatalf("保存した鍵で開けない: %v", err)
	}
}

// 鍵の名前は封に書かれて外から来る。鍵の置き場の外を指す名前を受け付けない。
func TestPrivateKeyRejectsBadAndUnknownNames(t *testing.T) {
	ring, _, dir := newRing(t, day(2026, 12, 26))
	name, _, err := ring.Current(KindOrder)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), name+".json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "../order-202612", "k-202612", "order-202613", "order-2026", "order-202611"} {
		if _, err := ring.PrivateKey(bad); !errors.Is(err, ErrNoKey) {
			t.Fatalf("%q: 鍵が無いと言うはず: %v", bad, err)
		}
	}
}

// 中身が別の名前の鍵 (ファイルの付け替え) は使わない。
func TestPrivateKeyRejectsRenamedFile(t *testing.T) {
	ring, _, dir := newRing(t, day(2026, 12, 26))
	name, _, _ := ring.Current(KindOrder)
	if err := os.Rename(filepath.Join(dir, name+".json"), filepath.Join(dir, "order-202611.json")); err != nil {
		t.Fatal(err)
	}

	if _, err := ring.PrivateKey("order-202611"); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("名前の合わない鍵を使った: %v", err)
	}
}

func TestDestroyRemovesFileLeavesRecordAndNeverRemakes(t *testing.T) {
	ring, clock, dir := newRing(t, day(2026, 11, 10))
	name, _, err := ring.Current(KindShip)
	if err != nil {
		t.Fatal(err)
	}
	clock.t = day(2027, 3, 1)

	if err := ring.Destroy(name); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, name+".json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("捨てた鍵のファイルが残っている: %v", err)
	}
	if _, err := ring.PrivateKey(name); !errors.Is(err, ErrDestroyed) {
		t.Fatalf("捨てた鍵だと分からない: %v", err)
	}
	record, _ := os.ReadFile(filepath.Join(dir, destroyedFile))
	if !strings.Contains(string(record), name) || !strings.Contains(string(record), "2027-03-01") {
		t.Fatalf("捨てた記録に名前と日時が無い: %s", record)
	}
	// 時計が戻っても、捨てた鍵と同じ名前の鍵を作り直さない。
	clock.t = day(2026, 11, 20)
	if _, _, err := ring.Current(KindShip); !errors.Is(err, ErrDestroyed) {
		t.Fatalf("捨てた鍵と同じ名前の鍵を作った: %v", err)
	}
}

// 記録を書いた後、ファイルを消す前に止まった場合。もう一度行えば消える。その間も鍵は使えない。
func TestDestroyCanBeRetriedAfterStoppingHalfway(t *testing.T) {
	ring, clock, dir := newRing(t, day(2026, 11, 10))
	name, _, _ := ring.Current(KindShip)
	clock.t = day(2027, 3, 1)
	if err := ring.recordDestroyed(name); err != nil {
		t.Fatal(err)
	}
	if _, err := ring.PrivateKey(name); !errors.Is(err, ErrDestroyed) {
		t.Fatalf("捨てたと記録した鍵が使えた: %v", err)
	}
	if names, _ := ring.Names(); len(names) != 1 {
		t.Fatalf("消し残した鍵が一覧に出ない: %v", names)
	}

	if err := ring.Destroy(name); err != nil {
		t.Fatal(err)
	}

	if names, _ := ring.Names(); len(names) != 0 {
		t.Fatalf("消し残した鍵が残っている: %v", names)
	}
	record, _ := os.ReadFile(filepath.Join(dir, destroyedFile))
	if strings.Count(string(record), name) != 1 {
		t.Fatalf("同じ鍵を 2 度記録した: %s", record)
	}
}

// 記録を書けなければ、鍵を消さない (消した後で、捨てたことが分からなくなるのを避ける)。
func TestDestroyKeepsKeyWhenRecordCannotBeWritten(t *testing.T) {
	ring, clock, _ := newRing(t, day(2026, 11, 10))
	name, _, _ := ring.Current(KindShip)
	clock.t = day(2027, 3, 1)
	calls := 0
	ring.record = func(string) error { calls++; return errors.New("書けない") }

	if err := ring.Destroy(name); err == nil || calls != 1 {
		t.Fatalf("記録を書けないのに、捨てたことにした: %v calls=%d", err, calls)
	}

	if _, err := ring.PrivateKey(name); err != nil {
		t.Fatalf("記録を書けなかったのに、鍵が消えた: %v", err)
	}
}

// 途中で止まったときに残った書きかけの写しも、鍵と一緒に消す。ほかの鍵の写しは消さない。
func TestDestroyRemovesLeftoverCopiesOfThatKeyOnly(t *testing.T) {
	ring, clock, dir := newRing(t, day(2026, 11, 10))
	name, _, _ := ring.Current(KindShip)
	other, _, _ := ring.Current(KindOrder)
	for file, key := range map[string]string{".key-left-1": name, ".key-left-2": other} {
		raw, err := os.ReadFile(filepath.Join(dir, key+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	clock.t = day(2027, 3, 1)

	if err := ring.Destroy(name); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".key-left-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("捨てた鍵の書きかけの写しが残っている: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".key-left-2")); err != nil {
		t.Fatalf("ほかの鍵の書きかけまで消した: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".destroyed-") {
			t.Fatalf("捨てた記録の書きかけが残っている: %s", entry.Name())
		}
	}
}

func TestDestroyRefusesCurrentFutureAndUnknownKeys(t *testing.T) {
	ring, clock, _ := newRing(t, day(2027, 1, 10))
	future, _, _ := ring.Current(KindOrder)
	clock.t = day(2026, 12, 26)
	current, _, _ := ring.Current(KindOrder)

	for _, name := range []string{current, future} {
		if err := ring.Destroy(name); !errors.Is(err, ErrInUse) {
			t.Fatalf("%s: 今月か先の月の鍵を捨てた: %v", name, err)
		}
		if _, err := ring.PrivateKey(name); err != nil {
			t.Fatalf("%s: 断ったのに鍵が使えない: %v", name, err)
		}
	}
	if err := ring.Destroy("ship-202601"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("無い鍵を捨てたことにした: %v", err)
	}
}

func TestBrokenDestroyedRecordStopsUse(t *testing.T) {
	ring, _, dir := newRing(t, day(2026, 12, 26))
	name, _, _ := ring.Current(KindOrder)
	if err := os.WriteFile(filepath.Join(dir, destroyedFile), []byte("{broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ring.PrivateKey(name); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("捨てた記録を読めないのに鍵を使った: %v", err)
	}
}

func TestNewRefusesFirstStageLayoutAndRemovesHalfWrittenKeys(t *testing.T) {
	dir := t.TempDir()
	half := filepath.Join(dir, ".key-123")
	if err := os.WriteFile(half, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(half, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir, time.Now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(half); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("書きかけの鍵が残っている: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "current.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := New(dir, time.Now); !errors.Is(err, ErrOldLayout) {
		t.Fatalf("第 1 段の鍵が残っているのに始めた: %v", err)
	}
}

func TestNewAndCurrentFailWhenDirIsUnusable(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(filepath.Join(blocker, "keys"), time.Now); err == nil {
		t.Fatal("作れない場所なのに、エラーにならない")
	}
	ring, _, dir := newRing(t, day(2026, 12, 26))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ring.Current(KindOrder); err == nil {
		t.Fatal("置き場が無いのに、鍵を作れたことにした")
	}
	if _, err := ring.Names(); err == nil {
		t.Fatal("置き場が無いのに、鍵が 0 個だと答えた")
	}
}

func TestShipKeyDue(t *testing.T) {
	tokyo := time.FixedZone("JST", 9*60*60)
	cases := []struct {
		name string
		key  string
		days int
		now  time.Time
		want bool
	}{
		{"期限の前日", "ship-202612", 90, time.Date(2027, 3, 31, 23, 59, 59, 0, tokyo), false},
		{"期限の日", "ship-202612", 90, time.Date(2027, 4, 1, 0, 0, 0, 0, tokyo), true},
		{"180 日の前日", "ship-202612", 180, time.Date(2027, 6, 29, 23, 59, 59, 0, tokyo), false},
		{"180 日の日", "ship-202612", 180, time.Date(2027, 6, 30, 0, 0, 0, 0, tokyo), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ShipKeyDue(c.key, c.days, c.now)
			if err != nil || got != c.want {
				t.Fatalf("捨ててよいか = %v (期待 %v) %v", got, c.want, err)
			}
		})
	}
	for _, bad := range []string{"order-202612", "ship-202613", ""} {
		if due, err := ShipKeyDue(bad, 90, day(2030, 1, 1)); err == nil || due {
			t.Fatalf("%q: 発送用の鍵でないのに答えた", bad)
		}
	}
	if due, err := ShipKeyDue("ship-202612", 0, day(2030, 1, 1)); err == nil || due {
		t.Fatal("0 日を受け付けた")
	}
}

func TestDestroyedRecordWithoutLineEndStopsUse(t *testing.T) {
	ring, _, dir := newRing(t, day(2026, 12, 26))
	name, _, _ := ring.Current(KindOrder)
	// 形は正しいが、行の終わりが無い (書いている途中で止まった形)。
	line := `{"key_id":"order-202611","time":"2026-12-01T00:00:00Z"}`
	if err := os.WriteFile(filepath.Join(dir, destroyedFile), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ring.PrivateKey(name); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("行の終わりが無い記録を、そのまま読んだ: %v", err)
	}
}

func TestNewKeepsFreshHalfWrittenFiles(t *testing.T) {
	dir := t.TempDir()
	fresh := filepath.Join(dir, ".key-456")
	if err := os.WriteFile(fresh, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := New(dir, time.Now); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("いま書いている最中かもしれない書きかけを消した: %v", err)
	}
}

func TestNewFailsWhenFirstStageLayoutCannotBeChecked(t *testing.T) {
	dir := t.TempDir()
	loop := filepath.Join(dir, "current.json")
	// 自分自身を指すリンクは、たどれない (「無い」とは違う失敗になる)。
	if err := os.Symlink(loop, loop); err != nil {
		t.Skipf("リンクを作れない: %v", err)
	}

	_, err := New(dir, time.Now)

	if err == nil || errors.Is(err, ErrOldLayout) {
		t.Fatalf("第 1 段の鍵が残っていないかを調べられないのに始めたか、理由が違う: %v", err)
	}
}

func TestCreatedReturnsTimeKeyWasMade(t *testing.T) {
	ring, clock, dir := newRing(t, day(2026, 12, 26))
	name, _, _ := ring.Current(KindOrder)
	clock.t = day(2027, 1, 5)

	created, err := ring.Created(name)

	if err != nil || !created.Equal(day(2026, 12, 26)) {
		t.Fatalf("鍵を作った時刻が違う: %v %v", created, err)
	}
	if _, err := ring.Created("order-202611"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("無い鍵の時刻を返した: %v", err)
	}
	old := filepath.Join(dir, "order-202610.json")
	if err := os.WriteFile(old, []byte(`{"key_id":"order-202610","private_key":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ring.Created("order-202610"); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("作った時刻の無い鍵の時刻を返した: %v", err)
	}
}
