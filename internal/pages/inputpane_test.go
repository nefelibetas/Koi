package pages

import (
	"slices"
	"testing"

	"koi/internal/files"
	"koi/internal/launcher"

	"github.com/egoist/mygo/ui"
)

func newTestFilters() *ui.Signal[[]files.Filter] {
	return ui.NewSignalFunc([]files.Filter(nil), func(a, b []files.Filter) bool {
		return slices.EqualFunc(a, b, files.Filter.Equal)
	})
}

// TestEscape 覆盖 Escape 的状态：有查询先清空，显式模式退回主页，主页且
// 查询为空时退出；主页混合搜索清空后回到主页根页面。
func TestEscape(t *testing.T) {
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
	engine := ui.NewSignal(launcher.DefaultSearchEngineId)
	engines := ui.NewSignalFunc(launcher.BuiltinSearchEngines(), launcher.SearchEnginesEqual)
	exits := 0
	pane := NewInputPane(query, page, newTestFilters(), ui.NewSignal(false), engine, engines, ui.NewSignal(false), ui.NewSignal(false), nil, nil, nil, nil, func() { exits++ })
	tt := ui.NewTester(func() { pane.View() }, 480, 240)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}

	// 主页混合搜索 + 查询非空：清空查询并回到主页根页面。
	tt.Type("abc")
	page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if got := query.Peek(); got != "" || page.Peek().Kind != launcher.PageHome || exits != 0 {
		t.Fatalf("home search with query: query=%q page=%q exits=%d", got, page.Peek().Kind, exits)
	}

	// 显式模式 + 查询非空：只清空查询，保留显式页面。
	tt.Type("abc")
	page.Set(launcher.PageState{Kind: launcher.PageFiles})
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if got := query.Peek(); got != "" || page.Peek().Kind != launcher.PageFiles || exits != 0 {
		t.Fatalf("files with query: query=%q page=%q exits=%d", got, page.Peek().Kind, exits)
	}

	// 显式模式 + 查询为空：退回主页根页面。
	tt.Key(0, ui.KeyEscape)
	if page.Peek().Kind != launcher.PageHome || exits != 0 {
		t.Fatalf("files empty: page=%q exits=%d", page.Peek().Kind, exits)
	}

	// 主页根页面 + 查询为空：退出。
	tt.Key(0, ui.KeyEscape)
	if exits != 1 {
		t.Fatalf("home empty exits=%d", exits)
	}
}

