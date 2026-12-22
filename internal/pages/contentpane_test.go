package pages

import (
	"slices"
	"testing"

	"koi/internal/files"
	"koi/internal/launcher"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type paneHarness struct {
	query        *ui.Signal[string]
	page         *ui.Signal[launcher.PageState]
	filters      *ui.Signal[[]files.Filter]
	filtersOpen  *ui.Signal[bool]
	layout       *ui.Signal[launcher.HomeLayout]
	actions      *ui.Signal[[]launcher.ContentItem]
	results      *ui.Signal[[]launcher.ContentItem]
	mixedApps    *ui.Signal[[]launcher.ContentItem]
	mixedFiles   *ui.Signal[[]launcher.ContentItem]
	mixedWindows *ui.Signal[[]launcher.ContentItem]
	selected     *ui.Signal[launcher.ItemId]
	inputPane    *InputPane
	contentPane  *ContentPane
	tt           *ui.Tester

	activated []launcher.ItemId
	reorders  [][]int
	sections  []launcher.SearchSection
	exits     int

	appSel    launcher.ItemId
	fileSel   launcher.ItemId
	windowSel launcher.ItemId
}

var homeTestNames = []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon", "Zeta", "Eta", "Theta"}

func homeTestItems() []launcher.ContentItem {
	items := make([]launcher.ContentItem, len(homeTestNames))
	for i, name := range homeTestNames {
		items[i] = launcher.ContentItem{
			Id:   launcher.ItemId("action:test-" + name),
			Name: name,
			Size: -1,
		}
	}
	return items
}

func mixedTestItems(prefix string, names ...string) []launcher.ContentItem {
	items := make([]launcher.ContentItem, len(names))
	for i, name := range names {
		items[i] = launcher.ContentItem{
			Id:   launcher.ItemId(prefix + ":" + name),
			Name: name,
			Size: -1,
		}
	}
	return items
}

func newPaneHarness(t *testing.T, layout launcher.HomeLayout, setup ...func(*ui.Theme)) *paneHarness {
	t.Helper()
	h := &paneHarness{
		query: ui.NewSignal(""),
		page:  ui.NewSignal(launcher.PageState{Kind: launcher.PageHome}),
		filters: ui.NewSignalFunc([]files.Filter(nil), func(a, b []files.Filter) bool {
			return slices.EqualFunc(a, b, files.Filter.Equal)
		}),
		filtersOpen:  ui.NewSignal(false),
		layout:       ui.NewSignal(layout),
		actions:      ui.NewSignalFunc(homeTestItems(), nil),
		results:      ui.NewSignalFunc([]launcher.ContentItem(nil), nil),
		mixedApps:    ui.NewSignalFunc([]launcher.ContentItem(nil), nil),
		mixedFiles:   ui.NewSignalFunc([]launcher.ContentItem(nil), nil),
		mixedWindows: ui.NewSignalFunc([]launcher.ContentItem(nil), nil),
		selected:     ui.NewSignal(launcher.ItemId("")),
	}
	engine := ui.NewSignal(launcher.DefaultSearchEngineId)
	engines := ui.NewSignalFunc(launcher.BuiltinSearchEngines(), launcher.SearchEnginesEqual)
	filesHasMore := ui.NewSignal(false)
	adding := ui.NewSignal(false)
	addingBookmark := ui.NewSignal(false)
	refocus := func() {
		if h.inputPane != nil {
			h.inputPane.Focus()
		}
	}
	h.inputPane = NewInputPane(
		h.query, h.page, h.filters, h.filtersOpen, engine, engines, adding, addingBookmark,
		nil, nil, nil,
		func() {
			if h.contentPane != nil {
				h.contentPane.ActivateSelected()
			}
		},
		func() { h.exits++ },
	)
	h.contentPane = NewContentPane(ContentPaneOptions{
		Query:          h.query,
		PageState:      h.page,
		Filters:        h.filters,
		FiltersOpen:    h.filtersOpen,
		HomeLayout:     h.layout,
		SearchEngine:   engine,
		Engines:        engines,
		Actions:        h.actions,
		Results:        h.results,
		MixedApps:      h.mixedApps,
		MixedFiles:     h.mixedFiles,
		MixedWindows:   h.mixedWindows,
		Selected:       h.selected,
		Loading:        ui.NewSignal(false),
		FilesLoading:   ui.NewSignal(false),
		FilesError:     ui.NewSignal(""),
		FilesHasMore:   filesHasMore,
		Adding:         adding,
		AddingBookmark: addingBookmark,
		Activate: func(item launcher.ContentItem) {
			h.activated = append(h.activated, item.Id)
			refocus()
		},
		Refocus: refocus,
		ReorderActions: func(rows []int, to int) {
			move := append(slices.Clone(rows), to)
			h.reorders = append(h.reorders, move)
			h.actions.Set(ui.MoveItems(h.actions.Peek(), rows, to))
		},
		SelectMixedSection: func(section launcher.SearchSection) {
			page := h.page.Peek()
			if page.Kind != launcher.PageHomeSearch || page.Section == section {
				return
			}
			switch page.Section {
			case launcher.SectionApps:
				h.appSel = h.selected.Peek()
			case launcher.SectionFiles:
				h.fileSel = h.selected.Peek()
			case launcher.SectionWindows:
				h.windowSel = h.selected.Peek()
			}
			page.Section = section
			h.page.Set(page)
			switch section {
			case launcher.SectionFiles:
				h.selected.Set(h.fileSel)
			case launcher.SectionWindows:
				h.selected.Set(h.windowSel)
			default:
				h.selected.Set(h.appSel)
			}
			h.sections = append(h.sections, section)
		},
	})
	h.tt = ui.NewTester(func() {
		if len(setup) > 0 {
			c := ui.Current()
			th := *c.Theme()
			for _, fn := range setup {
				fn(&th)
			}
			c.SetTheme(&th)
		}
		ui.Column().
			Style(style.Width(style.Fill), style.Height(style.Fill)).
			Children(func() {
				h.inputPane.View()
				h.contentPane.View()
			})
	}, 640, 420)
	t.Cleanup(h.tt.Close)
	h.tt.SetLocale("zh-Hans")
	h.tt.Frame()
	return h
}

func TestHomeGridFocusNavigationAndReorder(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutGrid)
	tt := h.tt
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := h.selected.Peek(); got != launcher.ItemId("action:test-Alpha") {
		t.Fatalf("initial selected = %q", got)
	}

	// 输入框聚焦时 ↑ 不响应。
	tt.Key(0, ui.KeyUp)
	if !tt.Focused("搜索") || h.selected.Peek() != "action:test-Alpha" {
		t.Fatalf("input ↑: focused=%v selected=%q", tt.Focused("搜索"), h.selected.Peek())
	}

	// ↓ 进入网格，方向键四向选择。
	tt.Key(0, ui.KeyDown)
	if tt.Focused("搜索") {
		t.Fatal("↓ did not move focus into the grid")
	}
	// 网格必须占满输入框与工具栏之间的剩余空间，而不是只包住两行内容。
	if bounds := h.contentPane.grid.Bounds(); bounds.W < 600 || bounds.H < 300 {
		t.Fatalf("grid bounds = %+v, want full content area", bounds)
	}
	tt.Key(0, ui.KeyRight)
	if got := h.selected.Peek(); got != "action:test-Beta" {
		t.Fatalf("grid Right selected %q", got)
	}

	// 网格内 Esc 回到输入框，不退出，选中项保留。
	tt.Key(0, ui.KeyEscape)
	if !tt.Focused("搜索") || h.exits != 0 {
		t.Fatalf("grid Esc: focused=%v exits=%d", tt.Focused("搜索"), h.exits)
	}
	if got := h.selected.Peek(); got != "action:test-Beta" {
		t.Fatalf("grid Esc changed selection to %q", got)
	}

	// 第一行按 ↑ 回到输入框。
	h.selected.Set("action:test-Gamma")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if tt.Focused("搜索") {
		t.Fatal("second ↓ did not enter the grid")
	}
	tt.Key(0, ui.KeyUp)
	if !tt.Focused("搜索") {
		t.Fatal("first row ↑ did not return to input")
	}
	if got := h.selected.Peek(); got != "action:test-Gamma" {
		t.Fatalf("first row ↑ changed selection to %q", got)
	}

	// 第二行按 ↑ 仍在网格内移动。
	cols := h.contentPane.homeGridColumns()
	if cols < 2 || cols >= len(h.actions.Peek()) {
		t.Fatalf("unexpected grid columns %d", cols)
	}
	h.selected.Set(h.actions.Peek()[cols].Id)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyUp)
	if tt.Focused("搜索") {
		t.Fatal("second row ↑ left the grid")
	}
	if got := h.selected.Peek(); got != h.actions.Peek()[0].Id {
		t.Fatalf("second row ↑ selected %q, want first item", got)
	}
	tt.Key(0, ui.KeyUp)
	if !tt.Focused("搜索") {
		t.Fatal("first row ↑ after moving up did not return to input")
	}

	// 单击网格项立即激活。
	h.activated = nil
	if err := tt.Click("Gamma"); err != nil {
		t.Fatal(err)
	}
	if len(h.activated) != 1 || h.activated[0] != "action:test-Gamma" {
		t.Fatalf("grid click activated %v", h.activated)
	}

	// 拖拽重排所有项，且拖拽不误触发单击启动。
	h.activated = nil
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	gamma, ok := tt.Find("Gamma")
	if !ok {
		t.Fatal("no Gamma cell")
	}
	before := len(h.reorders)
	tt.Drag(alpha.Center(), ui.Point{X: gamma.Center().X + 20, Y: gamma.Center().Y})
	if len(h.reorders) != before+1 {
		t.Fatalf("grid drag did not reorder: %v", h.reorders)
	}
	if h.actions.Peek()[0].Id == "action:test-Alpha" {
		t.Fatalf("Alpha stayed first after drag: %v", h.actions.Peek())
	}
	if len(h.activated) != 0 {
		t.Fatalf("drag activated %v", h.activated)
	}
}

