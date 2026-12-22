package pages

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"koi/internal/clipboard"
	"koi/internal/design"
	"koi/internal/files"
	"koi/internal/icons"
	"koi/internal/launcher"
	"koi/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ContentPaneOptions 是内容区需要从 app 连接的状态与回调。
type ContentPaneOptions struct {
	Query            *ui.Signal[string]
	PageState        *ui.Signal[launcher.PageState]
	Filters          *ui.Signal[[]files.Filter]
	FiltersOpen      *ui.Signal[bool]
	HomeLayout       *ui.Signal[launcher.HomeLayout]
	SearchEngine     *ui.Signal[string]
	Engines          *ui.Signal[[]launcher.SearchEngine]
	Actions          *ui.Signal[[]launcher.ContentItem]
	Results          *ui.Signal[[]launcher.ContentItem]
	MixedApps        *ui.Signal[[]launcher.ContentItem]
	MixedFiles       *ui.Signal[[]launcher.ContentItem]
	MixedWindows     *ui.Signal[[]launcher.ContentItem]
	Selected         *ui.Signal[launcher.ItemId]
	Loading          *ui.Signal[bool]
	FilesLoading     *ui.Signal[bool]
	FilesError       *ui.Signal[string]
	FilesHasMore     *ui.Signal[bool]
	LoadMore         func()
	Adding           *ui.Signal[bool]
	AddEngine        *AddEngineForm
	AddingBookmark   *ui.Signal[bool]
	AddBookmark      *AddBookmarkForm
	ClipboardEntries *ui.Signal[[]clipboard.Entry]
	Activate         func(launcher.ContentItem)
	ContextAction    func(launcher.ContextAction, launcher.ContentItem)
	Icon             func(string) *ui.Signal[ui.ImageSource]
	Refocus          func()
	// ReorderActions 拖放重排主页项；网格和列表共用同一回调，并负责持久化。
	ReorderActions func(items []int, to int)
	// SelectMixedSection 切换主页混合搜索当前查看的来源。
	SelectMixedSection func(launcher.SearchSection)
}

// ContentPane 展示启动器的主内容区。
//
// 它只通过信号与外部通信：query 与 pageState 决定展示主页、混合搜索
// 还是显式模式；selected 与 app 共享当前选中项。
type ContentPane struct {
	query          *ui.Signal[string]
	pageState      *ui.Signal[launcher.PageState]
	filters        *ui.Signal[[]files.Filter]
	filtersOpen    *ui.Signal[bool]
	filterPanel    *FilterSettings
	homeLayout     *ui.Signal[launcher.HomeLayout]
	searchEngine   *ui.Signal[string]
	engines        *ui.Signal[[]launcher.SearchEngine]
	actions        *ui.Signal[[]launcher.ContentItem]
	results        *ui.Signal[[]launcher.ContentItem]
	mixedApps      *ui.Signal[[]launcher.ContentItem]
	mixedFiles     *ui.Signal[[]launcher.ContentItem]
	mixedWindows   *ui.Signal[[]launcher.ContentItem]
	selected       *ui.Signal[launcher.ItemId]
	loading        *ui.Signal[bool]
	filesLoading   *ui.Signal[bool]
	filesError     *ui.Signal[string]
	filesHasMore   *ui.Signal[bool]
	loadMore       func()
	adding         *ui.Signal[bool]
	addEngine      *AddEngineForm
	addingBookmark *ui.Signal[bool]
	addBookmark    *AddBookmarkForm
	clipboard      *ui.Signal[[]clipboard.Entry]
	preview        *clipboardPreview
	filePreview    *filePreview
	// deleteOpen 控制删除剪贴板条目的确认对话框；pendingDelete 保存待删除项。
	deleteOpen    *ui.Signal[bool]
	pendingDelete launcher.ContentItem
	// activate 在点击行或按 Enter 时调用；app 在这里启动应用。
	activate func(launcher.ContentItem)
	// contextAction 在右键菜单项被选择时调用，由 app 执行对应操作。
	contextAction func(launcher.ContextAction, launcher.ContentItem)
	// icon 在行第一次出现时创建并返回该键的图标信号，同时开始加载。
	icon func(string) *ui.Signal[ui.ImageSource]
	// refocus 把焦点交还搜索框。
	refocus func()
	// reorderActions 是主页项拖放排序的回调。
	reorderActions func(items []int, to int)
	// selectMixedSection 切换混合搜索的大类。
	selectMixedSection func(launcher.SearchSection)
	// list 是当前列表，用来把选中项滚动到可见位置。
	list *ui.ListElement[launcher.ContentItem, launcher.ItemId]
	// grid 是主页网格视图，仅在网格模式下存在。
	grid *ui.GridElement[launcher.ContentItem, launcher.ItemId]
	// loadingMore 防止同一个结果列表重复请求下一页。
	loadingMore bool
}

