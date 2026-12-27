package innerstore

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kagiyaku.example/sample/internal/envelope"
)

func sealed(t *testing.T, orderID, plaintext string) envelope.Envelope {
	t.Helper()
	_, pub, err := envelope.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	env, err := envelope.Seal(pub, envelope.PurposeShipping, "k1", orderID, []byte(plaintext))
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestPutThenGetReturnsSameEnvelope(t *testing.T) {
	s, _ := New(t.TempDir())
	env := sealed(t, "order-0001-abcd", "x")

	if err := s.Put(env); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("order-0001-abcd")

	if err != nil || got != env {
		t.Fatalf("保管した封が戻らない: %v", err)
	}
}

func TestPutRefusesSecondEnvelopeForSameOrderAndKeepsFirst(t *testing.T) {
	s, _ := New(t.TempDir())
	first := sealed(t, "order-0001-abcd", "first")
	second := sealed(t, "order-0001-abcd", "second")
	if err := s.Put(first); err != nil {
		t.Fatal(err)
	}

	err := s.Put(second)

	if !errors.Is(err, ErrDuplicate) {
		t.Fatalf("同じ注文の番号の封を 2 度受けた: %v", err)
	}
	if got, _ := s.Get("order-0001-abcd"); got != first {
		t.Fatal("前の封が書き換えられた")
	}
}

func TestStoredFileDoesNotContainPlaintext(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	if err := s.Put(sealed(t, "order-0001-abcd", "tokyo-secret-address-12345")); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "order-0001-abcd.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored envelope.Envelope
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(stored.Sealed)

	if err != nil || len(decoded) == 0 {
		t.Fatalf("試験の前提が成り立っていない: 封を base64 から戻せない: %v", err)
	}
	// 封は base64 で入っているので、戻した中身も調べる。
	if strings.Contains(string(raw), "tokyo-secret-address") || strings.Contains(string(decoded), "tokyo-secret-address") {
		t.Fatal("内側の保管場所に平文がある")
	}
}

func TestGetUnknownOrPathLikeOrderIsNotFound(t *testing.T) {
	root := t.TempDir()
	s, _ := New(filepath.Join(root, "store"))
	// 保管場所の外に、読める形のファイルを実際に置く。番号の形の確かめが無ければ、これを読んでしまう。
	outside, _ := json.Marshal(sealed(t, "order-0001-abcd", "x"))
	if err := os.WriteFile(filepath.Join(root, "outside-file.json"), outside, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"order-9999-zzzz", "../outside-file", ""} {
		if _, err := s.Get(id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%q: 見つからないはず: %v", id, err)
		}
	}
}

func TestPutLeavesNoTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	if err := s.Put(sealed(t, "order-0001-abcd", "x")); err != nil {
		t.Fatal(err)
	}
	_ = s.Put(sealed(t, "order-0001-abcd", "second"))

	entries, err := os.ReadDir(dir)

	if err != nil || len(entries) != 1 || entries[0].Name() != "order-0001-abcd.json" {
		t.Fatalf("保管場所に、封のほかのファイルが残っている: %v %v", entries, err)
	}
}

func TestPutRejectsInvalidEnvelope(t *testing.T) {
	s, _ := New(t.TempDir())
	bad := sealed(t, "order-0001-abcd", "x")
	bad.OrderID = "../escape"

	if err := s.Put(bad); err == nil {
		t.Fatal("形の正しくない封を保管した")
	}
}

func TestGetReportsUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	if err := os.WriteFile(filepath.Join(dir, "order-0001-abcd.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := s.Get("order-0001-abcd")

	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("壊れたファイルを、無いものとして扱った: %v", err)
	}
}

func TestNewFailsWhenDirCannotBeCreated(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := New(filepath.Join(blocker, "sub")); err == nil {
		t.Fatal("作れない場所なのに、エラーにならない")
	}
}

func TestPutFailsWhenStoreDirIsGone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	s, _ := New(dir)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	err := s.Put(sealed(t, "order-0001-abcd", "x"))

	if err == nil || errors.Is(err, ErrDuplicate) {
		t.Fatalf("置き場が無いのに、保管できたか、2 度目として扱った: %v", err)
	}
}

// 保管してあるファイルが JSON としては読めても、封の形でなければ、封として返さない。
func TestGetRejectsStoredFileThatIsNotAnEnvelope(t *testing.T) {
	other := sealed(t, "order-0002-abcd", "x")
	otherRaw, _ := json.Marshal(other)
	cases := map[string]string{
		"空の入れ物":  "{}",
		"null":   "null",
		"別の注文の封": string(otherRaw),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			s, _ := New(dir)
			if err := os.WriteFile(filepath.Join(dir, "order-0001-abcd.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := s.Get("order-0001-abcd")

			if !errors.Is(err, ErrCorrupt) {
				t.Fatalf("封の形でないファイルを、封として返した: %v", err)
			}
		})
	}
}

