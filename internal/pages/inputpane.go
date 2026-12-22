// Package pages 保存启动器的原生界面页面。
package pages

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"koi/internal/design"
	"koi/internal/files"
	"koi/internal/icons"
	"koi/internal/launcher"
	"koi/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// InputPane 是搜索栏：页面图标、查询输入框，以及网页模式下的搜索引擎
// 选择器。查询、页面状态、引擎列表与选中引擎都由 app 的信号驱动。
type InputPane struct {
	// input 是搜索输入框本身，保存它以便窗口显示时聚焦、隐藏时直接清空
	// 编辑器里的文本，而不只依赖信号绑定。
	input          *ui.TextInputElement
	query          *ui.Signal[string]
	pageState      *ui.Signal[launcher.PageState]
	filters        *ui.Signal[[]files.Filter]
	filtersOpen    *ui.Signal[bool]
	searchEngine   *ui.Signal[string]
	engines        *ui.Signal[[]launcher.SearchEngine]
	adding         *ui.Signal[bool]
	addingBookmark *ui.Signal[bool]
	// onAddEngine 打开添加搜索引擎表单；onCancelAdd 关闭它。
	onAddEngine         func()
	onCancelAdd         func()
	onCancelAddBookmark func()
	// onSubmit 是 Enter 的处理函数，由 app 决定当前模式要做什么。
	onSubmit func()
	// onExit 是主页根页面且查询为空时退出启动器的行为。
	onExit func()
	// parsing 标记正在移除已识别的语法 token，避免 OnChange 重入。
	parsing bool
}

// NewInputPane 连接 app 持有的查询、页面状态和搜索引擎信号，并接收 Enter
// 的处理函数。
func NewInputPane(
	query *ui.Signal[string],
	pageState *ui.Signal[launcher.PageState],
	filters *ui.Signal[[]files.Filter],
	filtersOpen *ui.Signal[bool],
	searchEngine *ui.Signal[string],
	engines *ui.Signal[[]launcher.SearchEngine],
	adding *ui.Signal[bool],
	addingBookmark *ui.Signal[bool],
	onAddEngine func(),
	onCancelAdd func(),
	onCancelAddBookmark func(),
	onSubmit func(),
	onExit func(),
) *InputPane {
	return &InputPane{
		query:               query,
		pageState:           pageState,
		filters:             filters,
		filtersOpen:         filtersOpen,
		searchEngine:        searchEngine,
		engines:             engines,
		adding:              adding,
		addingBookmark:      addingBookmark,
		onAddEngine:         onAddEngine,
		onCancelAdd:         onCancelAdd,
		onCancelAddBookmark: onCancelAddBookmark,
		onSubmit:            onSubmit,
		onExit:              onExit,
	}
}