// NewContentPane 连接 app 创建并持有的信号与回调。
func NewContentPane(opts ContentPaneOptions) *ContentPane {
	preview := newClipboardPreview(opts.ClipboardEntries, opts.Selected)
	return &ContentPane{
		query:              opts.Query,
		pageState:          opts.PageState,
		filters:            opts.Filters,
		filtersOpen:        opts.FiltersOpen,
		filterPanel:        NewFilterSettings(opts.Filters, opts.FiltersOpen, opts.Refocus),
		homeLayout:         opts.HomeLayout,
		searchEngine:       opts.SearchEngine,
		engines:            opts.Engines,
		actions:            opts.Actions,
		results:            opts.Results,
		mixedApps:          opts.MixedApps,
		mixedFiles:         opts.MixedFiles,
		mixedWindows:       opts.MixedWindows,
		selected:           opts.Selected,
		loading:            opts.Loading,
		filesLoading:       opts.FilesLoading,
		filesError:         opts.FilesError,
		filesHasMore:       opts.FilesHasMore,
		loadMore:           opts.LoadMore,
		adding:             opts.Adding,
		addEngine:          opts.AddEngine,
		addingBookmark:     opts.AddingBookmark,
		addBookmark:        opts.AddBookmark,
		clipboard:          opts.ClipboardEntries,
		preview:            preview,
		filePreview:        newFilePreview(),
		deleteOpen:         ui.NewSignal(false),
		activate:           opts.Activate,
		contextAction:      opts.ContextAction,
		icon:               opts.Icon,
		refocus:            opts.Refocus,
		reorderActions:     opts.ReorderActions,
		selectMixedSection: opts.SelectMixedSection,
	}
}

// View 建立主页列表/网格、混合搜索结果和显式模式共用的内容区。
//
// ↑/↓ 注册为窗口快捷键：单行输入框不消费这两个键。主页网格模式下 ↓ 把
// 焦点交给网格、↑ 不响应；其余页面仍用它们移动当前列表的选中项。
// ←/→ 不注册，交给 TextInput 原生的光标移动或网格的四向选择。
func (contentPane *ContentPane) View() ui.Element {
	ui.Shortcut(0, ui.KeyDown, contentPane.navigateDown)
	ui.Shortcut(0, ui.KeyUp, contentPane.navigateUp)
	// 当前页面或工具查询变化时同步列表行高：文件结果行带路径，需要更高
	// 的行高；主页混合搜索切到文件类别或工具选择列表时也使用文件行高。
	type rowHeightState struct {
		page  launcher.PageState
		query string
	}
	ui.Watch(
		func() rowHeightState {
			return rowHeightState{page: contentPane.pageState.Get(), query: contentPane.query.Get()}
		},
		func(state, _ rowHeightState) {
			if contentPane.list != nil && contentPane.list.Valid() {
				contentPane.list.RowHeight(contentPane.dataRowHeight(state.page))
			}
		},
	)
	// 查询、页面或结果页变化后解除加载锁，允许下一次接近底部时继续加载。
	type pageSelection struct {
		query string
		page  launcher.PageState
		count int
	}
	ui.Watch(
		func() pageSelection {
			return pageSelection{
				query: contentPane.query.Get(),
				page:  contentPane.pageState.Get(),
				count: len(contentPane.visibleItems()),
			}
		},
		func(_, _ pageSelection) { contentPane.loadingMore = false },
	)
	// 列表变化后选中项可能已经不存在：落到第一项，空列表则清空，保证
	// selected 始终指向当前可见的条目。
	ui.Watch(
		func() launcher.ItemId {
			items := contentPane.visibleItems()
			if len(items) == 0 {
				return ""
			}
			current := contentPane.selected.Get()
			for _, item := range items {
				if item.Id == current {
					return current
				}
			}
			return items[0].Id
		},
		func(want, _ launcher.ItemId) {
			contentPane.selected.Set(want)
		},
	)
	// 每次打开表单都重置输入；Show 分支随后构建表单并自动聚焦名称。
	ui.Watch(
		func() bool { return contentPane.addingShown() },
		func(on, _ bool) {
			if on && contentPane.addEngine != nil {
				contentPane.addEngine.Reset()
			}
		},
	)
	ui.Watch(
		func() bool { return contentPane.bookmarkFormShown() },
		func(on, _ bool) {
			if on && contentPane.addBookmark != nil {
				contentPane.addBookmark.Reset()
			}
		},
	)
	contentPane.watchFilePreview()
	contentPane.deleteConfirmDialog()
	return ui.Column().Style(design.Content).Children(func() {
		ui.Show(contentPane.filterSettingsShown, func() {
			contentPane.filterPanel.View()
		})
		ui.Show(contentPane.isClipboardMode, func() {
			contentPane.clipboardView()
		}, func() {
			ui.Show(contentPane.addingShown, func() {
				contentPane.addEngine.View()
			})
			ui.Show(func() bool { return !contentPane.addingShown() && contentPane.bookmarkFormShown() }, func() {
				contentPane.addBookmark.View()
			})
			ui.Show(func() bool { return !contentPane.addingShown() && !contentPane.bookmarkFormShown() }, func() {
				// 主页混合搜索：顶部类别切换条 + 单栏列表（或空态）。
				ui.Show(contentPane.isHomeSearch, func() {
					contentPane.mixedTabs()
				})
				// 有结果时只构建列表/网格；空态用一个居中的图标加文本填满内容区。
				ui.Show(contentPane.emptyStateShown, func() {
					contentPane.emptyStateView()
				}, func() {
					// 主页网格模式使用网格；列表模式的主页使用可拖放的列表；
					// 混合搜索和显式模式始终使用普通结果列表。
					ui.Show(contentPane.isHomeGrid, func() {
						contentPane.homeGridView()
					}, func() {
						ui.Show(contentPane.isHomeList, func() {
							contentPane.homeListView()
						}, func() {
							contentPane.resultListView()
						})
					})
				})
			})
		})
	})
}