func TestNewRemovesLeftoverIncomingFiles(t *testing.T) {
	dir := t.TempDir()
	leftover := filepath.Join(dir, ".incoming-123")
	fresh := filepath.Join(dir, ".incoming-456")
	for _, path := range []string{leftover, fresh} {
		if err := os.WriteFile(path, []byte("half"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(leftover, old, old); err != nil {
		t.Fatal(err)
	}

	if _, err := New(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("古い書きかけが残っている: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("いま書いている最中かもしれない書きかけを消した: %v", err)
	}
}

func TestReplaceLeavesOnlyNewEnvelope(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	old, next := sealed(t, "order-0001-abcd", "x"), sealed(t, "order-0001-abcd", "x")
	if err := s.Put(old); err != nil {
		t.Fatal(err)
	}

	if err := s.Replace(old, next); err != nil {
		t.Fatal(err)
	}

	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("封が 1 つになっていない: %v", entries)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "order-0001-abcd.json"))
	if strings.Contains(string(raw), old.Sealed) || !strings.Contains(string(raw), next.Sealed) {
		t.Fatal("元の封が残っているか、新しい封が無い")
	}
}

func TestReplaceRefusesWrongTargetAndKeepsStoredOne(t *testing.T) {
	s, _ := New(t.TempDir())
	stored := sealed(t, "order-0001-abcd", "x")
	if err := s.Put(stored); err != nil {
		t.Fatal(err)
	}
	another := sealed(t, "order-0001-abcd", "y")
	invalid := stored
	invalid.Sealed = ""

	if err := s.Replace(another, another); !errors.Is(err, ErrChanged) {
		t.Fatalf("保管してある封と違うのに置き換えた: %v", err)
	}
	if err := s.Replace(stored, sealed(t, "order-0002-abcd", "x")); !errors.Is(err, ErrChanged) {
		t.Fatalf("別の注文の封に置き換えた: %v", err)
	}
	if err := s.Replace(stored, invalid); err == nil {
		t.Fatal("形の正しくない封に置き換えた")
	}
	unknown := sealed(t, "order-0003-abcd", "x")
	if err := s.Replace(unknown, unknown); !errors.Is(err, ErrNotFound) {
		t.Fatalf("無い封を置き換えた: %v", err)
	}
	if got, _ := s.Get("order-0001-abcd"); got != stored {
		t.Fatal("断ったのに、保管してある封が変わった")
	}
}

func TestOrdersByKeyGroupsAndFailsOnUnreadable(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	for _, id := range []string{"order-0001-abcd", "order-0002-abcd"} {
		if err := s.Put(sealed(t, id, "x")); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.OrdersByKey()
	if err != nil || len(got) != 1 || len(got["k1"]) != 2 {
		t.Fatalf("鍵ごとに分けられない: %v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "order-0003-abcd.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.OrdersByKey(); err == nil {
		t.Fatal("読めない封を黙って飛ばした")
	}
}

func TestOpenRefusesMissingStoreAndDoesNotCreateIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "envelopes")

	_, err := Open(dir)

	if !errors.Is(err, ErrNoStore) {
		t.Fatalf("無い保管場所を開いた: %v", err)
	}
	if _, statErr := os.Stat(dir); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("保管場所を作ってしまった: %v", statErr)
	}
}

func TestOpenRefusesFileInPlaceOfStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "envelopes")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path); !errors.Is(err, ErrNoStore) {
		t.Fatalf("ファイルを保管場所として開いた: %v", err)
	}
}

func TestOpenReadsExistingStore(t *testing.T) {
	dir := t.TempDir()
	first, _ := New(dir)
	env := sealed(t, "order-0001-abcd", "x")
	if err := first.Put(env); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.Get("order-0001-abcd"); err != nil {
		t.Fatalf("ある保管場所の封を読めない: %v", err)
	}
}

func TestSinceIsWrittenOnceAndKept(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	first := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	got, err := s.Since(first)
	if err != nil || !got.Equal(first) {
		t.Fatalf("目印を書けない: %v %v", got, err)
	}
	again, _ := New(dir)
	later, err := again.Since(first.AddDate(0, 1, 0))

	if err != nil || !later.Equal(first) {
		t.Fatalf("2 度目に、目印を書き換えた: %v %v", later, err)
	}
	if byKey, err := again.OrdersByKey(); err != nil || len(byKey) != 0 {
		t.Fatalf("目印を封として読んだ: %v %v", byKey, err)
	}
}

func TestSinceRejectsBrokenMark(t *testing.T) {
	for _, content := range []string{"", "いつか\n", "2026-12-01T09:00:00Z"} {
		dir := t.TempDir()
		s, _ := New(dir)
		if err := os.WriteFile(filepath.Join(dir, sinceFile), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := s.Since(time.Now()); !errors.Is(err, ErrBadMark) {
			t.Fatalf("壊れた目印 %q を読んだ: %v", content, err)
		}
	}
}

// 指す先の無いリンクが目印の名前で置かれていても、読み直しを繰り返さずに断る。
func TestSinceStopsOnDanglingLink(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(dir)
	if err := os.Symlink(filepath.Join(dir, "nowhere"), filepath.Join(dir, sinceFile)); err != nil {
		t.Skipf("リンクを作れない: %v", err)
	}

	if _, err := s.Since(time.Now()); !errors.Is(err, ErrBadMark) {
		t.Fatalf("読めない目印を受け付けた: %v", err)
	}
}

// 保管場所の名前に、ファイルの名前の照合で特別な意味を持つ記号があっても、古い書きかけを消す。
func TestNewRemovesLeftoversWhenDirNameHasPatternChars(t *testing.T) {
	for _, name := range []string{"a[1]", "a[", "a*b", "a?b"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), name)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			leftover := filepath.Join(dir, ".incoming-123")
			if err := os.WriteFile(leftover, []byte("half"), 0o600); err != nil {
				t.Fatal(err)
			}
			// 書きかけでない古いファイル (封の名前の形) は、消さない。
			keep := filepath.Join(dir, "o-0001.json")
			if err := os.WriteFile(keep, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			old := time.Now().Add(-2 * time.Hour)
			for _, path := range []string{leftover, keep} {
				if err := os.Chtimes(path, old, old); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := New(dir); err != nil {
				t.Fatalf("保管場所を開けない: %v", err)
			}

			if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("古い書きかけが残っている: %v", err)
			}
			if _, err := os.Stat(keep); err != nil {
				t.Fatalf("書きかけでないファイルを消した: %v", err)
			}
		})
	}
}