// View 是搜索栏：左侧是返回箭头（显式搜索模式时）与页面图标（工具模式下
// 是具体工具标签和竖线分隔），中间是输入框，输入框右侧在可过滤页面显示
// 过滤设置按钮，网页模式下还有搜索引擎选择器。输入框始终保持焦点，
// ↑/↓ 由 ContentPane 的窗口快捷键处理。
func (inputPane *InputPane) View() ui.Element {
	return ui.Column().
		Style(design.SearchArea).
		Children(func() {
			ui.Row().
				Style(design.SearchBar).
				Children(func() {
					ui.Row().Style(design.SearchPrefix).Children(func() {
						ui.Show(inputPane.showsBack, func() {
							ui.Icon(icons.Back).
								Style(design.SearchIcon, style.Cursor(style.CursorPointer)).
								OnClick(func() {
									// 表单打开时，返回先取消添加，而不是切回主页后
									// 把表单留在原处。
									if inputPane.formOpen() {
										inputPane.cancelForm()
										return
									}
									// 工具模式的参数属于当前工具，返回主页时先清空参数，
									// 避免它被当成主页混合搜索关键词。
									if inputPane.pageState.Peek().Kind == launcher.PageTools {
										inputPane.Clear()
									}
									if inputPane.filtersOpen != nil {
										inputPane.filtersOpen.Set(false)
									}
									// 返回主页时清除文件过滤条件；如果输入框里还有查询，
									// app 的页面状态联动会把它转成主页混合搜索结果。
									inputPane.clearFilters()
									inputPane.pageState.Set(launcher.PageState{Kind: launcher.PageHome})
								})
						})
						ui.Show(inputPane.isActiveTool, func() {
							ui.Dynamic(func() {
								tool, ok := inputPane.activeToolDef()
								if !ok {
									return
								}
								ui.Row().Style(design.SearchToolChip).Children(func() {
									ui.Icon(tool.Icon).Style(design.SearchToolChipIcon)
									ui.Text(tool.Name).Style(design.SearchToolChipText)
								})
							})
							ui.Text("|").Style(design.SearchToolSeparator)
						}, func() {
							ui.Icon(inputPane.modeIcon).Style(design.SearchIcon)
						})
					})
					inputPane.input = ui.TextInput(inputPane.query).
						Placeholder(inputPane.placeholder).
						OnSubmit(func() {
							if inputPane.formOpen() {
								return
							}
							if inputPane.onSubmit != nil {
								inputPane.onSubmit()
							}
						})
					inputPane.input.OnChange(inputPane.handleChange)
					inputPane.input.OnTextKey(inputPane.handleTextKey)
					inputPane.input.Label(locales.Search)
					inputPane.input.Style(design.SearchInput, style.Dynamic(func() style.Attr {
						// 添加表单打开时搜索框只读，不再显示文本光标，避免看起来可编辑。
						if inputPane.formOpenGet() {
							return style.Cursor(style.CursorDefault)
						}
						return style.Attr{}
					}))
					// 添加表单打开时，搜索框只读，用户不能继续输入关键词。
					inputPane.input.ReadOnly(inputPane.formOpenGet)
					// 过滤设置按钮位于输入框右侧；工具模式下隐藏，网页模式由
					// 搜索引擎选择器取代。
					ui.Show(inputPane.showsFilterButton, func() {
						ui.Row().
							Style(design.SearchFilterButton, style.Dynamic(func() style.Attr {
								if inputPane.filtersHighlighted() {
									return design.SearchFilterButtonActive
								}
								return style.Attr{}
							})).
							Label(locales.FilterSettings()).
							OnClick(inputPane.toggleFilterSettings).
							Children(func() {
								ui.Icon(icons.Filter).Style(design.SearchFilterButtonIcon, style.Dynamic(func() style.Attr {
									if inputPane.filtersHighlighted() {
										return style.TextColor(design.Accent)
									}
									return style.Attr{}
								}))
								ui.Show(func() bool { return inputPane.filterCount() > 0 }, func() {
									ui.Box().Style(design.SearchFilterBadge).Children(func() {
										ui.Text(func() string { return strconv.Itoa(inputPane.filterCount()) }).
											Style(design.SearchFilterBadgeText)
									})
								})
							})
					})
					// Base64 工具在输入框右侧显示编码/解码切换控件。
					ui.Show(inputPane.isBase64Tool, func() {
						ui.Row().Style(design.SearchToolMode).Children(func() {
							inputPane.base64ModeOption(launcher.ToolModeEncode, locales.ToolBase64Encode())
							inputPane.base64ModeOption(launcher.ToolModeDecode, locales.ToolBase64Decode())
						})
					})
					// Escape 由窗口快捷键处理：输入框先拿到它，若输入框不消费，
					// 搜索模式选择器之类的浮层会先关闭，最后才轮到这里的逻辑。
					ui.Shortcut(0, ui.KeyEscape, inputPane.escape)
					ui.Show(inputPane.isWebSearchMode, func() {
						inputPane.searchEngineSelect()
					})
				})
			ui.Show(inputPane.hasFilters, func() {
				inputPane.filterRow()
			})
		})
}