// emptyStateView 建立居中的空态：图标在上，提示文本在下。
func (contentPane *ContentPane) emptyStateView() {
	contentPane.list = nil
	contentPane.grid = nil
	ui.Column().Style(design.EmptyState).Children(func() {
		// 空态保持挂载时，加载中、无结果与网页提示之间要跟着信号切换。
		ui.Dynamic(func() {
			src, color := contentPane.emptyIcon()
			iconElement(src, color, design.EmptyStateIcon)
		})
		ui.Text(func() string { return contentPane.emptyText() }).Style(design.EmptyStateText)
	})
}

// mixedTabs 是主页混合搜索结果顶部的类别切换条，同时注册 Tab 与
// Shift+Tab 在应用、文件、窗口三个来源之间正向/反向循环。只在混合
// 结果视图挂载期间生效；输入 `>` 进入工具选择时不显示类别切换条。
func (contentPane *ContentPane) mixedTabs() {
	ui.Show(contentPane.mixedTabsShown, func() {
		ui.Row().Style(design.MixedTabs).Children(func() {
			ui.Shortcut(0, ui.KeyTab, contentPane.nextMixedSection)
			ui.Shortcut(ui.Shift, ui.KeyTab, contentPane.previousMixedSection)
			// 存在文件过滤条件时只显示文件结果，应用与窗口标签都不出现。
			ui.Show(func() bool { return !contentPane.hasFilters() }, func() {
				contentPane.mixedTab(launcher.SectionApps, icons.Apps, locales.MixedApps(), contentPane.mixedApps)
			})
			contentPane.mixedTab(launcher.SectionFiles, icons.Files, locales.MixedFiles(), contentPane.mixedFiles)
			ui.Show(func() bool { return !contentPane.hasFilters() }, func() {
				contentPane.mixedTab(launcher.SectionWindows, icons.Window, locales.MixedWindows(), contentPane.mixedWindows)
			})
		})
	})
}

// mixedTab 是类别切换条中的一个可点击标签，显示名称和结果数量。
func (contentPane *ContentPane) mixedTab(section launcher.SearchSection, icon *ui.SVG, label string, count *ui.Signal[[]launcher.ContentItem]) {
	ui.Box().
		Style(design.MixedTab, style.Dynamic(func() style.Attr {
			if contentPane.pageState.Get().Section == section {
				return design.MixedTabActive
			}
			return style.Attr{}
		})).
		Label(label).
		OnClick(func() {
			contentPane.chooseMixedSection(section)
		}).
		Children(func() {
			ui.Icon(icon).Style(design.MixedTabIcon)
			ui.Text(func() string {
				n := 0
				if count != nil {
					n = len(count.Get())
				}
				return fmt.Sprintf("%s (%d)", label, n)
			})
		})
}

// mixedSections 是 Tab 循环的顺序；存在文件过滤条件时只有文件类别，
// nextMixedSection/previousMixedSection 都不会切换。
var mixedSections = []launcher.SearchSection{
	launcher.SectionApps,
	launcher.SectionFiles,
	launcher.SectionWindows,
}

// nextMixedSection 处理 Tab：切换到下一个结果分类。
func (contentPane *ContentPane) nextMixedSection() {
	contentPane.cycleMixedSection(1)
}

// previousMixedSection 处理 Shift+Tab：切换到上一个结果分类。
func (contentPane *ContentPane) previousMixedSection() {
	contentPane.cycleMixedSection(-1)
}

func (contentPane *ContentPane) cycleMixedSection(delta int) {
	page := contentPane.pageState.Peek()
	if page.Kind != launcher.PageHomeSearch || contentPane.hasFiltersPeek() || contentPane.toolSearchPeek() {
		return
	}
	index := slices.Index(mixedSections, page.Section)
	if index < 0 {
		index = 0
	}
	next := mixedSections[(index+delta+len(mixedSections))%len(mixedSections)]
	contentPane.chooseMixedSection(next)
}

