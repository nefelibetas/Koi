package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"koi/internal/modules/ntfs"
)

func TestParseFilterTokenRejectsNonFilters(t *testing.T) {
	for _, token := range []string{
		"", "report", "report.pdf", "ext:", "ext:pdf/", "ext:,", "in:", "in:work",
		"size:", "size:abc", "size:10mb", "size:>", "date:", "date:weekend",
		"date:2026-13-01", "is:", "is:link", "foo:bar", "-", "ext:pdf extra",
	} {
		if filter, ok := ParseFilterToken(token); ok {
			t.Fatalf("ParseFilterToken(%q) = %+v, want false", token, filter)
		}
	}
}

func TestParseFilterTokenKinds(t *testing.T) {
	filter, ok := ParseFilterToken("ext:.PDF,docx,pdf")
	if !ok || filter.Kind != FilterExt || filter.Value != "pdf,docx" || filter.Raw != "ext:.PDF,docx,pdf" {
		t.Fatalf("ext filter = %+v, ok=%v", filter, ok)
	}
	if !matchExt([]byte("archive.tar.GZ"), mustFilter(t, "ext:tar.gz").exts) {
		t.Fatal("tar.gz extension should match archive.tar.GZ")
	}
	if matchExt([]byte("pdf"), mustFilter(t, "ext:pdf").exts) {
		t.Fatal("bare name without dot should not match an extension")
	}

	in := mustFilter(t, `in:D:/work/`)
	if in.Kind != FilterIn || in.path != `d:\work\` {
		t.Fatalf("in filter = %+v", in)
	}
	drive := mustFilter(t, "in:D:")
	if drive.path != `d:\` {
		t.Fatalf("drive path = %q", drive.path)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		alias := mustFilter(t, "in:downloads")
		if !strings.HasSuffix(alias.path, `\downloads\`) {
			t.Fatalf("downloads alias path = %q", alias.path)
		}
	}

	exclude := mustFilter(t, "-Node_Modules")
	if exclude.Kind != FilterExclude || exclude.Value != "Node_Modules" || string(exclude.needle) != "node_modules" {
		t.Fatalf("exclude filter = %+v", exclude)
	}
	if dir := mustFilter(t, "is:dir"); dir.Kind != FilterDir {
		t.Fatalf("is:dir filter = %+v", dir)
	}
	if file := mustFilter(t, "is:file"); file.Kind != FilterFile {
		t.Fatalf("is:file filter = %+v", file)
	}
}

func TestParseFilterTokenSize(t *testing.T) {
	cases := []struct {
		token    string
		size     int64
		isDir    bool
		expected bool
	}{
		{">100mb", 100 << 20, false, false},
		{">100mb", (100 << 20) + 1, false, true},
		{">=100mb", 100 << 20, false, true},
		{"<1kb", 1023, false, true},
		{"<1kb", 1024, false, false},
		{"<=1kb", 1024, false, true},
		{"1kb..10mb", 1024, false, true},
		{"1kb..10mb", 10 << 20, false, true},
		{"1kb..10mb", (10 << 20) + 1, false, false},
		{">0b", 0, false, false},
		{">0b", 1, false, true},
		{"<1b", 0, false, true},
		{">0b", 100, true, false},
	}
	for _, tc := range cases {
		filter := mustFilter(t, "size:"+tc.token)
		got := matchFiltersMeta([]Filter{filter}, []byte("file.bin"), tc.size, time.Unix(0, 0), tc.isDir)
		if got != tc.expected {
			t.Fatalf("size:%s on size=%d dir=%v = %v, want %v", tc.token, tc.size, tc.isDir, got, tc.expected)
		}
	}
	if _, ok := ParseFilterToken("size:10mb..1mb"); ok {
		t.Fatal("inverted size range should be rejected")
	}
	if _, ok := ParseFilterToken("size:<0b"); ok {
		t.Fatal("size:<0b should be rejected")
	}
}

func TestParseFilterTokenDate(t *testing.T) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	matches := func(token string, at time.Time) bool {
		filter := mustFilter(t, token)
		return matchFiltersMeta([]Filter{filter}, []byte("file.txt"), 1, at, false)
	}
	if !matches("date:today", today) || matches("date:today", today.AddDate(0, 0, -1)) {
		t.Fatal("date:today window is wrong")
	}
	if !matches("date:yesterday", today.AddDate(0, 0, -1)) || matches("date:yesterday", today) {
		t.Fatal("date:yesterday window is wrong")
	}
	if !matches("date:week", now.Add(-3*24*time.Hour)) || matches("date:week", now.Add(-8*24*time.Hour)) {
		t.Fatal("date:week window is wrong")
	}
	if !matches("date:7d", now.Add(-3*24*time.Hour)) || matches("date:7d", now.Add(-8*24*time.Hour)) {
		t.Fatal("date:7d window is wrong")
	}
	days := mustFilter(t, "date:7d")
	if days.Days != 7 {
		t.Fatalf("7d days = %d", days.Days)
	}
	day := time.Date(2026, 1, 3, 18, 0, 0, 0, now.Location())
	if !matches("date:2026-01-03", day) || matches("date:2026-01-03", day.AddDate(0, 0, 1)) {
		t.Fatal("single date window is wrong")
	}
	if !matches("date:2026-01-01..2026-01-03", day) || !matches("date:2026-01-01..2026-01-03", time.Date(2026, 1, 1, 0, 0, 0, 0, now.Location())) {
		t.Fatal("date range should include both ends")
	}
	if matches("date:2026-01-01..2026-01-03", time.Date(2026, 1, 4, 0, 0, 0, 0, now.Location())) {
		t.Fatal("date range should exclude the day after")
	}
	if _, ok := ParseFilterToken("date:2026-01-03..2026-01-01"); ok {
		t.Fatal("inverted date range should be rejected")
	}
}

func TestCatalogSearchFiltered(t *testing.T) {
	now := time.Now()
	catalog := NewCatalog(nil)
	batch := []ntfs.Entry{
		{Name: "a.txt", Parent: RootRecord, Record: 10, Size: 10, MTime: uint32(now.Add(-time.Hour).Unix())},
		{Name: "b.txt", Parent: RootRecord, Record: 11, Size: 10, MTime: uint32(now.Add(-time.Hour).Unix())},
		{Name: "c.txt", Parent: RootRecord, Record: 12, Size: 10, MTime: uint32(now.Add(-time.Hour).Unix())},
		{Name: "d.txt", Parent: RootRecord, Record: 13, Size: 10, MTime: uint32(now.Add(-time.Hour).Unix())},
		{Name: "big.pdf", Parent: RootRecord, Record: 14, Size: 5 << 20, MTime: uint32(now.Add(-time.Hour).Unix())},
		{Name: "report.pdf", Parent: RootRecord, Record: 15, Size: 100, MTime: uint32(now.Add(-time.Hour).Unix())},
		{Name: "nested", Parent: RootRecord, Record: 20, Flags: ntfs.FlagDirectory},
		{Name: "deep.pdf", Parent: 20, Record: 21, Size: 50, MTime: uint32(now.Add(-time.Hour).Unix())},
		{Name: "node_modules", Parent: RootRecord, Record: 30, Flags: ntfs.FlagDirectory},
		{Name: "hidden.txt", Parent: 30, Record: 31, Size: 1, MTime: uint32(now.Unix())},
	}
	catalog.scanner = fakeScanner{
		volumes: []ntfs.Volume{{ID: "C:", MountPoint: `C:\`}},
		batches: [][]ntfs.Entry{batch},
	}
	built, err := catalog.scanAll()
	if err != nil {
		t.Fatal(err)
	}
	catalog.volumes = built

	// 过滤先于截断：前四条按名称排序的 txt 都被扩展名条件过滤掉，
	// limit=1 仍能取到第一个 pdf，并正确报告还有更多。
	results, hasMore := catalog.SearchFiltered("", []Filter{mustFilter(t, "ext:pdf")}, 1)
	if len(results) != 1 || results[0].Name != "big.pdf" || !hasMore {
		t.Fatalf("filtered first page = %+v hasMore=%v", results, hasMore)
	}
	results, hasMore = catalog.SearchFiltered("", []Filter{mustFilter(t, "ext:pdf")}, 3)
	if len(results) != 3 || hasMore {
		t.Fatalf("filtered full page = %+v hasMore=%v", results, hasMore)
	}

	// 空关键词配合条件时按名称顺序浏览；关键词与条件同时生效。
	results, _ = catalog.SearchFiltered("report", []Filter{mustFilter(t, "ext:pdf")}, 10)
	if len(results) != 1 || results[0].Path != `C:\report.pdf` {
		t.Fatalf("query+filter = %+v", results)
	}
	results, _ = catalog.SearchFiltered("", []Filter{mustFilter(t, "size:>1mb")}, 10)
	if len(results) != 1 || results[0].Name != "big.pdf" {
		t.Fatalf("size filter = %+v", results)
	}

	// in: 限定目录前缀，排除条件同时匹配名称与路径。
	results, _ = catalog.SearchFiltered("", []Filter{mustFilter(t, `in:C:\nested`)}, 10)
	if len(results) != 1 || results[0].Name != "deep.pdf" {
		t.Fatalf("in nested = %+v", results)
	}
	results, _ = catalog.SearchFiltered("", []Filter{mustFilter(t, "is:dir")}, 10)
	if len(results) != 2 || results[0].Name != "nested" || results[1].Name != "node_modules" {
		t.Fatalf("is:dir = %+v", results)
	}
	results, _ = catalog.SearchFiltered("", []Filter{mustFilter(t, "-node_modules")}, 10)
	if len(results) != 8 {
		t.Fatalf("exclude node_modules = %+v", results)
	}
	for _, result := range results {
		if result.Name == "hidden.txt" {
			t.Fatalf("excluded file returned: %+v", result)
		}
	}
	results, _ = catalog.SearchFiltered("", []Filter{mustFilter(t, "ext:pdf"), mustFilter(t, "-nested")}, 10)
	if len(results) != 2 {
		t.Fatalf("ext:pdf with path exclude = %+v", results)
	}

	// 没有条件时保持原来的 SearchLimit 行为；空查询无条件返回空。
	if got, _ := catalog.SearchFiltered("report", nil, 10); len(got) != 1 {
		t.Fatalf("no filters = %+v", got)
	}
	if got, more := catalog.SearchFiltered("", nil, 10); len(got) != 0 || more {
		t.Fatalf("empty query no filters = %+v more=%v", got, more)
	}
}

func TestCatalogSearchFilteredDelta(t *testing.T) {
	state := &volumeState{
		id:   "C:",
		root: `C:\`,
		base: Build(FilterExcluded([]RawEntry{
			{Name: "old.txt", Parent: RootRecord, Record: 10, Size: 1, MTime: 100},
		}, FilterOptions{})),
	}
	state.applyChanges([]ntfs.Change{{
		USN: 10, Reason: ntfs.ReasonFileCreate, Record: 11, Parent: RootRecord,
		Name: "new.pdf", Size: 10, MTime: 200,
	}})
	catalog := NewCatalog(nil)
	catalog.volumes = []*volumeState{state}
	results, hasMore := catalog.SearchFiltered("", []Filter{mustFilter(t, "ext:pdf")}, 10)
	if len(results) != 1 || results[0].Name != "new.pdf" || results[0].Path != `C:\new.pdf` || hasMore {
		t.Fatalf("delta filtered = %+v hasMore=%v", results, hasMore)
	}
}

func TestCatalogStatsExcludedPersistence(t *testing.T) {
	options := FilterOptions{IgnorePaths: []string{"windows"}}
	catalog := NewCatalog(nil, options)
	catalog.scanner = fakeScanner{
		volumes: []ntfs.Volume{{ID: "C:", MountPoint: `C:\`}},
		batches: [][]ntfs.Entry{{
			{Name: "Users", Parent: RootRecord, Record: 10, Flags: ntfs.FlagDirectory},
			{Name: "report.txt", Parent: 10, Record: 11, Size: 10, MTime: 100},
			{Name: "Windows", Parent: RootRecord, Record: 20, Flags: ntfs.FlagDirectory},
			{Name: "System32", Parent: 20, Record: 21, Flags: ntfs.FlagDirectory},
			{Name: "kernel.dll", Parent: 21, Record: 22, Size: 20, MTime: 200},
		}},
	}
	built, err := catalog.scanAll()
	if err != nil {
		t.Fatal(err)
	}
	catalog.volumes = built
	stats := catalog.Stats()
	if stats.Entries != 2 || stats.Excluded != 3 {
		t.Fatalf("stats entries=%d excluded=%d", stats.Entries, stats.Excluded)
	}
	if len(stats.IgnorePaths) != 1 || stats.IgnorePaths[0] != "windows" {
		t.Fatalf("stats ignore paths = %v", stats.IgnorePaths)
	}
	if len(stats.Volumes) != 1 || stats.Volumes[0].Entries != 2 || stats.Volumes[0].Excluded != 3 || !stats.Volumes[0].JournalActive {
		t.Fatalf("volume stats = %+v", stats.Volumes)
	}

	// 排除计数随数据库一起保存，重启从缓存加载后统计不丢失。
	databasePath := filepath.Join(t.TempDir(), "files.db")
	if err := writeDatabase(databasePath, options, snapshotVolumes(catalog.volumes)); err != nil {
		t.Fatal(err)
	}
	states, err := readDatabase(databasePath, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0].excluded != 3 {
		t.Fatalf("reloaded excluded = %+v", states)
	}
}

func mustFilter(t *testing.T, token string) Filter {
	t.Helper()
	filter, ok := ParseFilterToken(token)
	if !ok {
		t.Fatalf("ParseFilterToken(%q) failed", token)
	}
	return filter
}
