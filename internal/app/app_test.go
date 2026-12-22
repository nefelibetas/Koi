package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"koi/internal/apps"
	"koi/internal/bookmarks"
	"koi/internal/clipboard"
	"koi/internal/files"
	"koi/internal/launcher"
	"koi/internal/usage"
	"koi/internal/windows"

	"github.com/egoist/mygo/ui"
)

func isolateConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	} else {
		t.Setenv("XDG_CONFIG_HOME", dir)
	}
	return dir
}

func isolateCacheDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("LocalAppData", dir)
	} else {
		t.Setenv("XDG_CACHE_HOME", dir)
	}
	return dir
}

func TestWatchPageTransitions(t *testing.T) {
	isolateConfigDir(t)
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
	selected := ui.NewSignal(launcher.ItemId(""))
	l := &Launcher{Query: query, PageState: page, Selected: selected}
	tt := ui.NewTester(func() {
		l.watchPageTransitions()
		ui.Box()
	}, 120, 80)
	defer tt.Close()
	tt.Frame()

	// 主页根输入查询进入混合搜索，默认应用类别。
	query.Set("abc")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageHomeSearch || got.Section != launcher.SectionApps {
		t.Fatalf("typed query gave %+v", got)
	}

	// 查询内容变化保持当前类别。
	l.selectMixedSection(launcher.SectionFiles)
	query.Set("abcd")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageHomeSearch || got.Section != launcher.SectionFiles {
		t.Fatalf("query change gave %+v", got)
	}

	// 清空查询（含仅空白）回到主页根页面。
	query.Set("   ")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageHome {
		t.Fatalf("cleared query gave %+v", got)
	}

	// 显式模式不随查询切换；清空查询仍保持显式页面。
	page.Set(launcher.PageState{Kind: launcher.PageFiles})
	query.Set("abc")
	tt.Frame()
	query.Set("")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageFiles {
		t.Fatalf("explicit page changed to %+v", got)
	}
}

func TestFiltersDoNotAffectPageTransitions(t *testing.T) {
	isolateConfigDir(t)
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
	filters := ui.NewSignalFunc([]files.Filter(nil), filtersEqual)
	selected := ui.NewSignal(launcher.ItemId(""))
	l := &Launcher{Query: query, PageState: page, Filters: filters, Selected: selected}
	tt := ui.NewTester(func() {
		l.watchPageTransitions()
		ui.Box()
	}, 120, 80)
	defer tt.Close()
	tt.Frame()

	filter, ok := files.ParseFilterToken("ext:pdf")
	if !ok {
		t.Fatal("ext:pdf should parse")
	}
	// 只有过滤条件、没有关键词时留在主页，不进入混合搜索。
	filters.Set([]files.Filter{filter})
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageHome {
		t.Fatalf("filters only gave %+v", got)
	}

	// 输入查询进入混合搜索，固定从应用类别开始，不受过滤条件影响。
	query.Set("abc")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageHomeSearch || got.Section != launcher.SectionApps {
		t.Fatalf("query with filters gave %+v", got)
	}
	// 过滤条件不再限制 Tab 切换或强制文件类别。
	l.selectMixedSection(launcher.SectionFiles)
	if got := page.Peek(); got.Section != launcher.SectionFiles {
		t.Fatalf("switched to files with filters: %+v", got)
	}
	l.selectMixedSection(launcher.SectionWindows)
	if got := page.Peek(); got.Section != launcher.SectionWindows {
		t.Fatalf("switched to windows with filters: %+v", got)
	}
	query.Set("abcd")
	tt.Frame()
	if got := page.Peek(); got.Section != launcher.SectionWindows {
		t.Fatalf("query change with filters gave %+v", got)
	}

	// `>` 工具查询固定在应用分组；清空查询后带过滤条件也回主页。
	query.Set(">calc")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageHomeSearch || got.Section != launcher.SectionApps {
		t.Fatalf("tool query with filters gave %+v", got)
	}
	query.Set("")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageHome {
		t.Fatalf("cleared query with filters gave %+v", got)
	}

	// 文件搜索是显式模式，查询和过滤条件变化都不改变页面。
	page.Set(launcher.PageState{Kind: launcher.PageFiles})
	query.Set("abc")
	tt.Frame()
	query.Set("")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageFiles {
		t.Fatalf("explicit file page changed to %+v", got)
	}
}