// chooseMixedSection 请求 app 切换混合搜索类别；切换后把焦点还给输入框，
// 保证鼠标点标签不会让输入框失焦。
func (contentPane *ContentPane) chooseMixedSection(section launcher.SearchSection) {
	page := contentPane.pageState.Peek()
	if page.Kind != launcher.PageHomeSearch || page.Section == section || contentPane.toolSearchPeek() {
		return
	}
	if section != launcher.SectionFiles && contentPane.hasFiltersPeek() {
		return
	}
	if contentPane.selectMixedSection != nil {
		contentPane.selectMixedSection(section)
	} else {
		page.Section = section
		contentPane.pageState.Set(page)
	}
	if contentPane.refocus != nil {
		contentPane.refocus()
	}
}

// homeGridView 建立主页网格视图，支持四向选择、拖放排序和单击启动。
func (contentPane *ContentPane) homeGridView() {
	contentPane.list = nil
	grid := ui.GridView(
		contentPane.visibleItems,
		func(item launcher.ContentItem) launcher.ItemId { return item.Id },
		contentPane.homeGridCell,
	).
		CellSize(design.HomeGridCellWidth, design.HomeGridCellHeight).
		Select(contentPane.selected).
		OnActivate(contentPane.activateItem).
		ItemLabel(func(item launcher.ContentItem) string { return item.Name }).
		Style(design.HomeGrid)
	if contentPane.reorderActions != nil {
		grid.Reorder(contentPane.reorderActions)
	}
	// 网格自身的选中单元格已经有强调色反馈，不再画包裹整个网格的焦点环。
	grid.FocusRing(false)
	grid.OnKey(contentPane.homeGridKey)
	contentPane.grid = grid
	contentPane.watchScrollSelected()
}

// homeGridCell 是主页网格的一个单元格：图标和名称，单击立即激活，
// 右键菜单与列表行一致。
func (contentPane *ContentPane) homeGridCell(contentItem launcher.ContentItem, row ui.ListRow) {
	// GridView 的尾行空位没有单元格的 6px 内边距，真实单元格若保留该
	// 内边距会多出 12px 的弹性基准宽度，导致最后一行列宽被拉宽。把内边距
	// 移到 HomeCell 内容层，单元格本身保持无内边距，所有列宽就一致了。
	row.Element().Style(style.Padding(0)).OnClick(func() { contentPane.activateItem(contentItem) })
	contentPane.attachContextMenu(contentItem, row)
	ui.Column().Style(design.HomeCell).Children(func() {
		contentPane.homeCellIcon(contentItem)
		if len(contentItem.Highlights) > 0 {
			ui.Spans(highlightSpans(contentItem.Name, contentItem.Highlights)).Style(design.HomeCellName)
		} else {
			ui.Text(contentItem.Name).Style(design.HomeCellName)
		}
	})
}

// homeCellIcon 在网格单元格里显示图标，优先使用异步图标信号。
func (contentPane *ContentPane) homeCellIcon(contentItem launcher.ContentItem) {
	if contentItem.IconKey == "" || contentPane.icon == nil {
		iconElement(contentItem.Icon, contentItem.IconColor, design.HomeCellIcon)
		return
	}
	sig := contentPane.icon(contentItem.IconKey)
	if sig == nil {
		iconElement(contentItem.Icon, contentItem.IconColor, design.HomeCellIcon)
		return
	}
	ui.Image(func() ui.ImageSource {
		if src := sig.Get(); src != nil {
			return src
		}
		return icons.Apps
	}).Style(design.HomeCellIcon)
}

// homeGridKey 是叠加在 GridView 之上的按键处理：Esc 回输入框；在第一行
// 按 ↑ 回输入框。其余按键返回 false 交给 GridView 做四向选择。
func (contentPane *ContentPane) homeGridKey(k ui.KeyEvent) bool {
	if k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyEscape:
		contentPane.focusInput()
		return true
	case ui.KeyUp:
		items := contentPane.visibleItems()
		if len(items) == 0 {
			return false
		}
		index := slices.IndexFunc(items, func(item launcher.ContentItem) bool {
			return item.Id == contentPane.selected.Peek()
		})
		if index < 0 {
			return false
		}
		// GridView 不导出当前列数；按它的布局公式用内容宽度、最小格宽
		// 和间距计算，选中项索引小于列数即在第一行。
		if index < contentPane.homeGridColumns() {
			contentPane.focusInput()
			return true
		}
	}
	return false
}

// homeGridColumns 根据网格布局参数计算当前列数。
func (contentPane *ContentPane) homeGridColumns() int {
	if contentPane.grid == nil || !contentPane.grid.Valid() {
		return 1
	}
	width := contentPane.grid.Bounds().W - 2*design.HomeGridPadding
	cols := int(math.Floor(float64((width + design.HomeGridGap) / (design.HomeGridCellWidth + design.HomeGridGap))))
	return max(cols, 1)
}

// homeListView 建立主页列表视图，沿用旧列表的交互并支持拖放排序。
func (contentPane *ContentPane) homeListView() {
	contentPane.grid = nil
	contentPane.newList(contentPane.rowContent, true)
	contentPane.watchScrollSelected()
	contentPane.watchLoadMore()
}