func TestHomeGridLastRowAlignment(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutGrid)
	h.tt.Resize(775, 652)
	names := []string{
		"QQ", "微信", "钉钉", "Clash Verge", "Pebrel",
		"搜索文件", "搜索应用", "搜索网页", "搜索剪贴板", "控制面板",
		"任务管理器", "Windows 设置", "添加书签",
	}
	items := make([]launcher.ContentItem, len(names))
	for i, name := range names {
		items[i] = launcher.ContentItem{
			Id:   launcher.ItemId("action:test-" + string(rune('A'+i))),
			Name: name,
			Size: -1,
		}
	}
	h.actions.Set(items)
	h.tt.Frame()
	cols := h.contentPane.homeGridColumns()
	if cols != 5 {
		t.Fatalf("columns = %d, want 5", cols)
	}
	centers := make([]float32, len(items))
	for i, item := range items {
		rect, ok := h.tt.Find(item.Name)
		if !ok {
			t.Fatalf("item %q not found", item.Name)
		}
		centers[i] = rect.X + rect.W/2
	}
	rows := (len(items) + cols - 1) / cols
	for row := range rows {
		for col := range cols {
			i := row*cols + col
			if i >= len(items) {
				continue
			}
			want := centers[col]
			if diff := centers[i] - want; diff < -1 || diff > 1 {
				t.Fatalf("row %d col %d center = %.1f, row 0 = %.1f (diff %.1f); all=%v", row, col, centers[i], want, diff, centers)
			}
		}
	}
}