func TestSelectMixedSectionRemembersSelections(t *testing.T) {
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	selected := ui.NewSignal(launcher.ItemId("app:one"))
	l := &Launcher{PageState: page, Selected: selected}

	l.selectMixedSection(launcher.SectionFiles)
	if got := page.Peek(); got.Kind != launcher.PageHomeSearch || got.Section != launcher.SectionFiles {
		t.Fatalf("switch to files gave %+v", got)
	}
	if got := selected.Peek(); got != "" {
		t.Fatalf("first files switch selected %q, want empty", got)
	}
	selected.Set("file:one")

	l.selectMixedSection(launcher.SectionApps)
	if got := selected.Peek(); got != "app:one" {
		t.Fatalf("restored apps selection %q", got)
	}
	selected.Set("app:two")

	l.selectMixedSection(launcher.SectionFiles)
	if got := selected.Peek(); got != "file:one" {
		t.Fatalf("restored files selection %q", got)
	}
	selected.Set("file:two")

	l.selectMixedSection(launcher.SectionApps)
	if got := selected.Peek(); got != "app:two" {
		t.Fatalf("apps selection after changes %q", got)
	}

	// 第三个分类（窗口）也有独立的选中记忆。
	l.selectMixedSection(launcher.SectionWindows)
	if got := selected.Peek(); got != "" {
		t.Fatalf("first windows switch selected %q, want empty", got)
	}
	selected.Set("window:one")
	l.selectMixedSection(launcher.SectionApps)
	if got := selected.Peek(); got != "app:two" {
		t.Fatalf("apps selection with windows %q", got)
	}
	l.selectMixedSection(launcher.SectionWindows)
	if got := selected.Peek(); got != "window:one" {
		t.Fatalf("restored windows selection %q", got)
	}
}

func TestWindowContentItems(t *testing.T) {
	items := windowContentItems([]windows.Window{{
		Handle:    0x2a,
		Title:     "Report - Chrome",
		Process:   "chrome.exe",
		ProcessID: 42,
	}}, "report")
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	item := items[0]
	if item.Id != launcher.WindowId(0x2a) || item.Name != "Report - Chrome" || item.Path != "chrome.exe" || item.Size != -1 {
		t.Fatalf("window item = %+v", item)
	}
	if len(item.Highlights) != 1 || item.Highlights[0].Start != 0 || item.Highlights[0].End != 6 {
		t.Fatalf("window highlights = %+v", item.Highlights)
	}
	if handle, ok := launcher.ParseWindowId(item.Id); !ok || handle != 0x2a {
		t.Fatalf("window id roundtrip = %x, %v", handle, ok)
	}
	if got := windowContentItems(nil, "x"); got != nil {
		t.Fatalf("empty windows = %+v", got)
	}
	noProcess := windowContentItems([]windows.Window{{Handle: 0x2b, Title: "No Process", ProcessID: 99}}, "")
	if len(noProcess) != 1 || noProcess[0].Path != "PID 99" {
		t.Fatalf("fallback process = %+v", noProcess)
	}
}

func TestRefreshActionItemsUsesHomeOrder(t *testing.T) {
	isolateConfigDir(t)
	base := launcher.ActionItems()
	if len(base) < 2 {
		t.Fatalf("action items = %v", base)
	}
	order := make([]string, len(base))
	for i := range base {
		order[i] = string(base[len(base)-1-i].Id)
	}
	l := &Launcher{
		Actions:   ui.NewSignalFunc([]launcher.ContentItem(nil), nil),
		Bookmarks: bookmarks.Open(""),
		settings:  storedSettings{HomeOrder: order},
	}
	l.refreshActionItems()
	got := l.Actions.Peek()
	if len(got) != len(order) {
		t.Fatalf("got %d items, want %d", len(got), len(order))
	}
	for i := range order {
		if string(got[i].Id) != order[i] {
			t.Fatalf("item %d = %q, want %q", i, got[i].Id, order[i])
		}
	}
}