// resultListView 建立混合搜索结果和显式模式的普通结果列表，不支持拖放。
// 选中文件条目时使用左右分栏：左侧列表，右侧当前选中文件的预览。
func (contentPane *ContentPane) resultListView() {
	contentPane.grid = nil
	ui.Show(contentPane.showingFileSplit, func() {
		ui.Row().Style(design.ClipboardSplit).Children(func() {
			ui.Column().Style(design.ClipboardListColumn).Children(func() {
				contentPane.newList(contentPane.rowContent, false)
				contentPane.watchScrollSelected()
				contentPane.watchLoadMore()
			})
			ui.Box().Style(design.ClipboardDivider)
			contentPane.filePreviewView()
		})
	}, func() {
		contentPane.newList(contentPane.rowContent, false)
		contentPane.watchScrollSelected()
		contentPane.watchLoadMore()
	})
}

// newList 建立通用的虚拟化结果列表；reorder 为真时启用主页项拖放排序。
func (contentPane *ContentPane) newList(row func(launcher.ContentItem, ui.ListRow), reorder bool) *ui.ListElement[launcher.ContentItem, launcher.ItemId] {
	list := ui.List(
		contentPane.visibleItems,
		func(item launcher.ContentItem) launcher.ItemId { return item.Id },
		row,
	).
		Select(contentPane.selected).
		OnActivate(contentPane.activateItem).
		RowLabel(func(item launcher.ContentItem) string { return item.Name }).
		// SelectionColor 会重建行的样式，必须先于 RowStyle：否则
		// 它会把 design.Row 丢掉，行方向等布局属性一起丢失。
		SelectionColor(design.RowSelected).
		RowStyle(design.Row).
		RowHeight(contentPane.dataRowHeight(contentPane.pageState.Peek())).
		Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Gap(design.SpaceXS))
	if reorder && contentPane.reorderActions != nil {
		list.Reorder(contentPane.reorderActions)
	}
	// 内容超出时一直显示滚动条，方便看出当前浏览位置。
	list.KeepScrollbars(true)
	// 列表的选中行已经有独立背景，不再画包裹整个列表的焦点环。
	list.FocusRing(false)
	contentPane.list = list
	return list
}

// filterSettingsShown 报告内容区顶部是否显示过滤设置面板。面板只在可
// 使用文件过滤条件的页面出现，且添加表单打开时让位。
func (contentPane *ContentPane) filterSettingsShown() bool {
	if contentPane.filtersOpen == nil || !contentPane.filtersOpen.Get() {
		return false
	}
	if contentPane.addingShown() || contentPane.bookmarkFormShown() || contentPane.toolSearchShown() {
		return false
	}
	switch contentPane.pageState.Get().Kind {
	case launcher.PageHome, launcher.PageHomeSearch, launcher.PageFiles:
		return true
	default:
		return false
	}
}

// mixedTabsShown 报告是否显示混合搜索的类别切换条；工具查询时不显示。
func (contentPane *ContentPane) mixedTabsShown() bool {
	return !contentPane.toolSearchShown()
}

// toolSearchShown 是工具查询（`>` 开头）的绑定版本。
func (contentPane *ContentPane) toolSearchShown() bool {
	return launcher.IsToolQuery(contentPane.query.Get())
}

// toolSearchPeek 是工具查询的 Peek 版本，供事件处理器使用。
func (contentPane *ContentPane) toolSearchPeek() bool {
	return launcher.IsToolQuery(contentPane.query.Peek())
}

// dataRowHeight 返回当前页面列表使用的固定行高。应用、动作和剪贴板行
// 只有一行文本；文件与窗口结果额外显示路径/进程名，需要更高的固定行高。
// 主页混合搜索下的工具选择项带说明文本，同样使用文件行高；进入具体
// 工具后结果只有一行，使用普通行高。
func (contentPane *ContentPane) dataRowHeight(page launcher.PageState) float32 {
	if page.Kind == launcher.PageFiles || page.Kind == launcher.PageWindows {
		return design.RowFileHeight
	}
	if page.Kind == launcher.PageHomeSearch {
		if contentPane.toolSearchPeek() {
			return design.RowFileHeight
		}
		if page.Section == launcher.SectionFiles || page.Section == launcher.SectionWindows {
			return design.RowFileHeight
		}
		return design.RowMinHeight
	}
	if page.Kind == launcher.PageTools {
		if page.Tool != "" {
			return design.RowMinHeight
		}
		return design.RowFileHeight
	}
	return design.RowMinHeight
}

// showingFileResults 报告当前显示的是否是文件结果列表。
func (contentPane *ContentPane) showingFileResults() bool {
	page := contentPane.pageState.Get()
	return page.Kind == launcher.PageFiles ||
		(page.Kind == launcher.PageHomeSearch && page.Section == launcher.SectionFiles)
}

// showingFileSplit 报告是否使用文件列表加右侧预览的分栏布局。只有当前
// 页面是文件结果且选中项是真正的文件条目时才分栏；选中合成的小工具结果
// 时退化为单栏列表，避免右侧出现空白预览列。
func (contentPane *ContentPane) showingFileSplit() bool {
	if !contentPane.showingFileResults() {
		return false
	}
	selected := contentPane.selected.Get()
	for _, item := range contentPane.visibleItems() {
		if selected == "" || item.Id == selected {
			return strings.HasPrefix(string(item.Id), "file:") && item.Path != ""
		}
	}
	return false
}