// searchEngineSelect 是网页模式下的搜索引擎选择器。选项关闭时把焦点还给
// 输入框，保证选完引擎可以直接继续输入。
func (inputPane *InputPane) searchEngineSelect() ui.Element {
	// open 由选择器在展开和关闭时写入，下面的 Watch 用关闭时机恢复焦点。
	open := ui.NewSignal(false)
	// 选中值存的是引擎 Id 而不是展示名，所以用无外观的 SelectBase
	// 自己渲染图标、名称和箭头。
	selectParts := ui.SelectBaseOpen(inputPane.searchEngine, open)
	// 触发器绑定 searchEngine 信号：切换引擎后图标和名称一起更新。
	selectParts.Trigger.
		Label(locales.SearchEngine).
		Style(design.SearchEngineTrigger).
		Disabled(func() bool { return inputPane.adding != nil && inputPane.adding.Get() }).
		Children(func() {
			// Dynamic 跟着 searchEngine、engines 和 adding 重建：切换引擎、
			// 站点图标异步到达或打开添加表单时，图标和名称一起更新。
			ui.Dynamic(func() {
				if inputPane.adding != nil && inputPane.adding.Get() {
					ui.Icon(icons.Plus).Style(design.SearchEngineIcon, style.TextColor(design.Accent))
					ui.Text(locales.AddSearchEngine()).Style(design.SearchEngineText)
					return
				}
				engine := launcher.FindSearchEngine(inputPane.engines.Get(), inputPane.searchEngine.Get())
				iconElement(engine.Icon, engine.IconColor, design.SearchEngineIcon)
				ui.Text(engine.Name).Style(design.SearchEngineText)
			})
			ui.Icon(icons.ChevronDown).Style(design.SearchEngineChevron)
		})
	// 选项在展开时才构建；Item 的值是引擎 Id，选中后写回 searchEngine。
	selectParts.Popup(func(panel ui.Element) {
		panel.Style(design.SearchEngineMenu)
		// 菜单在打开时构建一次；之后的自定义引擎变更会在下一次打开时生效。
		for _, engine := range inputPane.engines.Peek() {
			selectParts.Item(engine.Id).
				Label(engine.Name).
				Style(design.SearchEngineOption).
				Children(func() {
					iconElement(engine.Icon, engine.IconColor, design.SearchEngineOptionIcon)
					ui.Text(engine.Name)
				})
		}
		// 新增入口不参与单选值；点击后关闭菜单并交给 app 打开表单。
		ui.Box().Style(design.SearchEngineDivider)
		ui.Row().Style(design.SearchEngineOption).
			OnClick(func() {
				open.Set(false)
				if inputPane.onAddEngine != nil {
					inputPane.onAddEngine()
				}
			}).
			Children(func() {
				ui.Icon(icons.Plus).Style(design.SearchEngineOptionIcon, style.TextColor(design.Accent))
				ui.Text(locales.AddSearchEngine())
			})
	})
	// 选项关闭时（选择完成或 Escape）把焦点还给输入框，选完可以继续打字。
	ui.Watch(
		func() bool { return open.Get() },
		func(isOpen, _ bool) {
			if !isOpen {
				inputPane.input.Focus()
			}
		},
	)
	return selectParts.Trigger
}

// formOpenGet 是给绑定读取的表单状态：任一添加表单打开时返回 true。
func (inputPane *InputPane) formOpenGet() bool {
	engine := inputPane.adding != nil && inputPane.adding.Get()
	bookmark := inputPane.addingBookmark != nil && inputPane.addingBookmark.Get()
	return engine || bookmark
}

// formOpen 报告任一添加表单是否打开，供事件处理器使用。
func (inputPane *InputPane) formOpen() bool {
	engine := inputPane.adding != nil && inputPane.adding.Peek()
	bookmark := inputPane.addingBookmark != nil && inputPane.addingBookmark.Peek()
	return engine || bookmark
}

// cancelForm 关闭当前打开的添加表单。
func (inputPane *InputPane) cancelForm() {
	if inputPane.adding != nil && inputPane.adding.Peek() {
		if inputPane.onCancelAdd != nil {
			inputPane.onCancelAdd()
		}
		return
	}
	if inputPane.addingBookmark != nil && inputPane.addingBookmark.Peek() && inputPane.onCancelAddBookmark != nil {
		inputPane.onCancelAddBookmark()
	}
}

// isWebSearchMode 报告当前是否为网页搜索模式；只有该模式显示引擎选择器。
func (inputPane *InputPane) isWebSearchMode() bool {
	return inputPane.pageState.Get().Kind == launcher.PageWeb
}

// placeholder 返回输入框的占位文本：工具模式显示当前工具的参数提示，网页
// 模式提示按 Enter 搜索，其余页面使用普通的搜索提示。它是一个绑定，
// 页面状态变化时随之更新。
func (inputPane *InputPane) placeholder() string {
	page := inputPane.pageState.Get()
	if page.Kind == launcher.PageTools && page.Tool != "" {
		if hint := launcher.ToolHintWithMode(page.Tool, page.ToolMode); hint != "" {
			return hint
		}
	}
	if inputPane.isWebSearchMode() {
		return locales.WebSearchPlaceholder()
	}
	return locales.Search()
}

// showsBack 报告当前是否为显式搜索模式；显式模式在页面图标左侧显示返回箭头。
func (inputPane *InputPane) showsBack() bool {
	return inputPane.pageState.Get().IsExplicitMode()
}

