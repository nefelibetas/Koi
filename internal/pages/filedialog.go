package pages

import (
	"math"
	"path/filepath"
	"strings"

	"koi/internal/design"
	"koi/internal/files"
	"koi/internal/icons"
	"koi/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// FileDialogPaneOptions 是文件选择框悬浮搜索栏运行所需的外部状态与回调。
type FileDialogPaneOptions struct {
	// FilesLoading / FilesError 来自文件索引，用于显示加载和权限提示。
	FilesLoading *ui.Signal[bool]
	FilesError   *ui.Signal[string]
	// Icon 返回路径对应的异步图标信号；空值时使用通用文件/文件夹图标。
	Icon func(string) *ui.Signal[ui.ImageSource]
	// OnActivate 在按 Enter 确认选中的结果时调用。
	OnActivate func(files.Result)
	// OnLoadMore 在选中项接近已加载结果末尾时调用，用于继续扩大搜索上限。
	OnLoadMore func()
	// OnEscape 在查询为空且消息为空时按 Escape 调用，用于把焦点还给原对话框。
	OnEscape func()
}

// FileDialogPane 是挂在标准文件选择框下方的搜索输入与结果列表。
//
// 输入和结果状态由该页面持有；app 通过 QuerySignal 监听查询并以
// SetResults 发布搜索结果。结果只能通过 ↑/↓ 选择、Enter 确认，不响应鼠标点击。
type FileDialogPane struct {
	opts       FileDialogPaneOptions
	query      *ui.Signal[string]
	results    *ui.Signal[[]files.Result]
	visible    *ui.Signal[[]files.Result]
	selected   *ui.Signal[string]
	message    *ui.Signal[string]
	loading    *ui.Signal[bool]
	filesError *ui.Signal[string]
	input      *ui.TextInputElement
	viewStart  int
	hasMore    bool
}

// NewFileDialogPane 创建悬浮搜索栏的信号与状态。
func NewFileDialogPane(opts FileDialogPaneOptions) *FileDialogPane {
	return &FileDialogPane{
		opts:       opts,
		query:      ui.NewSignal(""),
		results:    ui.NewSignalFunc([]files.Result(nil), sameFileDialogResults),
		visible:    ui.NewSignalFunc([]files.Result(nil), sameFileDialogResults),
		selected:   ui.NewSignal(""),
		message:    ui.NewSignal(""),
		loading:    opts.FilesLoading,
		filesError: opts.FilesError,
	}
}

func sameFileDialogResults(a, b []files.Result) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Path != b[i].Path || a[i].Name != b[i].Name || a[i].IsDir != b[i].IsDir {
			return false
		}
	}
	return true
}

// QuerySignal 是供 app 监听输入变化的查询信号。
func (pane *FileDialogPane) QuerySignal() *ui.Signal[string] {
	return pane.query
}

// View 建立搜索输入栏与结果/状态区域。整个窗口只有这一个视图。
func (pane *FileDialogPane) View() ui.Element {
	ui.Shortcut(0, ui.KeyUp, func() { pane.move(-1) })
	ui.Shortcut(0, ui.KeyDown, func() { pane.move(1) })
	ui.Shortcut(0, ui.KeyEscape, pane.escape)
	// 输入框有焦点时 Enter 由 TextInput 自己提交；这里兜底输入框意外失焦时
	// 的 Enter，避免结果已选中但确认键无效。
	ui.Shortcut(0, ui.KeyEnter, pane.submit)
	return ui.Column().Style(design.FileDialogOverlay).Children(func() {
		ui.Row().Style(design.FileDialogInputBar).OnClick(pane.Focus).Children(func() {
			ui.Icon(icons.Search).Style(design.FileDialogSearchIcon)
			pane.input = ui.TextInput(pane.query).
				Placeholder(func() string { return locales.FileDialogSearchPlaceholder() }).
				Search().
				OnSubmit(pane.submit)
			pane.input.Label(func() string { return locales.FileDialogSearchLabel() })
			pane.input.Style(design.FileDialogInput)
		})
		ui.Show(pane.showsPanel, func() {
			ui.Box().Style(design.FileDialogDivider).KeepFocus().OnClick(pane.Focus)
			ui.Show(pane.showsResults, func() {
				ui.Column().Style(design.FileDialogPanel).KeepFocus().OnClick(pane.Focus).Children(func() {
					ui.For(pane.visible, func(result files.Result) string { return result.Path }, func(result files.Result) {
						pane.resultRow(result)
					})
				})
			}, func() {
				ui.Column().Style(design.FileDialogPanel).KeepFocus().OnClick(pane.Focus).Children(func() {
					ui.Row().Style(design.FileDialogStatus).Children(func() {
						ui.Text(pane.statusText).Style(design.FileDialogStatusText, style.Dynamic(func() style.Attr {
							if pane.message.Get() != "" {
								return design.FileDialogStatusError
							}
							return style.Attr{}
						}))
					})
				})
			})
		})
	})
}