func TestHomeOrderPersistence(t *testing.T) {
	isolateConfigDir(t)
	items := []launcher.ContentItem{
		{Id: "action:a", Name: "A"},
		{Id: "action:b", Name: "B"},
		{Id: "action:c", Name: "C"},
	}
	l := &Launcher{
		Actions: ui.NewSignalFunc(items, nil),
		settings: storedSettings{
			HomeOrder: []string{"action:a", "action:b", "action:c"},
		},
	}
	l.reorderHomeActions([]int{2}, 0)
	got := l.Actions.Peek()
	wantOrder := []string{"action:c", "action:a", "action:b"}
	if len(got) != len(wantOrder) {
		t.Fatalf("reordered items = %v", got)
	}
	for i := range wantOrder {
		if string(got[i].Id) != wantOrder[i] {
			t.Fatalf("reordered item %d = %q, want %q", i, got[i].Id, wantOrder[i])
		}
	}
	if loaded := loadSettings(); !slices.Equal(loaded.HomeOrder, wantOrder) {
		t.Fatalf("persisted home order = %v, want %v", loaded.HomeOrder, wantOrder)
	}
}

func TestMoveBookmarkUsesGlobalHomeOrder(t *testing.T) {
	isolateConfigDir(t)
	items := []launcher.ContentItem{
		{Id: "bookmark:a", Name: "A"},
		{Id: launcher.ActionModeId(launcher.PageApps), Name: "Apps"},
		{Id: "bookmark:b", Name: "B"},
	}
	l := &Launcher{
		Actions: ui.NewSignalFunc(items, nil),
		settings: storedSettings{
			HomeOrder: []string{"bookmark:a", string(launcher.ActionModeId(launcher.PageApps)), "bookmark:b"},
		},
	}
	l.moveBookmark(items[0], 1)
	got := l.Actions.Peek()
	wantOrder := []string{string(launcher.ActionModeId(launcher.PageApps)), "bookmark:a", "bookmark:b"}
	for i := range wantOrder {
		if string(got[i].Id) != wantOrder[i] {
			t.Fatalf("moved item %d = %q, want %q", i, got[i].Id, wantOrder[i])
		}
	}
	if loaded := loadSettings(); !slices.Equal(loaded.HomeOrder, wantOrder) {
		t.Fatalf("persisted home order = %v, want %v", loaded.HomeOrder, wantOrder)
	}
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEngineIconCacheRoundTrip(t *testing.T) {
	isolateCacheDir(t)
	data := tinyPNG(t)

	path := engineIconCachePath("custom:example")
	if strings.ContainsRune(filepath.Base(path), ':') {
		t.Fatalf("cache file name contains a colon: %q", filepath.Base(path))
	}
	if err := saveEngineIconCache("custom:example", data); err != nil {
		t.Fatalf("save cache: %v", err)
	}
	icon, ok := loadEngineIconCache("custom:example")
	if !ok || icon == nil {
		t.Fatal("cached icon did not load")
	}

	// 损坏的缓存文件应被当作未命中，以便重新联网获取。
	if err := os.WriteFile(path, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadEngineIconCache("custom:example"); ok {
		t.Fatal("corrupt cache decoded successfully")
	}
	removeEngineIconCache("custom:example")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("removed cache still exists: %v", err)
	}
}

func TestFetchSiteIconReturnsOriginalBytes(t *testing.T) {
	data := tinyPNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	old := faviconClient
	faviconClient = server.Client()
	defer func() { faviconClient = old }()

	icon, got := fetchSiteIcon(server.URL + "/search?q=%s")
	if icon == nil {
		t.Fatal("fetchSiteIcon returned no icon")
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("fetchSiteIcon returned %d bytes, want original %d", len(got), len(data))
	}
}

func TestWatchResultsToolMode(t *testing.T) {
	isolateConfigDir(t)
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageApps})
	results := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	mixedApps := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	mixedFiles := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	mixedWindows := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	filters := ui.NewSignalFunc([]files.Filter(nil), filtersEqual)
	fileLimit := ui.NewSignal(files.PageSize)
	fileHasMore := ui.NewSignal(false)
	clipboardEntries := ui.NewSignalFunc([]clipboard.Entry(nil), clipboardEntriesEqual)
	l := &Launcher{
		Query:            query,
		PageState:        page,
		Results:          results,
		MixedApps:        mixedApps,
		MixedFiles:       mixedFiles,
		MixedWindows:     mixedWindows,
		Filters:          filters,
		fileLimit:        fileLimit,
		fileHasMore:      fileHasMore,
		ClipboardEntries: clipboardEntries,
		Apps:             apps.New(nil, nil),
		Files:            files.NewCatalog(nil, files.FilterOptions{}),
	}
	tt := ui.NewTester(func() {
		l.watchResults()
		ui.Box()
	}, 120, 80)
	defer tt.Close()
	tt.Frame()

	// 普通搜索不再注入旧前缀工具结果。
	query.Set("=2*(3+4)")
	tt.Frame()
	if got := results.Peek(); len(got) != 0 {
		t.Fatalf("apps page prefix results = %+v", got)
	}

	// 主页混合搜索以 `>` 开头时显示工具选择列表，不搜索应用、文件与窗口。
	page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	query.Set(">")
	tt.Frame()
	if got := mixedApps.Peek(); len(got) != 5 || got[0].Id != launcher.ToolPickId(launcher.ToolCalc) || got[0].Path == "" {
		t.Fatalf("tool choices = %+v", got)
	}
	if len(mixedFiles.Peek()) != 0 || len(mixedWindows.Peek()) != 0 {
		t.Fatalf("tool query leaked other groups: files=%+v windows=%+v", mixedFiles.Peek(), mixedWindows.Peek())
	}
	query.Set("> b64")
	tt.Frame()
	if got := mixedApps.Peek(); len(got) != 1 || got[0].Id != launcher.ToolPickId(launcher.ToolBase64) {
		t.Fatalf("filtered tool choices = %+v", got)
	}

	// 显式文件搜索中输入 `>` 同样展示工具选择列表，忽略过滤条件。
	filter, ok := files.ParseFilterToken("ext:pdf")
	if !ok {
		t.Fatal("ext:pdf should parse")
	}
	filters.Set([]files.Filter{filter})
	page.Set(launcher.PageState{Kind: launcher.PageFiles})
	query.Set("> b64")
	tt.Frame()
	if got := results.Peek(); len(got) != 1 || got[0].Id != launcher.ToolPickId(launcher.ToolBase64) {
		t.Fatalf("file mode tool query = %+v", got)
	}
	filters.Set(nil)

	// 工具选择页：空查询列出全部工具，输入文字筛选工具。
	query.Set("")
	page.Set(launcher.PageState{Kind: launcher.PageTools})
	tt.Frame()
	if got := results.Peek(); len(got) != 5 || got[0].Id != launcher.ToolPickId(launcher.ToolCalc) {
		t.Fatalf("tools page = %+v", got)
	}
	query.Set("uuid")
	tt.Frame()
	if got := results.Peek(); len(got) != 1 || got[0].Id != launcher.ToolPickId(launcher.ToolUUID) {
		t.Fatalf("tools page filter = %+v", got)
	}

	// 进入具体工具后，输入作为参数生成结果；非法输入返回空。
	query.Set("2*(3+4)")
	page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolCalc})
	tt.Frame()
	got := results.Peek()
	if len(got) != 1 || got[0].Id != "tool:calc:0" || got[0].Name != "14" || got[0].CopyText != "14" {
		t.Fatalf("calc tool results = %+v", got)
	}
	query.Set("2+")
	tt.Frame()
	if got := results.Peek(); len(got) != 0 {
		t.Fatalf("invalid calc results = %+v", got)
	}
	page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolTimestamp})
	query.Set("")
	tt.Frame()
	if got := results.Peek(); len(got) != 2 || got[0].Id != "tool:ts:0" || got[1].Id != "tool:ts:1" {
		t.Fatalf("timestamp tool results = %+v", got)
	}

	// Base64 默认编码，切换 ToolMode 后解码并保留输入内容。
	page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolBase64})
	query.Set("hello")
	tt.Frame()
	if got := results.Peek(); len(got) != 1 || got[0].CopyText != "aGVsbG8=" {
		t.Fatalf("base64 encode results = %+v", got)
	}
	page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolBase64, ToolMode: launcher.ToolModeDecode})
	query.Set("aGVsbG8=")
	tt.Frame()
	if got := results.Peek(); len(got) != 1 || got[0].CopyText != "hello" || got[0].Name != "hello" {
		t.Fatalf("base64 decode results = %+v", got)
	}

	// 哈希工具同时返回六种算法结果，每行带算法标签。
	page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolHash})
	query.Set("hello")
	tt.Frame()
	got = results.Peek()
	if len(got) != 6 || got[0].CopyText != "5d41402abc4b2a76b9719d911017c592" ||
		got[0].Name != "MD5: 5d41402abc4b2a76b9719d911017c592" || got[5].Id != "tool:hash:5" {
		t.Fatalf("hash tool results = %+v", got)
	}
}