func TestContentPaneDisablesFocusRing(t *testing.T) {
	// 把主题的焦点环颜色改成纯红，方便检查内容区列表/网格是否还画环。
	redRing := func(th *ui.Theme) {
		th.Focus = style.RGB(255, 0, 0)
	}
	h := newPaneHarness(t, launcher.HomeLayoutGrid, redRing)
	tt := h.tt
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()

	hasRed := func(bounds ui.Rect) bool {
		img := tt.Image()
		x := int(bounds.X + bounds.W/2)
		for dy := int(bounds.Y) - 3; dy < int(bounds.Y); dy++ {
			if dy < 0 {
				continue
			}
			p := img.RGBAAt(x, dy)
			if p.R > 200 && p.G < 80 && p.B < 80 {
				return true
			}
		}
		return false
	}
	if hasRed(h.contentPane.grid.Bounds()) {
		t.Fatal("grid still draws a focus ring")
	}

	// 列表模式同样关闭了焦点环。
	h.layout.Set(launcher.HomeLayoutList)
	tt.Frame()
	h.contentPane.list.Focus()
	tt.Frame()
	if hasRed(h.contentPane.list.Bounds()) {
		t.Fatal("list still draws a focus ring")
	}
}

func TestHomeListKeepsOldKeysAndSupportsReorder(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := h.selected.Peek(); got != "action:test-Alpha" {
		t.Fatalf("initial selected = %q", got)
	}

	// 列表模式保持旧交互：输入框聚焦时 ↑/↓ 移动列表选中项。
	tt.Key(0, ui.KeyUp)
	if got := h.selected.Peek(); got != "action:test-Theta" || !tt.Focused("搜索") {
		t.Fatalf("list ↑: selected=%q focused=%v", got, tt.Focused("搜索"))
	}
	tt.Key(0, ui.KeyDown)
	if got := h.selected.Peek(); got != "action:test-Alpha" || !tt.Focused("搜索") {
		t.Fatalf("list ↓: selected=%q focused=%v", got, tt.Focused("搜索"))
	}

	// 单击列表项立即激活。
	h.activated = nil
	if err := tt.Click("Beta"); err != nil {
		t.Fatal(err)
	}
	if len(h.activated) != 1 || h.activated[0] != "action:test-Beta" {
		t.Fatalf("list click activated %v", h.activated)
	}

	// 列表拖拽重排所有项。
	h.activated = nil
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	delta, ok := tt.Find("Delta")
	if !ok {
		t.Fatal("no Delta row")
	}
	before := len(h.reorders)
	tt.Drag(alpha.Center(), ui.Point{X: delta.Center().X, Y: delta.Center().Y + 12})
	if len(h.reorders) != before+1 {
		t.Fatalf("list drag did not reorder: %v", h.reorders)
	}
	if h.actions.Peek()[0].Id == "action:test-Alpha" {
		t.Fatalf("Alpha stayed first after list drag: %v", h.actions.Peek())
	}
	if len(h.activated) != 0 {
		t.Fatalf("list drag activated %v", h.activated)
	}
}