func TestSearchFilterTokenInput(t *testing.T) {
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageFiles})
	filters := newTestFilters()
	engine := ui.NewSignal(launcher.DefaultSearchEngineId)
	engines := ui.NewSignalFunc(launcher.BuiltinSearchEngines(), launcher.SearchEnginesEqual)
	exits := 0
	pane := NewInputPane(query, page, filters, ui.NewSignal(false), engine, engines, ui.NewSignal(false), ui.NewSignal(false), nil, nil, nil, nil, func() { exits++ })
	tt := ui.NewTester(func() { pane.View() }, 520, 240)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}

	// 文件搜索模式下空格触发：合法语法从输入文本移到条件下标记，输入框清空。
	tt.Type("ext:pdf ")
	tt.Frame()
	if got := query.Peek(); got != "" {
		t.Fatalf("query after filter = %q", got)
	}
	if got := tt.TextInputState().Text; got != "" {
		t.Fatalf("input text after filter = %q", got)
	}
	if got := filters.Peek(); len(got) != 1 || got[0].Kind != files.FilterExt || got[0].Raw != "ext:pdf" {
		t.Fatalf("filters after ext:pdf = %+v", got)
	}
	if !tt.HasText("类型 PDF") {
		t.Fatalf("chip label missing: %v", tt.Texts())
	}

	// 未识别的词按普通关键词保留。
	tt.Type("report ")
	tt.Frame()
	if got := query.Peek(); got != "report " || len(filters.Peek()) != 1 {
		t.Fatalf("plain keyword: query=%q filters=%+v", got, filters.Peek())
	}

	// 点击标记的关闭按钮删除单个条件。
	tt.Type("size:>1mb ")
	tt.Frame()
	if got := filters.Peek(); len(got) != 2 {
		t.Fatalf("filters after size = %+v", got)
	}
	if err := tt.Click("类型 PDF 移除过滤条件"); err != nil {
		t.Fatalf("click filter remove: %v", err)
	}
	if got := filters.Peek(); len(got) != 1 || got[0].Kind != files.FilterSize {
		t.Fatalf("filters after click remove = %+v", got)
	}

	// 文件搜索模式下逐层 Esc：先清关键词并保留条件，再清条件，然后退出
	// 文件搜索回到主页，最后才是隐藏面板。
	tt.Type("abc")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if query.Peek() != "" || len(filters.Peek()) != 1 || page.Peek().Kind != launcher.PageFiles {
		t.Fatalf("first Esc: query=%q filters=%+v page=%+v", query.Peek(), filters.Peek(), page.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	if len(filters.Peek()) != 0 || page.Peek().Kind != launcher.PageFiles {
		t.Fatalf("second Esc: filters=%+v page=%+v", filters.Peek(), page.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	if page.Peek().Kind != launcher.PageHome || exits != 0 {
		t.Fatalf("third Esc: page=%+v exits=%d", page.Peek(), exits)
	}
	tt.Key(0, ui.KeyEscape)
	if exits != 1 {
		t.Fatalf("fourth Esc exits=%d", exits)
	}

	// 输入框为空时 Backspace 删除最后一个标记。
	page.Set(launcher.PageState{Kind: launcher.PageFiles})
	tt.Frame()
	tt.Type("ext:pdf ")
	tt.Frame()
	if len(filters.Peek()) != 1 {
		t.Fatalf("filters before Backspace = %+v", filters.Peek())
	}
	tt.Key(0, ui.KeyBackspace)
	if len(filters.Peek()) != 0 {
		t.Fatalf("filters after Backspace = %+v", filters.Peek())
	}
	if got := query.Peek(); got != "" {
		t.Fatalf("query after Backspace = %q", got)
	}

	// 非文件模式不解析语法，保持普通文本搜索。
	pane.Clear()
	page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()
	tt.Type("ext:pdf ")
	tt.Frame()
	if got := query.Peek(); got != "ext:pdf " || len(filters.Peek()) != 0 {
		t.Fatalf("home search should not parse filters: query=%q filters=%+v", got, filters.Peek())
	}
	pane.Clear()
	page.Set(launcher.PageState{Kind: launcher.PageApps})
	tt.Frame()
	tt.Type("ext:pdf ")
	tt.Frame()
	if got := query.Peek(); got != "ext:pdf " || len(filters.Peek()) != 0 {
		t.Fatalf("apps mode should not parse filters: query=%q filters=%+v", got, filters.Peek())
	}
}

func TestFilterButtonVisibilityBadgeAndToggle(t *testing.T) {
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
	filters := newTestFilters()
	filtersOpen := ui.NewSignal(false)
	engine := ui.NewSignal(launcher.DefaultSearchEngineId)
	engines := ui.NewSignalFunc(launcher.BuiltinSearchEngines(), launcher.SearchEnginesEqual)
	pane := NewInputPane(query, page, filters, filtersOpen, engine, engines, ui.NewSignal(false), ui.NewSignal(false), nil, nil, nil, nil, nil)
	tt := ui.NewTester(func() { pane.View() }, 520, 240)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()

	if _, ok := tt.Find("过滤设置"); ok {
		t.Fatalf("filter button shown on home: %v", tt.Texts())
	}
	page.Set(launcher.PageState{Kind: launcher.PageFiles})
	tt.Frame()
	if _, ok := tt.Find("过滤设置"); !ok {
		t.Fatalf("filter button missing in file search: %v", tt.Texts())
	}
	if err := tt.Click("过滤设置"); err != nil {
		t.Fatalf("click filter button: %v", err)
	}
	if !filtersOpen.Peek() {
		t.Fatal("filter panel not opened")
	}
	if err := tt.Click("过滤设置"); err != nil {
		t.Fatalf("click filter button again: %v", err)
	}
	if filtersOpen.Peek() {
		t.Fatal("filter panel not closed")
	}

	ext, _ := files.ParseFilterToken("ext:pdf")
	size, _ := files.ParseFilterToken("size:>1mb")
	filters.Set([]files.Filter{ext, size})
	tt.Frame()
	if !tt.HasText("2") {
		t.Fatalf("filter badge count missing: %v", tt.Texts())
	}

	// 文件搜索里输入 `>` 选择工具时暂时隐藏过滤按钮和条件标记。
	query.Set(">cal")
	tt.Frame()
	if _, ok := tt.Find("过滤设置"); ok {
		t.Fatal("filter button shown while selecting a tool in file search")
	}
	if tt.HasText("类型 PDF") {
		t.Fatalf("filter chips shown during tool query: %v", tt.Texts())
	}
	query.Set("")
	tt.Frame()
	if _, ok := tt.Find("过滤设置"); !ok {
		t.Fatal("filter button did not return after clearing tool query")
	}

	// 工具模式与其它非文件模式不显示过滤按钮。
	for _, state := range []launcher.PageState{
		{Kind: launcher.PageTools, Tool: launcher.ToolCalc},
		{Kind: launcher.PageApps},
		{Kind: launcher.PageHome},
		{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps},
	} {
		page.Set(state)
		tt.Frame()
		if _, ok := tt.Find("过滤设置"); ok {
			t.Fatalf("filter button shown on %+v", state)
		}
	}
}

func TestToolTriggerOnSpaceEnterToolMode(t *testing.T) {
	newPane := func(t *testing.T) (*ui.Signal[string], *ui.Signal[launcher.PageState], *ui.Signal[[]files.Filter], *ui.Signal[bool], *ui.Tester) {
		t.Helper()
		query := ui.NewSignal("")
		page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
		filters := newTestFilters()
		filtersOpen := ui.NewSignal(false)
		engine := ui.NewSignal(launcher.DefaultSearchEngineId)
		engines := ui.NewSignalFunc(launcher.BuiltinSearchEngines(), launcher.SearchEnginesEqual)
		pane := NewInputPane(query, page, filters, filtersOpen, engine, engines, ui.NewSignal(false), ui.NewSignal(false), nil, nil, nil, nil, nil)
		tt := ui.NewTester(func() { pane.View() }, 520, 240)
		t.Cleanup(tt.Close)
		tt.SetLocale("zh-Hans")
		tt.Frame()
		if err := tt.Focus("搜索"); err != nil {
			t.Fatal(err)
		}
		return query, page, filters, filtersOpen, tt
	}

	t.Run("enters calc tool", func(t *testing.T) {
		query, page, _, _, tt := newPane(t)
		tt.Type(">calc")
		tt.Frame()
		if _, ok := tt.Find("过滤设置"); ok {
			t.Fatal("filter button still shown for tool query")
		}
		tt.Type(" ")
		tt.Frame()
		if got := page.Peek(); got.Kind != launcher.PageTools || got.Tool != launcher.ToolCalc {
			t.Fatalf("page after tool trigger = %+v", got)
		}
		if got := query.Peek(); got != "" || tt.TextInputState().Text != "" {
			t.Fatalf("query after tool trigger = %q / %q", got, tt.TextInputState().Text)
		}
		if !tt.HasText(launcher.Tools()[0].Name) {
			t.Fatalf("tool chip name missing: %v", tt.Texts())
		}
		if !tt.HasExactText("|") {
			t.Fatalf("tool input separator missing: %v", tt.Texts())
		}
		if _, ok := tt.Find("过滤设置"); ok {
			t.Fatal("filter button shown in tool mode")
		}
	})

	t.Run("case insensitive and clears filters from file search", func(t *testing.T) {
		query, page, filters, filtersOpen, tt := newPane(t)
		ext, _ := files.ParseFilterToken("ext:pdf")
		filters.Set([]files.Filter{ext})
		filtersOpen.Set(true)
		page.Set(launcher.PageState{Kind: launcher.PageFiles})
		tt.Frame()
		tt.Type(">UUID ")
		tt.Frame()
		if got := page.Peek(); got.Kind != launcher.PageTools || got.Tool != launcher.ToolUUID {
			t.Fatalf("page after uppercase trigger = %+v", got)
		}
		if query.Peek() != "" || len(filters.Peek()) != 0 || filtersOpen.Peek() {
			t.Fatalf("entry state: query=%q filters=%+v open=%v", query.Peek(), filters.Peek(), filtersOpen.Peek())
		}
	})

	t.Run("unknown token stays plain search", func(t *testing.T) {
		query, page, _, _, tt := newPane(t)
		tt.Type(">unknown ")
		tt.Frame()
		if got := page.Peek(); got.Kind != launcher.PageHome {
			t.Fatalf("unknown token changed page: %+v", got)
		}
		if got := query.Peek(); got != ">unknown " {
			t.Fatalf("unknown token query = %q", got)
		}
	})
}

func TestBase64ModeToggleInInputBar(t *testing.T) {
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
	engine := ui.NewSignal(launcher.DefaultSearchEngineId)
	engines := ui.NewSignalFunc(launcher.BuiltinSearchEngines(), launcher.SearchEnginesEqual)
	pane := NewInputPane(query, page, newTestFilters(), ui.NewSignal(false), engine, engines, ui.NewSignal(false), ui.NewSignal(false), nil, nil, nil, nil, nil)
	tt := ui.NewTester(func() { pane.View() }, 560, 240)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}

	tt.Type(">b64 ")
	tt.Frame()
	if got := page.Peek(); got.Kind != launcher.PageTools || got.Tool != launcher.ToolBase64 {
		t.Fatalf("page after b64 trigger = %+v", got)
	}
	if _, ok := tt.Find("编码"); !ok {
		t.Fatalf("encode option missing: %v", tt.Texts())
	}
	if _, ok := tt.Find("解码"); !ok {
		t.Fatalf("decode option missing: %v", tt.Texts())
	}
	if _, ok := tt.Find("过滤设置"); ok {
		t.Fatal("filter button shown in base64 tool mode")
	}

	tt.Type("aGVsbG8=")
	tt.Frame()
	if err := tt.Click("解码"); err != nil {
		t.Fatalf("click decode: %v", err)
	}
	if got := page.Peek(); got.ToolMode != launcher.ToolModeDecode || got.Tool != launcher.ToolBase64 {
		t.Fatalf("page after decode click = %+v", got)
	}
	if got := query.Peek(); got != "aGVsbG8=" {
		t.Fatalf("query after mode switch = %q", got)
	}
	if !tt.Focused("搜索") {
		t.Fatal("search input lost focus after mode switch")
	}

	if err := tt.Click("编码"); err != nil {
		t.Fatalf("click encode: %v", err)
	}
	if got := page.Peek(); got.ToolMode != launcher.ToolModeEncode {
		t.Fatalf("page after encode click = %+v", got)
	}

	// 其它工具不显示 Base64 模式切换控件。
	page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolCalc})
	tt.Frame()
	if _, ok := tt.Find("解码"); ok {
		t.Fatalf("base64 mode toggle shown for calc: %v", tt.Texts())
	}
}

func TestClear(t *testing.T) {
	query := ui.NewSignal("")
	page := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
	engine := ui.NewSignal(launcher.DefaultSearchEngineId)
	engines := ui.NewSignalFunc(launcher.BuiltinSearchEngines(), launcher.SearchEnginesEqual)
	pane := NewInputPane(query, page, newTestFilters(), ui.NewSignal(false), engine, engines, ui.NewSignal(false), ui.NewSignal(false), nil, nil, nil, nil, nil)
	tt := ui.NewTester(func() { pane.View() }, 480, 240)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("wx")
	tt.SetWindowHidden(true)
	pane.Clear()
	tt.SetWindowHidden(false)
	tt.Frame()
	if query.Peek() != "" || tt.TextInputState().Text != "" {
		t.Fatalf("after clear: query=%q text=%q", query.Peek(), tt.TextInputState().Text)
	}
}
