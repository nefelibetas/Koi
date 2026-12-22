// Package app 负责把启动器的窗口、托盘和界面组装在一起。
package app

import (
	"fmt"
	"log"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"koi/internal/apps"
	"koi/internal/bookmarks"
	"koi/internal/clipboard"
	"koi/internal/components"
	"koi/internal/design"
	"koi/internal/files"
	"koi/internal/icons"
	"koi/internal/launcher"
	"koi/internal/pages"
	"koi/internal/shell"
	"koi/internal/usage"
	"koi/internal/windows"
	"koi/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const defaultShortcut = "Alt+Space"

const (
	designWidth, designHeight    = 960, 540
	panelWidthShare              = 38
	minPanelWidth, maxPanelWidth = 560, 900
	trayClickGrace               = 300 * time.Millisecond
)

// Launcher 持有启动器的窗口、托盘、共享信号和两个页面。
type Launcher struct {
	inputPane       *pages.InputPane
	contentPane     *pages.ContentPane
	utilityPane     *pages.UtilityPane
	addEngineForm   *pages.AddEngineForm
	addBookmarkForm *pages.AddBookmarkForm
	// 共享页面状态与查询。
	//
	// PageHome 是主页根页面（Query 恒为空），按 HomeLayout 显示网格或列表；
	// PageHomeSearch 是主页混合搜索结果（应用 + 文件）；其余显式模式沿用
	// 原有行为。查询由输入框绑定，页面切换由 watchPageTransitions 维护。
	Query     *ui.Signal[string]
	PageState *ui.Signal[launcher.PageState]
	// Filters 是搜索语法识别出的文件过滤条件；只对主页混合搜索和文件
	// 搜索生效，界面在搜索栏下方显示转化后的条件标记。
	Filters *ui.Signal[[]files.Filter]
	// FiltersOpen 控制内容区顶部过滤设置面板的展开状态。
	FiltersOpen *ui.Signal[bool]
	HomeLayout  *ui.Signal[launcher.HomeLayout]
	// 主页根页面的项目：全部显式搜索模式、添加书签、固定到主页的书签，
	// 以及 Windows 上的系统动作；顺序由 settings.json 的 homeOrder 保存。
	Actions *ui.Signal[[]launcher.ContentItem]
	// 显式模式的搜索结果
	Results *ui.Signal[[]launcher.ContentItem]
	// 主页混合搜索的三类结果
	MixedApps    *ui.Signal[[]launcher.ContentItem]
	MixedFiles   *ui.Signal[[]launcher.ContentItem]
	MixedWindows *ui.Signal[[]launcher.ContentItem]
	// 主页混合搜索每类结果的选中记忆，只由主线程读写。
	mixedAppSelection    launcher.ItemId
	mixedFileSelection   launcher.ItemId
	mixedWindowSelection launcher.ItemId
	// 已安装应用目录：列表、搜索和图标缓存
	Apps *apps.Catalog
	// 文件索引：全盘 NTFS 文件名与元数据
	Files *files.Catalog
	// Bookmarks 是主页固定的应用书签。
	Bookmarks *bookmarks.Store
	// Usage 记录应用和文件的打开次数与最近使用时间，用于结果排序。
	Usage *usage.Store
	// usageAppRanks 与 usageFileRanks 是 usageRanks 复用的临时快照，只在
	// 主线程读写。
	usageAppRanks  map[launcher.ItemId]int64
	usageFileRanks []files.RankedPath
	// fileLimit 是当前文件搜索加载到第几条，每次增加 files.PageSize。
	fileLimit *ui.Signal[int]
	// fileHasMore 表示文件搜索结果还有下一页。
	fileHasMore *ui.Signal[bool]
	// 当前显示器缩放，用于计算图标像素尺寸
	iconScale float64
	// 网页搜索使用的搜索引擎 Id
	SearchEngine *ui.Signal[string]
	// 内置和自定义搜索引擎
	Engines *ui.Signal[[]launcher.SearchEngine]
	// RefreshingIcons 表示设置页正在手动刷新全部引擎图标。
	RefreshingIcons *ui.Signal[bool]
	// 引擎图标抓取的序号和最新任务表，用于丢弃过期结果；由主线程和后台
	// goroutine 共用。
	iconFetchMu     sync.Mutex
	iconFetchSeq    uint64
	iconFetchLatest map[string]uint64
	// 是否正在显示添加搜索引擎表单
	AddingEngine *ui.Signal[bool]
	// 是否正在显示添加书签表单
	AddingBookmark *ui.Signal[bool]
	// 剪贴板历史默认只保存在内存中，最新的条目在切片最前面；打开设置开关后
	// 由 clipboardPersist 加密保存到磁盘。
	Clipboard *clipboard.History
	// ClipboardEntries 是 Clipboard 的界面镜像信号，供内容区过滤和预览。
	ClipboardEntries *ui.Signal[[]clipboard.Entry]
	// ClipboardPersistence 是剪贴板历史加密持久化开关。
	ClipboardPersistence *ui.Signal[bool]
	// clipboardPersist 负责按开关状态把剪贴板历史加密写盘。
	clipboardPersist *clipboardPersister
	// 剪贴板快照按变化顺序排队，由后台 goroutine 转换后回到主线程追加。
	clipboardQueue chan clipboardCapture
	// 最近一次由启动器写回剪贴板的条目，用于忽略这次变化产生的通知。
	lastClipboardWrite *clipboard.Entry
	// ContentPane选择的ItemId
	Selected *ui.Signal[launcher.ItemId]
	// 面板窗口
	Panel *mygo.Window
	// 文件对话框悬浮搜索开关与控制器。
	fileDialogEnabled *ui.Signal[bool]
	fileDialog        *fileDialogOverlay
	// 托盘图标；系统不支持时可能为 nil
	Tray *mygo.Tray
	// 托盘菜单里展示的快捷键加速键
	Shortcut string
	// shortcutKeys 是设置页快捷键录制器编辑的当前唤出快捷键信号。
	shortcutKeys *ui.Signal[ui.KeyShortcut]
	// activeShortcut 是当前已注册到系统的全局快捷键加速键；空字符串表示未注册。
	activeShortcut string
	// 是否正在真正退出，区分关闭窗口与隐藏面板
	Quitting bool
	// 最近一次失焦的时间，用于托盘点击防抖
	blurredAt time.Time
	// memoryReleaseTimer 在清空查询后延迟触发一次 GC 并把空闲堆归还系统；
	// 只在主线程读写，用来合并连续的释放请求。
	memoryReleaseTimer *time.Timer
	// uiContext 是面板窗口的界面上下文，用于把清理缓存投递回主线程。
	uiContext *ui.Context
	// settings 是 settings.json 的内存副本，设置窗口修改后写回磁盘。
	settings storedSettings
	// locale 是设置页使用的语言选择："" 跟随系统，或 MyGo 规范化的语言标签。
	locale *ui.Signal[string]
	// settingsPane 是独立设置窗口的界面。
	settingsPane *pages.SettingsPane
	// settingsWindow 是设置窗口；首次打开时创建，关闭时隐藏以便复用。
	settingsWindow *mygo.Window
	// settingsMaximized 追踪设置窗口的最大化状态，用于切换最大化/还原图标。
	settingsMaximized *ui.Signal[bool]
}

// NewLauncher 创建共享信号和页面。信号在 app 里创建，页面只持有它们的
// 指针，这样键盘导航、搜索结果和语言切换读写的是同一份状态。
func NewLauncher() *Launcher {
	query := ui.NewSignal("")
	pageState := ui.NewSignal(launcher.PageState{Kind: launcher.PageHome})
	filters := ui.NewSignalFunc([]files.Filter(nil), filtersEqual)
	filtersOpen := ui.NewSignal(false)
	actions := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	results := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	mixedApps := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	mixedFiles := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	mixedWindows := ui.NewSignalFunc([]launcher.ContentItem(nil), nil)
	selected := ui.NewSignal(launcher.ItemId(""))
	stored := loadSettings()
	stored.HomeLayout = launcher.NormalizeHomeLayout(stored.HomeLayout)
	homeLayout := ui.NewSignal(stored.HomeLayout)
	locale := ui.NewSignal("")
	if stored.IgnoreRules == nil {
		stored.IgnoreRules = files.DefaultIgnoreRules()
		stored.IgnoreRulesVersion = files.IgnoreRulesVersion
	} else if stored.IgnoreRulesVersion < files.IgnoreRulesVersion {
		stored.IgnoreRules = files.MergeDefaultIgnoreRules(stored.IgnoreRules, stored.IgnoreRulesVersion)
		stored.IgnoreRulesVersion = files.IgnoreRulesVersion
		saveSettings(stored)
	}
	shortcutAccelerator := initialShortcut(stored.Shortcut)
	shortcutKeys, _ := ui.ParseKeyShortcut(shortcutAccelerator)
	canonicalShortcut := shortcutKeys.Accelerator()
	stored.Shortcut = &canonicalShortcut
	engines := launcher.BuiltinSearchEngines()
	if len(stored.DeletedEngines) > 0 {
		deletedEngine := make(map[string]bool, len(stored.DeletedEngines))
		for _, id := range stored.DeletedEngines {
			deletedEngine[id] = true
		}
		kept := engines[:0]
		for _, engine := range engines {
			if !deletedEngine[engine.Id] {
				kept = append(kept, engine)
			}
		}
		engines = kept
	}
	engines = append(engines, loadCustomEngines()...)
	if len(engines) == 0 {
		// 配置异常（内置和自定义全部缺失）时恢复内置默认引擎。
		engines = launcher.BuiltinSearchEngines()
		stored.DeletedEngines = nil
	}
	for i := range engines {
		if cached, ok := loadEngineIconCache(engines[i].Id); ok {
			engines[i].Icon = cached
		}
	}
	defaultEngine := stored.SearchEngine
	if defaultEngine == "" || !hasSearchEngine(engines, defaultEngine) {
		defaultEngine = engines[0].Id
	}
	stored.SearchEngine = defaultEngine
	searchEngine := ui.NewSignal(defaultEngine)
	engineSignal := ui.NewSignalFunc(engines, launcher.SearchEnginesEqual)
	refreshingIcons := ui.NewSignal(false)
	adding := ui.NewSignal(false)
	addingBookmark := ui.NewSignal(false)
	filterOptions := files.FilterOptionsFromRules(stored.IgnoreRules)
	fileLimit := ui.NewSignal(files.PageSize)
	fileHasMore := ui.NewSignal(false)
	clipboardHistory := clipboard.NewHistory()
	var initialClipboard []clipboard.Entry
	if stored.PersistClipboard {
		loaded, err := loadSavedClipboard(clipboardFile(), clipboardHistory)
		if err != nil {
			log.Printf("load clipboard history: %v", err)
		} else {
			initialClipboard = loaded
		}
	}
	clipboardEntries := ui.NewSignalFunc(initialClipboard, clipboardEntriesEqual)
	clipboardPersistence := ui.NewSignal(stored.PersistClipboard)
	fileDialogEnabled := ui.NewSignal(!stored.DisableFileDialogSearch)
	launcher := &Launcher{
		Query:                query,
		PageState:            pageState,
		Filters:              filters,
		FiltersOpen:          filtersOpen,
		HomeLayout:           homeLayout,
		Actions:              actions,
		Results:              results,
		MixedApps:            mixedApps,
		MixedFiles:           mixedFiles,
		MixedWindows:         mixedWindows,
		Selected:             selected,
		SearchEngine:         searchEngine,
		Engines:              engineSignal,
		RefreshingIcons:      refreshingIcons,
		AddingEngine:         adding,
		AddingBookmark:       addingBookmark,
		fileLimit:            fileLimit,
		fileHasMore:          fileHasMore,
		Clipboard:            clipboardHistory,
		ClipboardEntries:     clipboardEntries,
		ClipboardPersistence: clipboardPersistence,
		clipboardPersist:     newClipboardPersister(clipboardFile(), clipboardHistory, stored.PersistClipboard, 0),
		clipboardQueue:       make(chan clipboardCapture, 64),
		fileDialogEnabled:    fileDialogEnabled,
		Shortcut:             canonicalShortcut,
		shortcutKeys:         ui.NewSignal(shortcutKeys),
		iconScale:            1,
		settings:             stored,
		locale:               locale,
		settingsMaximized:    ui.NewSignal(false),
	}
	launcher.Apps = apps.New(
		func(fn func()) { launcher.Panel.Update(fn) },
		func() float64 { return launcher.iconScale },
	)
	launcher.Files = files.NewCatalog(func(fn func()) { launcher.Panel.Update(fn) }, filterOptions)
	launcher.Bookmarks = bookmarks.Open(bookmarksFile())
	launcher.Usage = usage.Open(usageFile())
	launcher.addEngineForm = pages.NewAddEngineForm(launcher.addSearchEngine, launcher.cancelAddEngine)
	launcher.addBookmarkForm = pages.NewAddBookmarkForm(launcher.addBookmark, launcher.cancelAddBookmark)
	launcher.contentPane = pages.NewContentPane(pages.ContentPaneOptions{
		Query:            query,
		PageState:        pageState,
		Filters:          filters,
		FiltersOpen:      filtersOpen,
		HomeLayout:       homeLayout,
		SearchEngine:     searchEngine,
		Engines:          engineSignal,
		Actions:          actions,
		Results:          results,
		MixedApps:        mixedApps,
		MixedFiles:       mixedFiles,
		MixedWindows:     mixedWindows,
		Selected:         selected,
		Loading:          launcher.Apps.Loading,
		FilesLoading:     launcher.Files.Loading,
		FilesError:       launcher.Files.Error,
		FilesHasMore:     fileHasMore,
		LoadMore:         launcher.loadMoreFiles,
		Adding:           adding,
		AddEngine:        launcher.addEngineForm,
		AddingBookmark:   addingBookmark,
		AddBookmark:      launcher.addBookmarkForm,
		ClipboardEntries: clipboardEntries,
		Activate:         launcher.activateItem,
		ContextAction:    launcher.handleContextAction,
		Icon:             launcher.Apps.Icon,
		Refocus: func() {
			if launcher.inputPane != nil {
				launcher.inputPane.Focus()
			}
		},
		ReorderActions:     launcher.reorderHomeActions,
		SelectMixedSection: launcher.selectMixedSection,
	})
	launcher.inputPane = pages.NewInputPane(
		query, pageState, filters, filtersOpen, searchEngine, engineSignal, adding, addingBookmark,
		launcher.openAddEngine, launcher.cancelAddEngine, launcher.cancelAddBookmark,
		launcher.activateSelected, launcher.hide,
	)
	launcher.utilityPane = pages.NewUtilityPane(launcher.contentPane, launcher.openSettings, launcher.Files.Loading, launcher.canRunAsAdmin)
	launcher.settingsPane = pages.NewSettingsPane(pages.SettingsOptions{
		AutoStartEnabled:   launcher.autoStartEnabled,
		SetAutoStart:       launcher.setAutoStart,
		Shortcut:           launcher.shortcutKeys,
		SetShortcut:        launcher.applyShortcut,
		PauseShortcut:      launcher.pauseShortcut,
		InitialIgnoreRules: stored.IgnoreRules,
		SetIgnoreRules:     launcher.applyIgnoreRules,
		RebuildIndex:       launcher.rebuildFileIndex,
		IndexLoading:       launcher.Files.Loading,
		Engines:            engineSignal,
		DefaultEngine:      searchEngine,
		SetDefaultEngine:   launcher.setDefaultEngine,
		AddEngine:          launcher.addEngineFromSettings,
		DeleteEngine:       launcher.deleteEngineFromSettings,
		RefreshEngineIcons: func() { launcher.refreshEngineIcons(true) },
		RefreshingIcons:    refreshingIcons,
		HomeLayout:         homeLayout,
		SetHomeLayout:      launcher.setHomeLayout,
		Locale:             locale,
		SetLocale:          launcher.setLocale,
		Minimize: func() {
			if launcher.settingsWindow != nil {
				launcher.settingsWindow.Minimize()
			}
		},
		ToggleMaximize: func() {
			if launcher.settingsWindow != nil {
				launcher.settingsWindow.ToggleMaximize()
			}
		},
		Close:                   launcher.closeSettings,
		Maximized:               launcher.settingsMaximized,
		FileDialogSearch:        launcher.fileDialogEnabled,
		SetFileDialogSearch:     launcher.setFileDialogSearch,
		ClipboardPersistence:    launcher.ClipboardPersistence,
		SetClipboardPersistence: launcher.setClipboardPersistence,
		FileStats:               launcher.Files.Stats,
	})
	return launcher
}

// View 是窗口的根布局：搜索栏、分隔线、内容区。
func (l *Launcher) View() {
	l.uiContext = ui.Current()
	l.watchPageTransitions()
	l.watchResults()
	// 网页模式里切换搜索引擎时同步保存为默认引擎，下次启动沿用；在设置
	// 窗口里点选引擎走 setDefaultEngine，同样会更新这里。
	ui.Watch(
		func() string { return l.SearchEngine.Get() },
		func(id, _ string) {
			if id == "" || l.settings.SearchEngine == id {
				return
			}
			l.settings.SearchEngine = id
			saveSettings(l.settings)
		},
	)
	// 亚克力材质只从透明的根元素后面透出；没有材质时保留主题背景。
	c := ui.Current()
	vibrant := c.Vibrancy()
	c.Root().Style(style.Dynamic(func() style.Attr {
		if vibrant.Get() {
			return style.Background(style.Transparent)
		}
		return style.Attr{}
	}))
	ui.Column().Style(design.Page).Children(func() {
		ui.Shortcut(ui.Ctrl, ui.KeyEnter, l.activateSelectedAsAdmin)
		l.inputPane.View()
		components.HorizontalSpacer()
		l.contentPane.View()
		components.HorizontalSpacer()
		l.utilityPane.View()
	})
}

// buildActionItems 按当前语言生成动作项。它是一个函数而不是变量，因为
// 语言切换后需要重新生成。
func buildActionItems() []launcher.ContentItem {
	return launcher.ActionItems()
}

func filtersEqual(a, b []files.Filter) bool {
	return slices.EqualFunc(a, b, files.Filter.Equal)
}

// filtersPeek 读取当前过滤条件，不订阅信号；Launcher 在测试里可能未初始化为 nil。
func (l *Launcher) filtersPeek() []files.Filter {
	if l.Filters == nil {
		return nil
	}
	return l.Filters.Peek()
}

// queryPeek 读取当前输入框查询，不订阅信号；测试里可能没有初始化 Query。
func (l *Launcher) queryPeek() string {
	if l.Query == nil {
		return ""
	}
	return l.Query.Peek()
}

// filtersGet 在 Watch 的 compute 里读取过滤条件并订阅变化。
func (l *Launcher) filtersGet() []files.Filter {
	if l.Filters == nil {
		return nil
	}
	return l.Filters.Get()
}

// filterSignature 生成过滤条件的稳定摘要，供 watchResults 判断条件变化。
func filterSignature(filters []files.Filter) string {
	if len(filters) == 0 {
		return ""
	}
	var builder strings.Builder
	for _, filter := range filters {
		builder.WriteString(string(filter.Kind))
		builder.WriteByte(0)
		builder.WriteString(filter.Raw)
		builder.WriteByte(0)
	}
	return builder.String()
}

// watchPageTransitions 维护主页与主页混合搜索之间的状态转换：主页根页面
// 出现非空查询或文件过滤条件时进入混合搜索；存在过滤条件时固定显示
// 文件类别。查询和条件都清空后回到主页根页面，显式模式不受输入影响。
func (l *Launcher) watchPageTransitions() {
	type state struct {
		query   string
		kind    launcher.PageKind
		section launcher.SearchSection
		filters int
	}
	ui.Watch(
		func() state {
			page := l.PageState.Get()
			return state{
				query:   strings.TrimSpace(l.Query.Get()),
				kind:    page.Kind,
				section: page.Section,
				filters: len(l.filtersGet()),
			}
		},
		func(s, _ state) {
			toolQuery := launcher.IsToolQuery(s.query)
			switch s.kind {
			case launcher.PageHome:
				if s.query != "" || s.filters > 0 {
					l.mixedAppSelection = ""
					l.mixedFileSelection = ""
					l.mixedWindowSelection = ""
					section := launcher.SectionApps
					if s.filters > 0 && !toolQuery {
						section = launcher.SectionFiles
					}
					l.PageState.Set(launcher.PageState{
						Kind:    launcher.PageHomeSearch,
						Section: section,
					})
					l.Selected.Set("")
				}
			case launcher.PageHomeSearch:
				// `>` 工具查询优先展示工具选择列表，不因已有文件过滤条件
				// 被强制留在文件类别。
				if toolQuery {
					if s.section != launcher.SectionApps {
						l.PageState.Set(launcher.PageState{
							Kind:    launcher.PageHomeSearch,
							Section: launcher.SectionApps,
						})
					}
					return
				}
				if s.filters > 0 && s.section != launcher.SectionFiles {
					l.PageState.Set(launcher.PageState{
						Kind:    launcher.PageHomeSearch,
						Section: launcher.SectionFiles,
					})
					return
				}
				if s.query == "" && s.filters == 0 {
					l.PageState.Set(launcher.PageState{Kind: launcher.PageHome})
				}
			}
		},
	)
}

// watchResults 按页面状态生成结果：主页混合搜索同时计算应用和文件两类
// 结果；应用模式 Query 为空时返回全部应用；文件模式按查询搜索并分页；
// 剪贴板模式按查询过滤内存历史；网页模式按 Enter 直接打开浏览器。
func (l *Launcher) watchResults() {
	hidden := ui.Current().WindowHidden()
	type state struct {
		query          string
		kind           launcher.PageKind
		tool           string
		version        int
		filesVersion   int
		filesLimit     int
		clipboardCount int
		filterSig      string
		hidden         bool
	}
	ui.Watch(
		func() state {
			page := l.PageState.Get()
			return state{
				query:          l.Query.Get(),
				kind:           page.Kind,
				tool:           page.Tool,
				version:        l.Apps.Version.Get(),
				filesVersion:   l.Files.Version.Get(),
				filesLimit:     l.fileLimit.Get(),
				clipboardCount: len(l.ClipboardEntries.Get()),
				filterSig:      filterSignature(l.filtersGet()),
				hidden:         hidden.Get(),
			}
		},
		func(s state, prev state) {
			// 离开混合搜索后释放上一轮结果，避免旧结果切片继续挂在信号上。
			if s.kind != launcher.PageHomeSearch {
				if l.MixedApps != nil && len(l.MixedApps.Peek()) > 0 {
					l.MixedApps.Set(nil)
				}
				if l.MixedFiles != nil && len(l.MixedFiles.Peek()) > 0 {
					l.MixedFiles.Set(nil)
				}
				if l.MixedWindows != nil && len(l.MixedWindows.Peek()) > 0 {
					l.MixedWindows.Set(nil)
				}
			} else if l.Results != nil && len(l.Results.Peek()) > 0 {
				l.Results.Set(nil)
			}
			// 删除查询后结果切片与界面元素会变成垃圾；延迟触发 GC 并归还
			// 空闲堆，避免内存一直等到后续分配才回落。只是清空关键词但
			// 仍有过滤条件时结果还在显示，不触发释放。
			if strings.TrimSpace(s.query) == "" && s.filterSig == "" &&
				(strings.TrimSpace(prev.query) != "" || prev.kind == launcher.PageHomeSearch || prev.filterSig != "") {
				l.scheduleMemoryRelease()
			}
			filters := l.filtersPeek()
			now := time.Now()
			var (
				appRank   func(launcher.ItemId) int64
				fileRanks []files.RankedPath
			)
			if l.Usage != nil && (s.kind == launcher.PageApps || s.kind == launcher.PageFiles || s.kind == launcher.PageHomeSearch) {
				appRank, fileRanks = l.usageRanks(now)
			}
			// 主页混合搜索里以 `>` 开头时展示工具选择列表，不搜索应用与文件。
			if s.kind == launcher.PageHomeSearch && launcher.IsToolQuery(s.query) {
				l.MixedApps.Set(launcher.ToolChoices(launcher.ToolQueryFilter(s.query)))
				l.MixedFiles.Set(nil)
				if l.MixedWindows != nil {
					l.MixedWindows.Set(nil)
				}
				if l.fileHasMore.Peek() {
					l.fileHasMore.Set(false)
				}
				if l.Results != nil && len(l.Results.Peek()) > 0 {
					l.Results.Set(nil)
				}
				return
			}
			fileSearch := s.kind == launcher.PageFiles || s.kind == launcher.PageHomeSearch
			// 查询、过滤条件或页面切换到文件结果时回到第一页；同一查询继续
			// 用已加载的 limit。切换混合搜索的应用/文件标签不重置已加载页数。
			if fileSearch &&
				(s.query != prev.query || s.filterSig != prev.filterSig || s.kind != prev.kind) &&
				s.filesLimit != files.PageSize {
				l.fileLimit.Set(files.PageSize)
				return
			}
			switch s.kind {
			case launcher.PageApps:
				l.Results.Set(l.Apps.SearchRanked(s.query, appRank))
				if l.fileHasMore.Peek() {
					l.fileHasMore.Set(false)
				}
			case launcher.PageHomeSearch:
				limit := max(s.filesLimit, files.PageSize)
				if len(filters) > 0 {
					// 有文件过滤条件时不搜索应用，只显示文件结果。
					results, hasMore := l.Files.SearchFilteredRanked(s.query, filters, limit, fileRanks)
					l.MixedApps.Set(nil)
					if l.MixedWindows != nil {
						l.MixedWindows.Set(nil)
					}
					l.MixedFiles.Set(fileContentItems(results, s.query))
					l.fileHasMore.Set(hasMore)
					break
				}
				// 三类结果同时计算，Tab 切换当前来源时无需重新搜索。
				l.MixedApps.Set(l.Apps.SearchRanked(s.query, appRank))
				results, hasMore := l.Files.SearchLimitRanked(s.query, limit, fileRanks)
				l.MixedFiles.Set(fileContentItems(results, s.query))
				if l.MixedWindows != nil {
					l.MixedWindows.Set(l.windowResults(s.query, s.hidden))
				}
				l.fileHasMore.Set(hasMore)
			case launcher.PageFiles:
				limit := max(s.filesLimit, files.PageSize)
				results, hasMore := l.Files.SearchFilteredRanked(s.query, filters, limit, fileRanks)
				l.Results.Set(fileContentItems(results, s.query))
				l.fileHasMore.Set(hasMore)
			case launcher.PageWindows:
				l.Results.Set(l.windowResults(s.query, s.hidden))
				if l.fileHasMore.Peek() {
					l.fileHasMore.Set(false)
				}
			case launcher.PageTools:
				if s.tool != "" {
					l.Results.Set(launcher.ToolResultItems(s.tool, s.query, now))
				} else {
					l.Results.Set(launcher.ToolChoices(s.query))
				}
				if l.fileHasMore.Peek() {
					l.fileHasMore.Set(false)
				}
			case launcher.PageClipboard:
				entries := clipboard.Filter(l.ClipboardEntries.Peek(), s.query)
				l.Results.Set(clipboardContentItems(entries, s.query))
				if l.fileHasMore.Peek() {
					l.fileHasMore.Set(false)
				}
			case launcher.PageHome, launcher.PageWeb:
				if l.fileHasMore.Peek() {
					l.fileHasMore.Set(false)
				}
				l.Results.Set(nil)
			}
		},
	)
}

// scheduleMemoryRelease 延迟在后台触发一次 GC 并把空闲堆归还系统。清空
// 查询后旧结果与界面元素已卸载，但 Go 不会在分配停顿时主动归还内存；
// 用短延迟合并连续清理请求，给界面时间丢弃旧元素。
func (l *Launcher) scheduleMemoryRelease() {
	const delay = 200 * time.Millisecond
	if l.memoryReleaseTimer != nil {
		l.memoryReleaseTimer.Stop()
	}
	// 清空查询后不再需要为已经消失的文件结果继续加载图标。
	if l.Apps != nil {
		l.Apps.ClearPendingIcons()
	}
	l.memoryReleaseTimer = time.AfterFunc(delay, func() {
		if c := l.uiContext; c != nil {
			c.Post(func() {
				// MyGo 的文字布局缓存会保留刚滚过的行文本；清空查询后
				// 主动释放，否则这部分内存会一直留在堆里。
				c.TextSystem().Forget()
				go debug.FreeOSMemory()
			})
			return
		}
		debug.FreeOSMemory()
	})
}

// selectMixedSection 切换主页混合搜索的当前类别，并记住应用、文件、窗口
// 三类各自的选中项。切换后把 Selected 恢复为新类别上次的选中项（不存在
// 时由内容区的选中项校验落到第一项）。
func (l *Launcher) selectMixedSection(section launcher.SearchSection) {
	page := l.PageState.Peek()
	if page.Kind != launcher.PageHomeSearch || page.Section == section || launcher.IsToolQuery(l.queryPeek()) {
		return
	}
	if len(l.filtersPeek()) > 0 && section != launcher.SectionFiles {
		return
	}
	switch page.Section {
	case launcher.SectionApps:
		l.mixedAppSelection = l.Selected.Peek()
	case launcher.SectionFiles:
		l.mixedFileSelection = l.Selected.Peek()
	case launcher.SectionWindows:
		l.mixedWindowSelection = l.Selected.Peek()
	}
	page.Section = section
	l.PageState.Set(page)
	var remembered launcher.ItemId
	switch section {
	case launcher.SectionApps:
		remembered = l.mixedAppSelection
	case launcher.SectionFiles:
		remembered = l.mixedFileSelection
	case launcher.SectionWindows:
		remembered = l.mixedWindowSelection
	}
	l.Selected.Set(remembered)
}

// reorderHomeActions 把主页项拖放后的新顺序发布给内容区并持久化。
func (l *Launcher) reorderHomeActions(rows []int, to int) {
	items := l.Actions.Peek()
	if len(items) == 0 {
		return
	}
	moved := ui.MoveItems(items, rows, to)
	l.Actions.Set(moved)
	l.saveHomeOrder(moved)
}

// saveHomeOrder 把主页项的 ItemId 顺序写入 settings.json 的 homeOrder。
func (l *Launcher) saveHomeOrder(items []launcher.ContentItem) {
	order := make([]string, len(items))
	for i, item := range items {
		order[i] = string(item.Id)
	}
	if len(order) == len(l.settings.HomeOrder) {
		same := true
		for i := range order {
			if order[i] != l.settings.HomeOrder[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	l.settings.HomeOrder = order
	saveSettings(l.settings)
}

// setHomeLayout 切换主页根页面的显示形式并保存到 settings.json。
func (l *Launcher) setHomeLayout(layout launcher.HomeLayout) {
	normalized := launcher.NormalizeHomeLayout(layout)
	if l.HomeLayout.Peek() != normalized {
		l.HomeLayout.Set(normalized)
	}
	if l.settings.HomeLayout != normalized {
		l.settings.HomeLayout = normalized
		saveSettings(l.settings)
	}
}

// clipboardCapture 是一次系统剪贴板变化的完整快照和发生时间。
type clipboardCapture struct {
	data transfer.Data
	at   time.Time
}

// captureClipboard 在主线程读取当前系统剪贴板，并把快照交给后台转换。
func (launcher *Launcher) captureClipboard() {
	data, err := clipboard.ReadCurrent()
	if err != nil {
		log.Print("read clipboard: ", err)
		return
	}
	if len(data.Formats()) == 0 {
		return
	}
	launcher.clipboardQueue <- clipboardCapture{data: data, at: time.Now()}
}

// processClipboardCaptures 串行转换剪贴板快照，保持变化发生的先后顺序。
func (launcher *Launcher) processClipboardCaptures() {
	for capture := range launcher.clipboardQueue {
		entry, ok := clipboard.FromData(capture.data, capture.at)
		if !ok {
			continue
		}
		launcher.Panel.Update(func() {
			launcher.acceptClipboardEntry(entry)
		})
	}
}

// acceptClipboardEntry 在主线程把条目追加到历史并更新界面信号。复制历史
// 条目产生的自写通知与目标内容相同，跳过它避免历史重复。
func (launcher *Launcher) acceptClipboardEntry(entry clipboard.Entry) {
	if launcher.lastClipboardWrite != nil && clipboard.SameEntry(*launcher.lastClipboardWrite, entry) {
		launcher.lastClipboardWrite = nil
		return
	}
	launcher.lastClipboardWrite = nil
	if _, ok := launcher.Clipboard.AddEntry(entry); !ok {
		return
	}
	launcher.ClipboardEntries.Set(launcher.Clipboard.Entries())
	launcher.notifyClipboardChanged()
}

func clipboardEntriesEqual(a, b []clipboard.Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return false
		}
	}
	return true
}

// windowResults 枚举并匹配当前打开的顶层窗口；面板隐藏时跳过枚举。
func (l *Launcher) windowResults(query string, hidden bool) []launcher.ContentItem {
	if hidden {
		return nil
	}
	list, err := windows.List()
	if err != nil {
		log.Print("list windows: ", err)
		return nil
	}
	return windowContentItems(windows.Match(list, query), query)
}

// windowContentItems 把窗口列表转换成合成条目；副标题显示所属进程名。
func windowContentItems(list []windows.Window, query string) []launcher.ContentItem {
	if len(list) == 0 {
		return nil
	}
	items := make([]launcher.ContentItem, 0, len(list))
	for _, window := range list {
		detail := window.Process
		if detail == "" && window.ProcessID != 0 {
			detail = fmt.Sprintf("PID %d", window.ProcessID)
		}
		items = append(items, launcher.ContentItem{
			Id:         launcher.WindowId(window.Handle),
			Icon:       icons.Window,
			Name:       window.Title,
			Highlights: launcher.LiteralHighlights(window.Title, query),
			Path:       detail,
			Size:       -1,
		})
	}
	return items
}

// fileContentItems 把文件搜索结果转换成列表行；文件图标按完整路径懒加载。
func fileContentItems(results []files.Result, query string) []launcher.ContentItem {
	items := make([]launcher.ContentItem, 0, len(results))
	for _, result := range results {
		items = append(items, launcher.ContentItem{
			Id:         launcher.FileId(result.Path),
			IconKey:    result.Path,
			Name:       result.Name,
			Highlights: launcher.LiteralHighlights(result.Name, query),
			Path:       result.Path,
			Size:       result.Size,
			LatestTime: result.MTime,
		})
	}
	return items
}

// clipboardContentItems 把剪贴板历史转换成左侧列表行。
func clipboardContentItems(entries []clipboard.Entry, query string) []launcher.ContentItem {
	items := make([]launcher.ContentItem, 0, len(entries))
	for _, entry := range entries {
		name := clipboardItemName(entry)
		items = append(items, launcher.ContentItem{
			Id:         launcher.ClipboardId(entry.ID),
			Icon:       clipboardItemIcon(entry.Kind),
			Name:       name,
			Highlights: launcher.LiteralHighlights(name, query),
			Size:       -1,
			LatestTime: entry.CapturedAt,
		})
	}
	return items
}

func clipboardItemIcon(kind clipboard.Kind) *ui.SVG {
	switch kind {
	case clipboard.KindFiles:
		return icons.Files
	case clipboard.KindImage:
		return icons.Image
	default:
		return icons.Clipboard
	}
}

func clipboardItemName(entry clipboard.Entry) string {
	switch entry.Kind {
	case clipboard.KindText:
		return clipboardSnippet(entry.Text())
	case clipboard.KindImage:
		if entry.ImageWidth > 0 && entry.ImageHeight > 0 {
			return fmt.Sprintf("%s %d×%d", locales.ClipboardImage(), entry.ImageWidth, entry.ImageHeight)
		}
		return locales.ClipboardImage()
	case clipboard.KindFiles:
		if len(entry.Files) == 0 {
			return locales.ClipboardFiles()
		}
		name := entry.Files[0].Name
		if len(entry.Files) > 1 {
			return fmt.Sprintf("%s +%d", name, len(entry.Files)-1)
		}
		return name
	default:
		return locales.ClipboardOther()
	}
}

func clipboardSnippet(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return locales.ClipboardText()
	}
	runes := []rune(text)
	if len(runes) > 64 {
		return string(runes[:64]) + "…"
	}
	return text
}

// panelSize 按显示器工作区的比例计算面板大小，并夹在最小与最大宽度之间；
// 宽高比固定为设计稿的 960:540。
func panelSize(d mygo.Display) (int, int) {
	// 拿不到实际数据时，走默认值
	if d.WorkArea.Width <= 0 || d.WorkArea.Height <= 0 {
		return designWidth, designHeight
	}
	// 计算宽高比例
	w := d.WorkArea.Width * panelWidthShare / 100
	w = min(max(w, minPanelWidth), maxPanelWidth)
	h := w * designHeight / designWidth
	if maxH := d.WorkArea.Height; h > maxH {
		h = maxH
		w = h * designWidth / designHeight
	}
	return w, h
}

// Show 把面板放到鼠标所在显示器并居中显示，同时把焦点交还搜索框。
func (launcher *Launcher) Show() {
	// 多显示器下跟随鼠标，而不是固定主屏。
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	w, h := panelSize(display)
	launcher.Panel.SetSize(w, h)
	// 屏幕居中
	bound := display.Bounds
	launcher.Panel.SetPosition(bound.X+(bound.Width-w)/2, bound.Y+(bound.Height-h)/2)
	launcher.iconScale = display.ScaleFactor
	launcher.Apps.RefreshIfStale()
	launcher.Panel.Show()
	// 先显示再聚焦：窗口隐藏时聚焦输入框可能沿用旧的文本输入状态，
	// 重新显示后再聚焦更可靠。
	launcher.inputPane.Focus()
	launcher.Panel.Invalidate()
}

// hide 隐藏面板并保留当前查询、页面状态与选中项；重新打开时继续上一次
// 的搜索。需要清空或退出时由 Escape 的处理决定。
func (launcher *Launcher) hide() {
	launcher.Panel.Hide()
}

// clearQuery 清空搜索框的信号和编辑器文本，用于执行条目或网页搜索后重置。
func (launcher *Launcher) clearQuery() {
	if launcher.inputPane != nil {
		launcher.inputPane.Clear()
		return
	}
	if launcher.Query != nil {
		launcher.Query.Set("")
	}
}

// resetToRoot 在执行条目或网页搜索后清空查询、回到主页根页面并隐藏面板。
//
// 面板隐藏期间不会绘制新帧，清空输入和退回主页的变化如果带过渡，
// 会留到下次唤起才播放。这里先禁用动画，让这些变化直接落到根状态，
// 下次打开就是干净的空查询页面。
func (l *Launcher) resetToRoot() {
	l.clearToRoot()
	if l.Panel != nil {
		repaintWindow(l.Panel.NativeHandle())
	}
	l.hide()
	// 若同步重绘没有走完整帧（例如 GPU 延迟），保留 instant 让下一次
	// 显示的第一帧也直接落到根状态。
	ui.Current().DisableAnimations()
}

// returnToRoot 清空查询并回到主页根页面，但保持面板打开；用于固定在主页
// 等不应关闭启动器的操作。
func (l *Launcher) returnToRoot() {
	l.clearToRoot()
	if l.inputPane != nil {
		l.inputPane.Focus()
	}
}

// clearToRoot 禁用动画后清空查询、切回主页根页面，并立即应用这一帧。
func (l *Launcher) clearToRoot() {
	context := ui.Current()
	context.DisableAnimations()
	l.clearQuery()
	if l.Filters != nil {
		l.Filters.Set(nil)
	}
	if l.FiltersOpen != nil {
		l.FiltersOpen.Set(false)
	}
	l.PageState.Set(launcher.PageState{Kind: launcher.PageHome})
	// 先把信号变化应用到界面，避免清空输入和退回主页留下过渡。
	ui.Flush()
}

// Toggle 切换面板的显示状态，供全局快捷键和托盘使用。
func (launcher *Launcher) Toggle() {
	if launcher.Panel.IsVisible() {
		launcher.hide()
	} else {
		launcher.Show()
	}
}

// hideOnBlur 在面板失去焦点时隐藏它，并记下时间供托盘点击判断。
func (launcher *Launcher) hideOnBlur() {
	launcher.blurredAt = time.Now()
	launcher.hide()
}

// Ready 在应用就绪后创建窗口、注册快捷键与托盘，填充动作项，并启动应用
// 列表的加载和刷新。
func (launcher *Launcher) Ready() {
	w, h := panelSize(mygo.Screen.PrimaryDisplay())
	// 隐藏创建：首次显示由 Show 负责定位和聚焦。无边框、透明加亚克力，
	// 是一个悬浮的启动面板而不是普通窗口。
	launcher.Panel = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Koi",
		Panel:             true,
		Hidden:            true,
		Frameless:         true,
		Transparent:       true,
		Vibrancy:          mygo.VibrancyAcrylic,
		CornerRadius:      16,
		DisableResize:     true,
		DisableFullScreen: true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		Width:             w,
		Height:            h,
		Content:           ui.View(launcher.View),
	})
	// 关闭按钮不退出应用；真正退出时 Quitting 已置位，才放行。
	launcher.Panel.OnClose(func(event *mygo.CloseEvent) {
		if launcher.Quitting {
			return
		}
		event.PreventDefault()
		launcher.hide()
	})
	launcher.Panel.OnBlur(launcher.hideOnBlur)
	// 全局快捷键在应用隐藏时也要生效，所以注册在窗口而不是元素上；用户
	// 可以在设置页录制新的快捷键或清除它。
	launcher.bindGlobalShortcut(launcher.Shortcut)
	// 窗口就绪后语言已经确定，这时才生成动作项；之后随语言切换重建。
	launcher.refreshActionItems()
	launcher.locale.Set(mygo.App.ChosenLocale())
	mygo.App.OnLocaleChanged(func(string) {
		launcher.refreshActionItems()
		launcher.locale.Set(mygo.App.ChosenLocale())
	})
	launcher.setUpTray()
	// 应用列表启动时读一次，之后由定时器刷新（MyGo 没有安装/卸载事件）。
	launcher.Apps.Load()
	// 文件索引在启动时建立一次；没有管理员权限时由内容区显示提示。
	launcher.Files.Load()
	go launcher.Apps.Poll()
	// 全部引擎的站点图标要等面板存在后再异步回到主线程更新；已有本地
	// 缓存的引擎不再请求网络。
	launcher.refreshEngineIcons(false)
	// 剪贴板监听在应用运行期间持续记录完整快照；首次启动先记录当前内容。
	go launcher.processClipboardCaptures()
	mygo.Clipboard.OnChanged(launcher.captureClipboard)
	launcher.captureClipboard()
	// 监听系统标准文件选择框，在其下方挂载搜索浮层；浮层窗口在首次
	// 出现时按需创建，开关关闭时只隐藏而不卸载监听。
	launcher.fileDialog = newFileDialogOverlay(launcher)
	launcher.fileDialog.start()
}