func TestActivateToolChoiceEntersToolMode(t *testing.T) {
	query := ui.NewSignal(">calc ")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	filters := ui.NewSignalFunc([]files.Filter(nil), filtersEqual)
	filtersOpen := ui.NewSignal(true)
	l := &Launcher{
		Query:       query,
		PageState:   page,
		Filters:     filters,
		FiltersOpen: filtersOpen,
	}
	l.activateItem(launcher.ContentItem{Id: launcher.ToolPickId(launcher.ToolCalc)})
	if got := page.Peek(); got.Kind != launcher.PageTools || got.Tool != launcher.ToolCalc {
		t.Fatalf("page after tool choice = %+v", got)
	}
	if query.Peek() != "" || len(filters.Peek()) != 0 || filtersOpen.Peek() {
		t.Fatalf("state after tool choice: query=%q filters=%+v open=%v", query.Peek(), filters.Peek(), filtersOpen.Peek())
	}
}

func TestUsageRanksSplitsAppsAndFiles(t *testing.T) {
	store := usage.Open(filepath.Join(t.TempDir(), "usage.json"))
	now := time.Now()
	store.RecordAt("app:hot", now.Add(-time.Minute))
	store.RecordAt("app:hot", now.Add(-time.Minute))
	store.RecordAt("file:C:\\Reports\\A.pdf", now.Add(-time.Minute))
	store.RecordAt("file:c:\\reports\\B.pdf", now.Add(-2*time.Hour))
	store.RecordAt("bookmark:ignored", now)

	l := &Launcher{Usage: store}
	appRank, fileRanks := l.usageRanks(now)
	if appRank == nil || appRank("app:hot") != 800 || appRank("app:missing") != 0 {
		t.Fatalf("app rank = %v", appRank("app:hot"))
	}
	if len(fileRanks) != 2 || fileRanks[0].Path != `c:\reports\a.pdf` || fileRanks[1].Path != `c:\reports\b.pdf` {
		t.Fatalf("file ranks = %+v", fileRanks)
	}
	if fileRanks[0].Score <= fileRanks[1].Score {
		t.Fatalf("file ranks not sorted desc: %+v", fileRanks)
	}

	// 复用临时容器：新快照不残留上一轮的条目。
	store2 := usage.Open("")
	store2.RecordAt("file:c:\\only.txt", now)
	l.Usage = store2
	appRank, fileRanks = l.usageRanks(now)
	if appRank != nil {
		t.Fatal("expected no app ranks for file-only usage")
	}
	if len(fileRanks) != 1 || fileRanks[0].Path != `c:\only.txt` {
		t.Fatalf("second snapshot = %+v", fileRanks)
	}
}