func (pane *FileDialogPane) resultRow(result files.Result) {
	ui.Row().
		Style(design.FileDialogResultRow, style.Dynamic(func() style.Attr {
			if pane.selected.Get() == result.Path {
				return design.FileDialogResultRowSelected
			}
			return style.Attr{}
		})).
		Children(func() {
			pane.resultIcon(result)
			ui.Column().Style(design.FileDialogResultBody).Children(func() {
				ui.Text(result.Name).Style(design.FileDialogResultName)
				ui.Text(fileDialogParentPath(result.Path)).Style(design.FileDialogResultPath)
			})
		})
}

func (pane *FileDialogPane) resultIcon(result files.Result) {
	fallback := icons.Files
	if result.IsDir {
		fallback = icons.Folder
	}
	if pane.opts.Icon == nil {
		ui.Icon(fallback).Style(design.FileDialogResultIcon)
		return
	}
	sig := pane.opts.Icon(result.Path)
	if sig == nil {
		ui.Icon(fallback).Style(design.FileDialogResultIcon)
		return
	}
	ui.Show(func() bool { return sig.Get() == nil }, func() {
		ui.Icon(fallback).Style(design.FileDialogResultIcon)
	}, func() {
		ui.Image(func() ui.ImageSource { return sig.Get() }).Style(design.FileDialogResultIcon)
	})
}

func fileDialogParentPath(path string) string {
	dir := filepath.Dir(path)
	if dir == "." || dir == path {
		return path
	}
	return dir
}

// Focus 把键盘焦点交给搜索输入框。
func (pane *FileDialogPane) Focus() {
	if pane.input != nil && pane.input.Valid() {
		pane.input.Focus()
	}
}

// SetResults 发布本轮搜索结果，并把选中项校正到仍存在的第一项。
// hasMore 报告是否还有更多结果可按需加载。
func (pane *FileDialogPane) SetResults(results []files.Result, hasMore bool) {
	pane.hasMore = hasMore
	pane.results.Set(results)
	pane.ensureSelection()
	pane.updateVisible()
}

func (pane *FileDialogPane) updateVisible() {
	items := pane.results.Peek()
	if len(items) == 0 {
		pane.viewStart = 0
		pane.visible.Set(nil)
		return
	}
	limit := design.FileDialogMaxVisibleResults
	selected := pane.selected.Peek()
	selectedIndex := -1
	for i := range items {
		if items[i].Path == selected {
			selectedIndex = i
			break
		}
	}
	maxStart := max(0, len(items)-limit)
	if selectedIndex >= 0 {
		if selectedIndex < pane.viewStart {
			pane.viewStart = selectedIndex
		}
		if selectedIndex >= pane.viewStart+limit {
			pane.viewStart = selectedIndex - limit + 1
		}
	}
	if pane.viewStart < 0 {
		pane.viewStart = 0
	}
	if pane.viewStart > maxStart {
		pane.viewStart = maxStart
	}
	end := min(len(items), pane.viewStart+limit)
	visible := make([]files.Result, end-pane.viewStart)
	copy(visible, items[pane.viewStart:end])
	pane.visible.Set(visible)
}

func (pane *FileDialogPane) ensureSelection() {
	items := pane.results.Peek()
	if len(items) == 0 {
		if pane.selected.Peek() != "" {
			pane.selected.Set("")
		}
		return
	}
	current := pane.selected.Peek()
	for _, item := range items {
		if item.Path == current {
			return
		}
	}
	pane.selected.Set(items[0].Path)
}

// SetMessage 显示一条覆盖结果区的状态或错误消息，空字符串清除它。
func (pane *FileDialogPane) SetMessage(message string) {
	pane.message.Set(message)
}