// activateSelectedAsAdmin 处理 Ctrl+Enter：对当前选中的应用搜索结果、
// 主页固定应用和指向本地文件的添加书签以管理员身份运行；网址、目录、
// 其他条目或添加表单打开时忽略。
func (l *Launcher) activateSelectedAsAdmin() {
	if l.AddingEngine.Peek() || l.AddingBookmark.Peek() {
		return
	}
	item, ok := l.contentPane.SelectedItem()
	if !ok || !l.canRunAsAdmin(item) {
		return
	}
	l.runAsAdmin(item)
}

// activateSelected 处理输入框的 Enter：网页页面直接用默认浏览器搜索，
// 其余页面激活列表中的选中项。
func (l *Launcher) activateSelected() {
	if l.PageState.Peek().Kind == launcher.PageWeb {
		query := strings.TrimSpace(l.Query.Peek())
		if query == "" {
			return
		}
		engine := launcher.FindSearchEngine(l.Engines.Peek(), l.SearchEngine.Peek())
		target := engine.SearchURL(query)
		l.resetToRoot()
		if err := shell.OpenExternal(target); err != nil {
			log.Print("search web: ", err)
		}
		return
	}
	l.contentPane.ActivateSelected()
}

// activateItem 启动选中的应用，或执行动作项对应的系统动作。
// loadMoreFiles 把文件搜索上限增加一页；watchResults 会按新上限重建结果。
// 只有显式文件页面或主页混合搜索当前查看文件结果时允许加载。
func (l *Launcher) loadMoreFiles() {
	page := l.PageState.Peek()
	if (page.Kind != launcher.PageFiles &&
		!(page.Kind == launcher.PageHomeSearch && page.Section == launcher.SectionFiles)) ||
		!l.fileHasMore.Peek() {
		return
	}
	l.fileLimit.Set(l.fileLimit.Peek() + files.PageSize)
}