// watchLoadMore 在虚拟列表滚到末尾且还有更多文件结果时加载下一页。
func (contentPane *ContentPane) watchLoadMore() {
	if contentPane.list == nil || contentPane.loadMore == nil || contentPane.filesHasMore == nil {
		return
	}
	ui.Watch(
		func() bool {
			if contentPane.list == nil || !contentPane.list.Valid() || !contentPane.filesHasMore.Get() {
				return false
			}
			if !contentPane.showingFileResults() {
				return false
			}
			return contentPane.list.AtEnd()
		},
		func(atEnd, _ bool) {
			if atEnd {
				contentPane.requestLoadMore()
			}
		},
	)
}

// requestLoadMore 在当前列表仍允许加载下一页时请求一次，避免滚动和
// 行挂载同时触发多页。
func (contentPane *ContentPane) requestLoadMore() {
	if contentPane.loadingMore || contentPane.loadMore == nil || contentPane.filesHasMore == nil {
		return
	}
	if !contentPane.filesHasMore.Peek() || !contentPane.showingFileResults() {
		return
	}
	contentPane.loadingMore = true
	contentPane.loadMore()
}

// watchScrollSelected 在选中项变化时把它滚进视野；默认只在看不见时滚动，
// 可见的行不动。
func (contentPane *ContentPane) watchScrollSelected() {
	ui.Watch(
		func() int {
			return slices.IndexFunc(contentPane.visibleItems(), func(item launcher.ContentItem) bool {
				return item.Id == contentPane.selected.Get()
			})
		},
		func(index, _ int) {
			if index < 0 {
				return
			}
			if contentPane.list != nil && contentPane.list.Valid() {
				contentPane.list.ScrollTo(index, 0, design.MotionScroll)
			}
			if contentPane.grid != nil && contentPane.grid.Valid() {
				contentPane.grid.ScrollTo(index, 0, design.MotionScroll)
			}
		},
	)
}

// navigateDown 处理窗口级 ↓：主页网格模式进入网格，其余页面移动列表选中项。
func (contentPane *ContentPane) navigateDown() {
	if contentPane.isHomeGrid() {
		if contentPane.grid != nil && contentPane.grid.Valid() {
			contentPane.grid.Focus()
		}
		return
	}
	contentPane.moveSelection(1)
}

// navigateUp 处理窗口级 ↑：主页网格模式下输入框聚焦时不响应；其余页面
// 移动列表选中项。网格聚焦时由 homeGridKey 和 GridView 自己处理。
func (contentPane *ContentPane) navigateUp() {
	if contentPane.isHomeGrid() {
		return
	}
	contentPane.moveSelection(-1)
}

// focusInput 把焦点交还搜索框；refocus 为空时什么也不做。
func (contentPane *ContentPane) focusInput() {
	if contentPane.refocus != nil {
		contentPane.refocus()
	}
}

// addingShown 报告是否展示添加搜索引擎表单。
func (contentPane *ContentPane) addingShown() bool {
	return contentPane.adding != nil && contentPane.adding.Get() && contentPane.addEngine != nil
}

// bookmarkFormShown 报告是否展示添加书签表单。
func (contentPane *ContentPane) bookmarkFormShown() bool {
	return contentPane.addingBookmark != nil && contentPane.addingBookmark.Get() && contentPane.addBookmark != nil
}

// isHomeSearch 报告当前是否展示主页混合搜索结果。
func (contentPane *ContentPane) isHomeSearch() bool {
	return contentPane.pageState.Get().Kind == launcher.PageHomeSearch
}

// isHomeGrid 报告主页根页面是否使用网格布局。
func (contentPane *ContentPane) isHomeGrid() bool {
	if contentPane.pageState.Get().Kind != launcher.PageHome {
		return false
	}
	return contentPane.homeLayout != nil && contentPane.homeLayout.Get() == launcher.HomeLayoutGrid
}

// isHomeList 报告主页根页面是否使用列表布局。
func (contentPane *ContentPane) isHomeList() bool {
	if contentPane.pageState.Get().Kind != launcher.PageHome {
		return false
	}
	return contentPane.homeLayout == nil || contentPane.homeLayout.Get() != launcher.HomeLayoutGrid
}

// visibleItems 返回当前展示的条目：主页根显示动作项+书签；主页混合搜索
// 显示当前类别的结果；显式模式按各自规则返回结果或空。
func (contentPane *ContentPane) visibleItems() []launcher.ContentItem {
	page := contentPane.pageState.Get()
	switch page.Kind {
	case launcher.PageHome:
		return contentPane.actions.Get()
	case launcher.PageHomeSearch:
		switch page.Section {
		case launcher.SectionFiles:
			if contentPane.mixedFiles == nil {
				return nil
			}
			return contentPane.mixedFiles.Get()
		case launcher.SectionWindows:
			if contentPane.mixedWindows == nil {
				return nil
			}
			return contentPane.mixedWindows.Get()
		default:
			if contentPane.mixedApps == nil {
				return nil
			}
			return contentPane.mixedApps.Get()
		}
	case launcher.PageApps, launcher.PageWindows, launcher.PageClipboard, launcher.PageTools:
		return contentPane.results.Get()
	case launcher.PageFiles:
		if contentPane.query.Get() != "" || contentPane.hasFilters() {
			return contentPane.results.Get()
		}
		return nil
	default:
		return nil
	}
}