// isActiveTool 报告当前是否已经进入某个具体小工具的参数输入模式。
func (inputPane *InputPane) isActiveTool() bool {
	page := inputPane.pageState.Get()
	return page.Kind == launcher.PageTools && page.Tool != ""
}

// activeToolDef 返回当前具体工具的本地化定义；通常在 ui.Dynamic 绑定里
// 调用，页面状态变化时随工具切换重建标签。
func (inputPane *InputPane) activeToolDef() (launcher.ToolDef, bool) {
	page := inputPane.pageState.Get()
	if page.Kind != launcher.PageTools || page.Tool == "" {
		return launcher.ToolDef{}, false
	}
	return launcher.FindTool(page.Tool)
}

// isBase64Tool 报告当前是否处于 Base64 工具模式，供模式切换控件绑定使用。
func (inputPane *InputPane) isBase64Tool() bool {
	page := inputPane.pageState.Get()
	return page.Kind == launcher.PageTools && page.Tool == launcher.ToolBase64
}

// activeBase64Mode 返回当前 Base64 模式，空值按默认的编码处理。
func (inputPane *InputPane) activeBase64Mode() string {
	return launcher.NormalizeBase64Mode(inputPane.pageState.Get().ToolMode)
}

// base64ModeOption 是输入框右侧的一个 Base64 模式选项（编码/解码）。
func (inputPane *InputPane) base64ModeOption(mode, label string) {
	ui.Box().
		Style(design.SearchToolModeOption, style.Dynamic(func() style.Attr {
			if inputPane.isBase64Tool() && inputPane.activeBase64Mode() == mode {
				return design.SearchToolModeOptionActive
			}
			return style.Attr{}
		})).
		Label(label).
		OnClick(func() { inputPane.setBase64Mode(mode) }).
		Children(func() {
			ui.Text(label)
		})
}

// setBase64Mode 切换 Base64 工具的编码/解码模式并保留当前输入内容。
func (inputPane *InputPane) setBase64Mode(mode string) {
	normalized := launcher.NormalizeBase64Mode(mode)
	page := inputPane.pageState.Peek()
	if page.Kind != launcher.PageTools || page.Tool != launcher.ToolBase64 {
		return
	}
	if launcher.NormalizeBase64Mode(page.ToolMode) == normalized {
		inputPane.Focus()
		return
	}
	page.ToolMode = normalized
	inputPane.pageState.Set(page)
	inputPane.Focus()
}

// showsFilterButton 报告是否显示输入框右侧的过滤设置按钮。过滤条件只在
// 文件搜索模式生效，主页、混合搜索、工具模式与其它显式模式都不显示；
// 在文件搜索里输入 `>` 选择工具时也暂时隐藏。
func (inputPane *InputPane) showsFilterButton() bool {
	page := inputPane.pageState.Get()
	return page.Kind == launcher.PageFiles && !launcher.IsToolQuery(inputPane.query.Get())
}

// filterCount 返回当前过滤条件数量，供徽标绑定使用。
func (inputPane *InputPane) filterCount() int {
	if inputPane.filters == nil {
		return 0
	}
	return len(inputPane.filters.Get())
}

// filtersHighlighted 报告过滤按钮是否应使用强调色：面板展开或已配置条件。
func (inputPane *InputPane) filtersHighlighted() bool {
	open := inputPane.filtersOpen != nil && inputPane.filtersOpen.Get()
	return open || inputPane.filterCount() > 0
}

// toggleFilterSettings 切换过滤设置面板的展开状态；收起时把焦点还给
// 搜索输入框，展开时由面板里的输入框自动获得焦点。
func (inputPane *InputPane) toggleFilterSettings() {
	if inputPane.filtersOpen == nil {
		return
	}
	opening := !inputPane.filtersOpen.Peek()
	inputPane.filtersOpen.Set(opening)
	if !opening {
		inputPane.Focus()
	}
}

// modeIcon 返回当前页面对应的图标，未知页面回退到放大镜。
func (inputPane *InputPane) modeIcon() *ui.SVG {
	return launcher.ModeIcon(inputPane.pageState.Get().Kind)
}

// Focus 把键盘焦点交给搜索输入框；视图还没建立或元素已失效时什么也不做。
func (inputPane *InputPane) Focus() {
	if inputPane.input != nil && inputPane.input.Valid() {
		inputPane.input.Focus()
	}
}

// Clear 立即清空输入框的文本和查询信号。Escape 清空查询时直接改编辑器，
// 不依赖信号绑定下一帧才刷新。
func (inputPane *InputPane) Clear() {
	inputPane.query.Set("")
	if inputPane.input != nil && inputPane.input.Valid() {
		inputPane.input.ReplaceText(0, math.MaxInt, "")
	}
}

