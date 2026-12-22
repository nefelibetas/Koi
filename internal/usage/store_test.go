package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScoreUsesCountAndRecency(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	store := Open("")
	store.RecordAt("app:one", now.Add(-30*time.Minute))
	store.RecordAt("app:one", now.Add(-20*time.Minute))
	store.RecordAt("app:old", now.Add(-40*24*time.Hour))
	store.RecordAt("app:old", now.Add(-39*24*time.Hour))
	store.RecordAt("file:C:\\Reports\\A.pdf", now.Add(-20*time.Minute))
	store.RecordAt("file:c:\\reports\\a.pdf", now.Add(-10*time.Minute))

	if got, want := store.Score("app:one", now), int64(2*400); got != want {
		t.Fatalf("recent score = %d, want %d", got, want)
	}
	if got, want := store.Score("app:old", now), int64(2*25); got != want {
		t.Fatalf("old score = %d, want %d", got, want)
	}
	// 同一文件路径大小写不同也只累计为一个条目。
	if got, want := store.Score("file:c:\\REPORTS\\a.pdf", now), int64(2*400); got != want {
		t.Fatalf("file score = %d, want %d", got, want)
	}
	if got := store.Score("app:missing", now); got != 0 {
		t.Fatalf("missing score = %d", got)
	}

	// 分档边界：1 小时权重 400，1 天权重 300，1 周权重 200，1 月权重 100。
	cases := []struct {
		age  time.Duration
		want int64
	}{
		{30 * time.Minute, 400},
		{2 * time.Hour, 300},
		{3 * 24 * time.Hour, 200},
		{15 * 24 * time.Hour, 100},
		{60 * 24 * time.Hour, 25},
	}
	for index, tc := range cases {
		id := "app:bucket-" + itoa(index)
		store.RecordAt(id, now.Add(-tc.age))
		if got := store.Score(id, now); got != tc.want {
			t.Fatalf("score at age %v = %d, want %d", tc.age, got, tc.want)
		}
	}
}

func TestPersistenceAndPrune(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Koi", "usage.json")
	now := time.Now()
	store := Open(path)
	for i := range maxEntries + 20 {
		for range i%3 + 1 {
			store.RecordAt("file:C:\\f"+itoa(i)+".txt", now)
		}
	}
	// 最高频条目的分数应排在前面。
	store.RecordAt("app:top", now.Add(-time.Minute))
	store.RecordAt("app:top", now.Add(-time.Minute))
	store.RecordAt("app:top", now.Add(-time.Minute))
	store.Flush()

	reloaded := Open(path)
	entries := len(reloaded.entries)
	if entries == 0 || entries > maxEntries {
		t.Fatalf("reloaded entries = %d, want 1..%d", entries, maxEntries)
	}
	if got := reloaded.Score("app:top", time.Now()); got <= 0 {
		t.Fatalf("top entry lost: score=%d", got)
	}
	if got := reloaded.Score("file:c:\\f0.txt", time.Now()); got <= 0 {
		t.Fatalf("file id not normalized: score=%d", got)
	}

	// 损坏的文件按空表处理。
	broken := filepath.Join(t.TempDir(), "usage.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Open(broken); len(got.entries) != 0 {
		t.Fatalf("broken file loaded %d entries", len(got.entries))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