// hasFilters 是文件过滤条件是否存在的绑定，订阅过滤条件信号。
func (contentPane *ContentPane) hasFilters() bool {
	return contentPane.filters != nil && len(contentPane.filters.Get()) > 0
}

func (contentPane *ContentPane) hasFiltersPeek() bool {
	return contentPane.filters != nil && len(contentPane.filters.Peek()) > 0
}

// isClipboardMode 报告当前是否为剪贴板历史模式；该模式使用左右分栏布局。
func (contentPane *ContentPane) isClipboardMode() bool {
	return contentPane.pageState.Get().Kind == launcher.PageClipboard
}

// loadingApps 报告是否正在加载应用结果：应用模式，或主页混合搜索当前
// 查看应用结果时。
func (contentPane *ContentPane) loadingApps() bool {
	if !contentPane.loading.Get() || len(contentPane.visibleItems()) != 0 {
		return false
	}
	page := contentPane.pageState.Get()
	return page.Kind == launcher.PageApps ||
		(page.Kind == launcher.PageHomeSearch && page.Section == launcher.SectionApps)
}

// loadingFiles 报告文件索引是否仍在构建，此时文件结果视图显示索引提示。
func (contentPane *ContentPane) loadingFiles() bool {
	if contentPane.filesLoading == nil || !contentPane.filesLoading.Get() || len(contentPane.visibleItems()) != 0 {
		return false
	}
	return contentPane.showingFileResults()
}

// fileError 返回文件索引的错误码；非文件结果视图或没有错误时为空。
func (contentPane *ContentPane) fileError() string {
	if contentPane.filesError == nil || contentPane.filesError.Get() == "" {
		return ""
	}
	if !contentPane.showingFileResults() {
		return ""
	}
	return contentPane.filesError.Get()
}

// webTyping 报告网页模式正在输入关键词。此时按 Enter 直接搜索，内容区
// 显示按 Enter 搜索的提示。
func (contentPane *ContentPane) webTyping() bool {
	return contentPane.pageState.Get().Kind == launcher.PageWeb &&
		strings.TrimSpace(contentPane.query.Get()) != ""
}

// emptyStateShown 报告是否显示空态：加载中、网页模式正在输入或有查询但
// 没有任何条目时。
func (contentPane *ContentPane) emptyStateShown() bool {
	return contentPane.loadingApps() || len(contentPane.visibleItems()) == 0
}

// emptyIcon 是空态的图标：加载应用时用应用图标，网页模式用搜索引擎图标，
// 其余用当前页面或搜索。颜色只作用于 SVG 图标。
func (contentPane *ContentPane) emptyIcon() (ui.ImageSource, style.Color) {
	if contentPane.loadingApps() {
		return icons.Apps, style.Color{}
	}
	if contentPane.loadingFiles() || contentPane.fileError() != "" {
		return icons.Files, style.Color{}
	}
	if contentPane.webTyping() {
		engine := launcher.FindSearchEngine(contentPane.engines.Get(), contentPane.searchEngine.Get())
		return engine.Icon, engine.IconColor
	}
	page := contentPane.pageState.Get()
	if page.Kind == launcher.PageTools {
		if page.Tool != "" {
			if tool, ok := launcher.FindTool(page.Tool); ok {
				return tool.Icon, style.Color{}
			}
		}
		return icons.Tools, style.Color{}
	}
	if contentPane.query.Get() == "" {
		return launcher.ModeIcon(page.Kind), style.Color{}
	}
	return icons.Search, style.Color{}
}

// emptyText 是空态的提示文本。
func (contentPane *ContentPane) emptyText() string {
	page := contentPane.pageState.Get()
	switch {
	case contentPane.loadingApps():
		return locales.LoadingApps()
	case contentPane.loadingFiles():
		return locales.FilesIndexing()
	case contentPane.fileError() == files.ErrorAccessDenied:
		return locales.FilesNeedAdmin()
	case contentPane.fileError() != "":
		return locales.FilesIndexFailed()
	case contentPane.webTyping():
		engine := launcher.FindSearchEngine(contentPane.engines.Get(), contentPane.searchEngine.Get())
		return locales.WebSearchHint(engine.Name)
	case page.Kind == launcher.PageHomeSearch:
		return locales.NoResults()
	case page.Kind == launcher.PageTools:
		if page.Tool != "" {
			if strings.TrimSpace(contentPane.query.Get()) == "" {
				if hint := launcher.ToolHint(page.Tool); hint != "" {
					return hint
				}
			}
			return locales.ToolNoResult()
		}
		return locales.NoResults()
	case contentPane.query.Get() == "":
		if contentPane.isClipboardMode() {
			return locales.ClipboardEmpty()
		}
		if page.Kind == launcher.PageApps || page.Kind == launcher.PageWindows {
			return locales.NoResults()
		}
		return locales.TypeToSearch()
	default:
		return locales.NoResults()
	}
}