// filterRow 是搜索栏下方的过滤条件标记行；每个标记显示转化后的文案，
// 右侧的关闭按钮移除该条件。
func (inputPane *InputPane) filterRow() ui.Element {
	return ui.Row().Style(design.SearchFilters).Children(func() {
		ui.For(
			inputPane.filters,
			func(filter files.Filter) string { return filter.Raw },
			func(filter files.Filter) {
				label := searchFilterLabel(filter)
				ui.Row().Style(design.SearchFilterChip).Children(func() {
					ui.Text(label).Style(design.SearchFilterChipText)
					ui.Box().
						Style(design.SearchFilterClose).
						Label(label + " " + locales.SearchFilterRemove()).
						OnClick(func() { inputPane.removeFilter(filter.Raw) }).
						Children(func() {
							ui.Icon(icons.WindowClose).Style(design.SearchFilterCloseIcon)
						})
				})
			},
		)
	})
}

// searchFilterLabel 把过滤条件转成界面文案，不直接展示 ext: 之类的语法关键字。
func searchFilterLabel(filter files.Filter) string {
	switch filter.Kind {
	case files.FilterExt:
		value := strings.ToUpper(strings.ReplaceAll(filter.Value, ",", ", "))
		return locales.SearchFilterType() + " " + value
	case files.FilterIn:
		return locales.SearchFilterIn() + " " + filter.Value
	case files.FilterSize:
		return locales.SearchFilterSize() + " " + filter.Value
	case files.FilterDate:
		return locales.SearchFilterDate() + " " + searchFilterDateLabel(filter)
	case files.FilterDir:
		return locales.SearchFilterDir()
	case files.FilterFile:
		return locales.SearchFilterFile()
	case files.FilterExclude:
		return locales.SearchFilterExclude() + " " + filter.Value
	default:
		return filter.Value
	}
}

func searchFilterDateLabel(filter files.Filter) string {
	switch filter.Value {
	case "today":
		return locales.SearchFilterToday()
	case "yesterday":
		return locales.SearchFilterYesterday()
	case "week":
		return locales.SearchFilterWeek()
	case "month":
		return locales.SearchFilterMonth()
	}
	if filter.Days > 0 {
		return locales.SearchFilterDays(strconv.Itoa(filter.Days))
	}
	return filter.Value
}

// hasFilters 是标记行是否显示的绑定：只在文件搜索模式展示过滤条件标记，
// 输入 `>` 选择工具时让位给工具列表。
func (inputPane *InputPane) hasFilters() bool {
	if inputPane.pageState.Get().Kind != launcher.PageFiles || launcher.IsToolQuery(inputPane.query.Get()) {
		return false
	}
	return inputPane.filters != nil && len(inputPane.filters.Get()) > 0
}

func (inputPane *InputPane) hasFiltersPeek() bool {
	return inputPane.filters != nil && len(inputPane.filters.Peek()) > 0
}

// parsesFilters 报告当前页面是否把输入语法解析成文件过滤条件；只有文件
// 搜索模式生效，其他页面按普通文本搜索。
func (inputPane *InputPane) parsesFilters() bool {
	return inputPane.pageState.Peek().Kind == launcher.PageFiles
}

// handleChange 监听用户输入：首先识别 `>工具词 ` 形式，空格结束时进入
// 对应工具的参数输入模式；随后在可过滤页面识别过滤语法，把合法词从输入
// 文本移到标记里。未识别的词保持普通搜索。
func (inputPane *InputPane) handleChange() {
	if inputPane.parsing || inputPane.input == nil || !inputPane.input.Valid() {
		return
	}
	if inputPane.formOpen() || inputPane.input.Composing() {
		return
	}
	if inputPane.tryCommitTool() {
		return
	}
	if inputPane.filters == nil || !inputPane.parsesFilters() {
		return
	}
	start, end := inputPane.input.TextSelection()
	if start != end || start <= 0 {
		return
	}
	runes := []rune(inputPane.query.Peek())
	if start > len(runes) || runes[start-1] != ' ' {
		return
	}
	begin := start - 1
	for begin > 0 && runes[begin-1] != ' ' {
		begin--
	}
	filter, ok := files.ParseFilterToken(string(runes[begin : start-1]))
	if !ok {
		return
	}
	inputPane.parsing = true
	inputPane.input.ReplaceText(begin, start, "")
	inputPane.parsing = false
	current := inputPane.filters.Peek()
	for _, existing := range current {
		if existing.Equal(filter) {
			return
		}
	}
	inputPane.filters.Set(append(slices.Clone(current), filter))
}