func (l *Launcher) activateItem(item launcher.ContentItem) {
	// 点击行会让列表拿到焦点；处理完把焦点还给搜索框，继续输入。
	defer func() {
		if l.inputPane != nil {
			l.inputPane.Focus()
		}
	}()
	// 工具选择条目：清空查询与过滤条件，进入对应工具的参数输入模式。
	if toolID, ok := launcher.ParseToolPickId(item.Id); ok {
		l.clearQuery()
		if l.Filters != nil {
			l.Filters.Set(nil)
		}
		if l.FiltersOpen != nil {
			l.FiltersOpen.Set(false)
		}
		l.PageState.Set(launcher.PageState{Kind: launcher.PageTools, Tool: toolID})
		return
	}
	// 内置小工具结果：复制到剪贴板，保留面板和当前查询，并显示提示。
	if strings.HasPrefix(string(item.Id), "tool:") {
		if err := writeClipboardText(item.CopyText); err != nil {
			log.Print("copy tool result: ", err)
			return
		}
		ui.Current().Toast(locales.ToolCopied())
		return
	}
	// 窗口切换条目：先把目标窗口带到前台（面板仍在前台时更容易成功），
	// 再清空状态并隐藏面板；失败时保留面板并提示。
	if strings.HasPrefix(string(item.Id), "window:") {
		handle, ok := launcher.ParseWindowId(item.Id)
		if !ok {
			return
		}
		if err := windows.Activate(handle); err != nil {
			log.Print("activate window: ", err)
			ui.Current().Toast(locales.WindowActivateFailed())
			return
		}
		l.resetToRoot()
		return
	}
	// 显式搜索模式动作只切换页面，不隐藏面板；输入框继续持有焦点。
	for _, mode := range launcher.AllModes {
		if item.Id == launcher.ActionModeId(mode) {
			if l.FiltersOpen != nil {
				l.FiltersOpen.Set(false)
			}
			l.PageState.Set(launcher.PageState{Kind: mode})
			return
		}
	}
	if item.Id == launcher.ActionAddBookmark {
		l.openAddBookmark()
		return
	}
	// 主页书签：地址可能是网址、文件路径或 shell:AppsFolder 项。
	if strings.HasPrefix(string(item.Id), "bookmark:") {
		id := strings.TrimPrefix(string(item.Id), "bookmark:")
		bookmark, ok := l.Bookmarks.Find(id)
		if !ok {
			return
		}
		l.resetToRoot()
		if isWebAddress(bookmark.Address) {
			if err := shell.OpenExternal(bookmark.Address); err != nil {
				log.Print("open bookmark: ", err)
			}
		} else if err := shell.Open(bookmark.Address); err != nil {
			log.Print("open bookmark: ", err)
		}
		return
	}
	// 剪贴板历史条目：把保存的完整快照写回系统剪贴板，然后隐藏面板。
	if strings.HasPrefix(string(item.Id), "clipboard:") {
		id := strings.TrimPrefix(string(item.Id), "clipboard:")
		entry, ok := l.Clipboard.Find(id)
		if !ok {
			return
		}
		l.lastClipboardWrite = &entry
		l.resetToRoot()
		if err := mygo.Clipboard.Write(entry.Data()); err != nil {
			log.Print("write clipboard: ", err)
			l.lastClipboardWrite = nil
		}
		return
	}
	// 系统动作不是应用，先按 ID 分发；打开前同样先隐藏面板。
	switch item.Id {
	case launcher.ActionControlPanel:
		l.resetToRoot()
		openSystemTool("control.exe")
		return
	case launcher.ActionTaskManager:
		l.resetToRoot()
		openSystemTool("taskmgr.exe")
		return
	case launcher.ActionSettings:
		l.resetToRoot()
		openSystemSettings("ms-settings:")
		return
	}
	if strings.HasPrefix(string(item.Id), "file:") {
		path := item.Path
		if path == "" {
			path = strings.TrimPrefix(string(item.Id), "file:")
		}
		l.resetToRoot()
		if err := shell.Open(path); err != nil {
			log.Print("open file: ", err)
			return
		}
		l.recordUsage(item.Id)
		return
	}
	app, ok := l.Apps.App(item.Id)
	if !ok {
		return
	}
	// 先回到根页面再隐藏面板，把键盘焦点还给原来的应用，再启动。
	l.resetToRoot()
	if err := shell.Open(app.Path); err != nil {
		log.Print("launch app: ", err)
		return
	}
	l.recordUsage(item.Id)
}