// ActivateSelected 激活当前选中项，供输入框的 Enter 调用。
func (contentPane *ContentPane) ActivateSelected() {
	selected := contentPane.selected.Peek()
	for _, item := range contentPane.visibleItems() {
		if item.Id == selected {
			contentPane.activateItem(item)
			return
		}
	}
}

// activateItem 把行的激活交给 app；app 决定是启动应用还是执行其他动作。
func (contentPane *ContentPane) activateItem(item launcher.ContentItem) {
	if contentPane.activate != nil {
		contentPane.activate(item)
	}
}

// SelectedItem 返回当前选中的可见条目；没有选中或列表为空时返回 false。
// 它读取信号，适合在绑定或事件处理器里调用。
func (contentPane *ContentPane) SelectedItem() (launcher.ContentItem, bool) {
	selected := contentPane.selected.Get()
	for _, item := range contentPane.visibleItems() {
		if item.Id == selected {
			return item, true
		}
	}
	return launcher.ContentItem{}, false
}

// moveSelection 把选中项移动 delta 格（+1 向下，-1 向上）。没有选中项时
// 向下选第一项、向上选最后一项，到两端后环绕。
func (contentPane *ContentPane) moveSelection(delta int) {
	items := contentPane.visibleItems()
	if len(items) == 0 {
		return
	}
	next := 0
	if i := slices.IndexFunc(items, func(item launcher.ContentItem) bool {
		return item.Id == contentPane.selected.Peek()
	}); i >= 0 {
		next = (i + delta + len(items)) % len(items)
	} else if delta < 0 {
		next = len(items) - 1
	}
	contentPane.selected.Set(items[next].Id)
	// 键盘接近列表末尾时提前加载下一页，不等真正滚到最后一行。
	if contentPane.showingFileResults() && contentPane.filesHasMore != nil && contentPane.filesHasMore.Peek() &&
		contentPane.loadMore != nil && next >= len(items)-50 {
		contentPane.requestLoadMore()
	}
}

// rowContent 是一行：左侧图标，中间名称与路径，右侧更新时间与大小。
// 路径为空时不显示；Size 为 -1、时间为零值时不显示对应项。行的外框、
// 内边距、hover 与选中底色由 List 的 RowStyle 负责。
func (contentPane *ContentPane) rowContent(contentItem launcher.ContentItem, row ui.ListRow) {
	// 单击与 Enter/双击走同一个激活入口。
	row.Element().OnClick(func() { contentPane.activateItem(contentItem) })
	contentPane.attachContextMenu(contentItem, row)
	contentPane.rowIcon(contentItem)
	ui.Column().Style(design.RowBody).Children(func() {
		if len(contentItem.Highlights) > 0 {
			ui.Spans(highlightSpans(contentItem.Name, contentItem.Highlights)).Style(design.RowTitle)
		} else {
			ui.Text(contentItem.Name).Style(design.RowTitle)
		}
		if path := strings.TrimSpace(contentItem.Path); path != "" {
			ui.Text(path).Style(design.RowDetail)
		}
	})
	if contentItem.Size >= 0 || !contentItem.LatestTime.IsZero() {
		ui.Column().Style(design.RowMeta).Children(func() {
			if !contentItem.LatestTime.IsZero() {
				ui.Text(formatTime(contentItem.LatestTime)).Style(design.RowMetaText)
			}
			if contentItem.Size >= 0 {
				ui.Text(formatSize(contentItem.Size)).Style(design.RowMetaText)
			}
		})
	}
}

// rowIcon 优先显示异步图标：行第一次出现时才创建该键的图标信号并开始
// 加载，图片到达前用应用图标占位。静态图标按 IconColor 上色，位图保留
// 自身颜色。
func (contentPane *ContentPane) rowIcon(contentItem launcher.ContentItem) {
	if contentItem.IconKey == "" || contentPane.icon == nil {
		contentIcon(contentItem.Icon, contentItem.IconColor)
		return
	}
	// List 只构建可见行，所以这里也只创建和加载真正会显示的图标信号。
	sig := contentPane.icon(contentItem.IconKey)
	if sig == nil {
		contentIcon(contentItem.Icon, contentItem.IconColor)
		return
	}
	ui.Image(func() ui.ImageSource {
		if src := sig.Get(); src != nil {
			return src
		}
		return icons.Apps
	}).Style(design.RowIcon)
}

// formatTime 按时间自身的时区显示到分钟。
func formatTime(t time.Time) string {
	return t.Format("2006-01-02 15:04")
}

// formatSize 以 1024 为进制把字节数格式化为 B、KB、MB 等，保留一位小数。
func formatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for m := size / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGTPE"[exp])
}