// Reset 立即清空查询、结果、选中项、提示消息和输入框文本。
func (pane *FileDialogPane) Reset() {
	pane.query.Set("")
	pane.results.Set(nil)
	pane.visible.Set(nil)
	pane.viewStart = 0
	pane.hasMore = false
	pane.selected.Set("")
	pane.message.Set("")
	if pane.input != nil && pane.input.Valid() {
		pane.input.ReplaceText(0, math.MaxInt, "")
	}
}

func (pane *FileDialogPane) submit() {
	if !pane.resultsVisible() {
		return
	}
	result, ok := pane.SelectedResult()
	if ok && pane.opts.OnActivate != nil {
		pane.opts.OnActivate(result)
	}
}

func (pane *FileDialogPane) escape() {
	if pane.query.Peek() != "" || pane.message.Peek() != "" {
		pane.Reset()
		return
	}
	if pane.opts.OnEscape != nil {
		pane.opts.OnEscape()
	}
}

func (pane *FileDialogPane) move(delta int) {
	items := pane.results.Peek()
	if len(items) == 0 {
		return
	}
	current := pane.selected.Peek()
	index := 0
	for i := range items {
		if items[i].Path == current {
			index = i
			break
		}
	}
	index += delta
	if index < 0 {
		index = 0
	}
	if index >= len(items) {
		index = len(items) - 1
	}
	pane.selected.Set(items[index].Path)
	pane.updateVisible()
	if pane.hasMore && index >= len(items)-design.FileDialogLoadMoreThreshold && pane.opts.OnLoadMore != nil {
		pane.opts.OnLoadMore()
	}
}

// SelectedResult 返回当前选中的搜索结果。
func (pane *FileDialogPane) SelectedResult() (files.Result, bool) {
	selected := pane.selected.Peek()
	for _, item := range pane.results.Peek() {
		if item.Path == selected {
			return item, true
		}
	}
	return files.Result{}, false
}

func (pane *FileDialogPane) showsPanel() bool {
	if pane.message.Get() != "" {
		return true
	}
	return strings.TrimSpace(pane.query.Get()) != ""
}

func (pane *FileDialogPane) showsResults() bool {
	if pane.message.Get() != "" {
		return false
	}
	if strings.TrimSpace(pane.query.Get()) == "" {
		return false
	}
	if pane.filesError != nil && pane.filesError.Get() != "" {
		return false
	}
	if pane.loading != nil && pane.loading.Get() && len(pane.results.Get()) == 0 {
		return false
	}
	return len(pane.results.Get()) > 0
}

func (pane *FileDialogPane) statusText() string {
	if message := pane.message.Get(); message != "" {
		return message
	}
	if pane.filesError != nil {
		switch pane.filesError.Get() {
		case "":
		case files.ErrorAccessDenied:
			return locales.FilesNeedAdmin()
		default:
			return locales.FilesIndexFailed()
		}
	}
	if pane.loading != nil && pane.loading.Get() && len(pane.results.Get()) == 0 {
		return locales.FilesIndexing()
	}
	return locales.NoResults()
}

func (pane *FileDialogPane) showsPanelPeek() bool {
	if pane.message.Peek() != "" {
		return true
	}
	return strings.TrimSpace(pane.query.Peek()) != ""
}

func (pane *FileDialogPane) resultsVisible() bool {
	if pane.message.Peek() != "" {
		return false
	}
	if strings.TrimSpace(pane.query.Peek()) == "" {
		return false
	}
	if pane.filesError != nil && pane.filesError.Peek() != "" {
		return false
	}
	if pane.loading != nil && pane.loading.Peek() && len(pane.results.Peek()) == 0 {
		return false
	}
	return len(pane.results.Peek()) > 0
}

// Height 返回浮层当前内容所需高度（DIPs），供 app 调整窗口尺寸。
func (pane *FileDialogPane) Height() int {
	if !pane.showsPanelPeek() {
		return design.FileDialogInputHeight
	}
	height := design.FileDialogInputHeight + design.FileDialogDividerHeight + design.FileDialogPanelPaddingBottom
	if pane.resultsVisible() {
		count := len(pane.visible.Peek())
		if count > design.FileDialogMaxVisibleResults {
			count = design.FileDialogMaxVisibleResults
		}
		height += count * design.FileDialogResultHeight
	} else {
		height += design.FileDialogStatusHeight
	}
	return height
}