// tryCommitTool 识别以 `>` 开头的工具触发词：用户在 `>calc` 后输入空格
// 时清空输入、过滤条件并进入对应工具的输入模式。主页、混合搜索、应用/
// 文件/窗口搜索和工具选择页响应；工具参数、网页与剪贴板页不响应，未识别
// 的工具词也返回 false，按原逻辑处理。
func (inputPane *InputPane) tryCommitTool() bool {
	page := inputPane.pageState.Peek()
	switch page.Kind {
	case launcher.PageHome, launcher.PageHomeSearch, launcher.PageFiles,
		launcher.PageApps, launcher.PageWindows:
	case launcher.PageTools:
		if page.Tool != "" {
			return false
		}
	default:
		return false
	}
	start, end := inputPane.input.TextSelection()
	if start != end || start <= 0 {
		return false
	}
	runes := []rune(inputPane.query.Peek())
	if start > len(runes) || runes[start-1] != ' ' {
		return false
	}
	text := strings.TrimSpace(string(runes[:start]))
	if !strings.HasPrefix(text, ">") {
		return false
	}
	token := strings.TrimSpace(strings.TrimPrefix(text, ">"))
	if token == "" || strings.IndexFunc(token, func(r rune) bool { return r == ' ' || r == '\t' }) >= 0 {
		return false
	}
	tool, ok := launcher.FindTool(token)
	if !ok {
		return false
	}
	inputPane.parsing = true
	inputPane.input.ReplaceText(0, math.MaxInt, "")
	inputPane.parsing = false
	inputPane.query.Set("")
	inputPane.clearFilters()
	if inputPane.filtersOpen != nil {
		inputPane.filtersOpen.Set(false)
	}
	inputPane.pageState.Set(launcher.PageState{Kind: launcher.PageTools, Tool: tool.ID})
	return true
}

// handleTextKey 在输入框为空时用 Backspace 删除最后一个过滤条件。
func (inputPane *InputPane) handleTextKey(k ui.TextKey) bool {
	if k.Mods != 0 || k.Key != ui.KeyBackspace || inputPane.formOpen() || inputPane.filters == nil {
		return false
	}
	if k.Text() != "" {
		return false
	}
	current := inputPane.filters.Peek()
	if len(current) == 0 {
		return false
	}
	inputPane.filters.Set(slices.Clone(current[:len(current)-1]))
	return true
}

// removeFilter 删除一个指定的过滤条件，并把焦点还给搜索框。
func (inputPane *InputPane) removeFilter(raw string) {
	if inputPane.filters == nil {
		return
	}
	current := inputPane.filters.Peek()
	next := make([]files.Filter, 0, len(current))
	for _, filter := range current {
		if filter.Raw != raw {
			next = append(next, filter)
		}
	}
	if len(next) != len(current) {
		inputPane.filters.Set(next)
	}
	inputPane.Focus()
}

// clearFilters 清空全部过滤条件。
func (inputPane *InputPane) clearFilters() {
	if inputPane.filters != nil {
		inputPane.filters.Set(nil)
	}
}

// escape 按当前页面状态逐层退回：添加表单打开时先关闭表单；有关键词先
// 清空关键词（保留过滤条件）；有过滤条件再清空过滤条件；随后显式模式
// 回到主页根页面，主页根页面退出启动器。
func (inputPane *InputPane) escape() {
	if inputPane.formOpen() {
		inputPane.cancelForm()
		return
	}
	if inputPane.query.Peek() != "" {
		inputPane.Clear()
		if inputPane.pageState.Peek().Kind == launcher.PageHomeSearch && !inputPane.hasFiltersPeek() {
			inputPane.pageState.Set(launcher.PageState{Kind: launcher.PageHome})
		}
		return
	}
	if inputPane.hasFiltersPeek() {
		inputPane.clearFilters()
		if inputPane.pageState.Peek().Kind == launcher.PageHomeSearch {
			inputPane.pageState.Set(launcher.PageState{Kind: launcher.PageHome})
		}
		return
	}
	if inputPane.pageState.Peek().Kind != launcher.PageHome {
		inputPane.pageState.Set(launcher.PageState{Kind: launcher.PageHome})
		return
	}
	if inputPane.onExit != nil {
		inputPane.onExit()
	}
}