func TestHomeLayoutSwitchRebuildsRootView(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	if h.contentPane.list == nil || h.contentPane.grid != nil {
		t.Fatalf("list layout built list=%v grid=%v", h.contentPane.list, h.contentPane.grid)
	}
	h.layout.Set(launcher.HomeLayoutGrid)
	tt.Frame()
	if h.contentPane.grid == nil || h.contentPane.list != nil {
		t.Fatalf("grid layout built list=%v grid=%v", h.contentPane.list, h.contentPane.grid)
	}
	// 网格模式仍显示相同的全部主页项。
	if !tt.HasText("Alpha") || !tt.HasText("Theta") {
		t.Fatalf("grid layout missing home items: %v", tt.Texts())
	}
	h.layout.Set(launcher.HomeLayoutList)
	tt.Frame()
	if h.contentPane.list == nil || h.contentPane.grid != nil {
		t.Fatalf("switch back to list built list=%v grid=%v", h.contentPane.list, h.contentPane.grid)
	}
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("signals read outside bindings: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("static effects: %v", got)
	}
}

func TestMixedSearchTabCyclesThroughWindows(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	h.query.Set("x")
	h.mixedApps.Set(mixedTestItems("app", "AppOne"))
	h.mixedFiles.Set(mixedTestItems("file", "FileOne"))
	h.mixedWindows.Set(mixedTestItems("window", "WinOne", "WinTwo"))
	h.selected.Set("")
	h.page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()
	if !tt.HasText("窗口 (2)") {
		t.Fatalf("windows tab missing: %v", tt.Texts())
	}

	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	// 正序循环：应用 → 文件 → 窗口 → 应用。
	tt.Key(0, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionFiles {
		t.Fatalf("Tab 1 gave %+v", h.page.Peek())
	}
	tt.Key(0, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionWindows {
		t.Fatalf("Tab 2 gave %+v", h.page.Peek())
	}
	if !tt.HasText("WinOne") || !tt.HasText("WinTwo") || tt.HasText("FileOne") {
		t.Fatalf("windows section shows wrong items: %v", tt.Texts())
	}
	if got := h.selected.Peek(); got != "window:WinOne" {
		t.Fatalf("window initial selected = %q", got)
	}
	tt.Key(0, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionApps {
		t.Fatalf("Tab 3 gave %+v", h.page.Peek())
	}
	// 反序循环：应用 → 窗口 → 文件 → 应用。
	tt.Key(ui.Shift, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionWindows {
		t.Fatalf("Shift+Tab 1 gave %+v", h.page.Peek())
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionFiles {
		t.Fatalf("Shift+Tab 2 gave %+v", h.page.Peek())
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionApps {
		t.Fatalf("Shift+Tab 3 gave %+v", h.page.Peek())
	}
	if !tt.Focused("搜索") {
		t.Fatal("Tab cycle moved focus out of the input")
	}
}

func TestFilterSettingsPanelAddsAndValidatesFilters(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	h.page.Set(launcher.PageState{Kind: launcher.PageFiles})
	h.filtersOpen.Set(true)
	tt.Frame()
	if !tt.Focused("过滤值") {
		t.Fatal("filter input did not autofocus")
	}
	if !tt.HasText("过滤设置") || !tt.HasText("按扩展名过滤，例如 ext:pdf,docx") {
		t.Fatalf("filter panel missing: %v", tt.Texts())
	}

	// 默认类型：输入值并点击添加生成 ext: 条件。
	if err := tt.Focus("过滤值"); err != nil {
		t.Fatalf("focus filter input: %v", err)
	}
	tt.Type("pdf")
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("click add: %v", err)
	}
	tt.Frame()
	got := h.filters.Peek()
	if len(got) != 1 || got[0].Kind != files.FilterExt || got[0].Raw != "ext:pdf" {
		t.Fatalf("filters after ext add = %+v", got)
	}
	if !tt.Focused("过滤值") {
		t.Fatal("filter input lost focus after clicking add")
	}

	// 切换类别为大小，添加 size 条件。
	if err := tt.Click("大小"); err != nil {
		t.Fatalf("click size kind: %v", err)
	}
	if err := tt.Focus("过滤值"); err != nil {
		t.Fatalf("focus filter input: %v", err)
	}
	tt.Type(">1mb")
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("click add size: %v", err)
	}
	tt.Frame()
	got = h.filters.Peek()
	if len(got) != 2 || got[1].Kind != files.FilterSize || got[1].Raw != "size:>1mb" {
		t.Fatalf("filters after size add = %+v", got)
	}

	// 非法值显示错误且不修改条件；允许直接粘贴原始语法。
	if err := tt.Focus("过滤值"); err != nil {
		t.Fatalf("focus filter input: %v", err)
	}
	tt.Type("abc")
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("click add invalid: %v", err)
	}
	tt.Frame()
	if !tt.HasText("无法识别的过滤条件，请检查格式") || len(h.filters.Peek()) != 2 {
		t.Fatalf("invalid filter result: filters=%+v texts=%v", h.filters.Peek(), tt.Texts())
	}
	if err := tt.Focus("过滤值"); err != nil {
		t.Fatalf("refocus filter input: %v", err)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Type("ext:md")
	tt.Frame()
	if err := tt.Click("添加"); err != nil {
		t.Fatalf("click add pasted syntax: %v", err)
	}
	tt.Frame()
	got = h.filters.Peek()
	if len(got) != 3 || got[2].Kind != files.FilterExt || got[2].Raw != "ext:md" {
		t.Fatalf("filters after pasted syntax = %+v", got)
	}

	// 清空条件按钮清空全部条件。
	if err := tt.Click("清空条件"); err != nil {
		t.Fatalf("click clear filters: %v", err)
	}
	tt.Frame()
	if len(h.filters.Peek()) != 0 {
		t.Fatalf("filters after clear = %+v", h.filters.Peek())
	}

	// 进入工具模式后过滤面板不显示。
	h.page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolCalc})
	tt.Frame()
	if _, ok := tt.Find("过滤设置"); ok {
		t.Fatalf("filter panel shown in tool mode: %v", tt.Texts())
	}
}

func TestFilterSettingsEnterSubmitAndEscapeOrder(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	h.page.Set(launcher.PageState{Kind: launcher.PageFiles})
	h.filtersOpen.Set(true)
	tt.Frame()
	if err := tt.Focus("过滤值"); err != nil {
		t.Fatalf("focus filter input: %v", err)
	}
	tt.Type("pdf")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := h.filters.Peek(); len(got) != 1 || got[0].Raw != "ext:pdf" {
		t.Fatalf("filters after enter submit = %+v", got)
	}
	if !tt.Focused("过滤值") {
		t.Fatal("filter input lost focus after enter submit")
	}

	// 查询为空时：第一次 Esc 清空过滤条件，第二次 Esc 退出文件搜索回主页，
	// 第三次 Esc 在主页隐藏面板。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(h.filters.Peek()) != 0 || h.page.Peek().Kind != launcher.PageFiles || h.exits != 0 {
		t.Fatalf("first Esc: filters=%+v page=%+v exits=%d", h.filters.Peek(), h.page.Peek(), h.exits)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if h.page.Peek().Kind != launcher.PageHome || h.exits != 0 {
		t.Fatalf("second Esc: page=%+v exits=%d", h.page.Peek(), h.exits)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if h.exits != 1 {
		t.Fatalf("third Esc exits = %d", h.exits)
	}
}

func TestFilterSettingsPanelHiddenInOtherModes(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	h.filtersOpen.Set(true)
	h.results.Set(mixedTestItems("app", "Alpha"))
	h.page.Set(launcher.PageState{Kind: launcher.PageApps})
	h.tt.Frame()
	if _, ok := h.tt.Find("过滤设置"); ok {
		t.Fatal("filter panel shown on apps mode")
	}
	if !h.tt.HasText("Alpha") {
		t.Fatalf("apps results missing: %v", h.tt.Texts())
	}
	for _, state := range []launcher.PageState{
		{Kind: launcher.PageHome},
		{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps},
		{Kind: launcher.PageWindows},
		{Kind: launcher.PageTools, Tool: launcher.ToolCalc},
	} {
		h.page.Set(state)
		h.tt.Frame()
		if _, ok := h.tt.Find("过滤设置"); ok {
			t.Fatalf("filter panel shown on %+v", state)
		}
	}
}

func TestToolModeUsesToolLayoutAndRowHeight(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	h.page.Set(launcher.PageState{Kind: launcher.PageTools})
	tt.Frame()
	if _, ok := tt.Find("过滤设置"); ok {
		t.Fatal("filter button shown on tools page")
	}
	// 进入具体工具后空参数显示对应工具提示，并隐藏文件预览分栏。
	h.page.Set(launcher.PageState{Kind: launcher.PageTools, Tool: launcher.ToolCalc})
	tt.Frame()
	if !tt.HasText(launcher.ToolHint(launcher.ToolCalc)) {
		t.Fatalf("calc empty state hint missing: %v", tt.Texts())
	}
}

func TestMixedToolQueryHidesTabs(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	h.query.Set(">ca")
	h.mixedApps.Set(launcher.ToolChoices("ca"))
	h.filtersOpen.Set(true)
	h.page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()
	if tt.HasText("应用 (") || tt.HasText("文件 (0)") {
		t.Fatalf("mixed tabs shown during tool query: %v", tt.Texts())
	}
	if _, ok := tt.Find("过滤值"); ok {
		t.Fatal("filter panel shown during tool query")
	}
	if !tt.HasText(launcher.Tools()[0].Name) {
		t.Fatalf("tool choices not shown: %v", tt.Texts())
	}
}

func TestMixedSearchTabsAndSingleList(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutGrid)
	tt := h.tt
	h.query.Set("x")
	h.mixedApps.Set(mixedTestItems("app", "AppOne", "AppTwo"))
	h.mixedFiles.Set(mixedTestItems("file", "FileOne", "FileTwo"))
	h.selected.Set("")
	h.page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()

	// 搜索结果始终用列表，即使主页配置为网格；顶部有类别与数量。
	if !tt.HasText("应用 (2)") || !tt.HasText("文件 (2)") {
		t.Fatalf("mixed tabs missing: %v", tt.Texts())
	}
	if !tt.HasText("AppOne") || tt.HasText("FileOne") {
		t.Fatalf("mixed app list shows wrong items: %v", tt.Texts())
	}
	if got := h.selected.Peek(); got != "app:AppOne" {
		t.Fatalf("mixed initial selected = %q", got)
	}

	// 焦点保持在输入框；↑/↓ 仍移动当前类别列表选中项。
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	if got := h.selected.Peek(); got != "app:AppTwo" || !tt.Focused("搜索") {
		t.Fatalf("mixed ↓: selected=%q focused=%v", got, tt.Focused("搜索"))
	}

	// Tab 切换当前搜索结果到文件，Shift+Tab 切回。
	tt.Key(0, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionFiles {
		t.Fatalf("Tab did not switch to files: %+v", h.page.Peek())
	}
	if !tt.HasText("FileOne") || tt.HasText("AppTwo") {
		t.Fatalf("files section shows wrong items: %v", tt.Texts())
	}
	if !tt.Focused("搜索") {
		t.Fatal("Tab moved focus out of the input")
	}
	tt.Key(0, ui.KeyDown)
	if got := h.selected.Peek(); got != "file:FileTwo" {
		t.Fatalf("files ↓ selected %q", got)
	}
	tt.Key(ui.Shift, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionApps {
		t.Fatalf("Shift+Tab did not switch to apps: %+v", h.page.Peek())
	}
	// 记住每个类别各自的选中项。
	if got := h.selected.Peek(); got != "app:AppTwo" {
		t.Fatalf("apps selection not restored: %q", got)
	}
	if !slices.Equal(h.sections, []launcher.SearchSection{launcher.SectionFiles, launcher.SectionApps}) {
		t.Fatalf("sections switched: %v", h.sections)
	}

	// 点击类别标签也能切换，并保持输入框焦点。
	if err := tt.Click("文件"); err != nil {
		t.Fatal(err)
	}
	if h.page.Peek().Section != launcher.SectionFiles {
		t.Fatalf("clicking files tab gave %+v", h.page.Peek())
	}
	if !tt.Focused("搜索") {
		t.Fatal("clicking tab did not return focus to input")
	}

	// 离开混合搜索结果后 Tab 恢复默认焦点导航，不再触发类别切换。
	h.page.Set(launcher.PageState{Kind: launcher.PageHome})
	tt.Frame()
	before := len(h.sections)
	tt.Key(0, ui.KeyTab)
	if len(h.sections) != before {
		t.Fatalf("Tab still switched mixed sections outside mixed search: %v", h.sections)
	}
}

func TestFiltersDoNotAffectHomeSearch(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	filter, ok := files.ParseFilterToken("ext:pdf")
	if !ok {
		t.Fatal("ext:pdf should parse")
	}
	h.query.Set("x")
	h.filters.Set([]files.Filter{filter})
	h.mixedApps.Set(mixedTestItems("app", "AppOne"))
	h.mixedFiles.Set(mixedTestItems("file", "FileOne"))
	h.mixedWindows.Set(mixedTestItems("window", "WinOne"))
	h.selected.Set("")
	h.page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()

	// 主页混合搜索始终显示三个类别，过滤条件只作用于文件搜索模式。
	if !tt.HasText("应用 (1)") || !tt.HasText("文件 (1)") || !tt.HasText("窗口 (1)") {
		t.Fatalf("mixed tabs affected by filters: %v", tt.Texts())
	}
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionFiles {
		t.Fatalf("Tab with filters gave %+v", h.page.Peek())
	}
	tt.Key(0, ui.KeyTab)
	if h.page.Peek().Section != launcher.SectionWindows {
		t.Fatalf("second Tab with filters gave %+v", h.page.Peek())
	}
}

func TestMixedSearchEmptyStateShowsTabs(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	h.query.Set("x")
	h.page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()
	if !tt.HasText("应用 (0)") || !tt.HasText("文件 (0)") || !tt.HasText("窗口 (0)") {
		t.Fatalf("empty mixed search missing tabs: %v", tt.Texts())
	}
	if !tt.HasText("没有结果") {
		t.Fatalf("empty mixed search missing empty state: %v", tt.Texts())
	}
	// Esc 清空查询并回到主页根页面。
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if got := h.query.Peek(); got != "" || h.page.Peek().Kind != launcher.PageHome {
		t.Fatalf("mixed Esc: query=%q page=%+v", got, h.page.Peek())
	}
}
