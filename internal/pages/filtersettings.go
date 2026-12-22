package pages

import (
	"slices"
	"strings"

	"koi/internal/design"
	"koi/internal/files"
	"koi/internal/icons"
	"koi/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// filterPanelKind 是过滤设置面板里的类别选项。它与 files.FilterKind 的
// 区别是把 is:dir / is:file 合并为一个“种类”类别，由输入值决定。
type filterPanelKind string

const (
	filterPanelExt     filterPanelKind = "ext"
	filterPanelIn      filterPanelKind = "in"
	filterPanelSize    filterPanelKind = "size"
	filterPanelDate    filterPanelKind = "date"
	filterPanelIs      filterPanelKind = "is"
	filterPanelExclude filterPanelKind = "exclude"
)

var filterPanelKinds = []filterPanelKind{
	filterPanelExt,
	filterPanelIn,
	filterPanelSize,
	filterPanelDate,
	filterPanelIs,
	filterPanelExclude,
}

// FilterSettings 是内容区顶部展开的过滤设置面板：选择过滤类别、输入值并
// 添加条件；原有在输入框里键入 ext:/in:/size:/date:/is:/- 的语法仍然有效，
// 两种入口写入同一个 Filters 信号。
type FilterSettings struct {
	filters *ui.Signal[[]files.Filter]
	open    *ui.Signal[bool]
	kind    *ui.Signal[filterPanelKind]
	draft   *ui.Signal[string]
	err     *ui.Signal[string]
	input   *ui.TextInputElement
	onClose func()
}

// NewFilterSettings 创建过滤设置面板。onClose 在点击面板关闭按钮后调用，
// 用于把焦点交还搜索输入框。
func NewFilterSettings(filters *ui.Signal[[]files.Filter], open *ui.Signal[bool], onClose func()) *FilterSettings {
	return &FilterSettings{
		filters: filters,
		open:    open,
		kind:    ui.NewSignal(filterPanelExt),
		draft:   ui.NewSignal(""),
		err:     ui.NewSignal(""),
		onClose: onClose,
	}
}

// Reset 清空面板的输入与错误提示；返回主页根状态时调用。
func (panel *FilterSettings) Reset() {
	panel.draft.Set("")
	panel.err.Set("")
}

// View 建立过滤设置面板：标题与关闭按钮、类别标签、值输入与添加按钮、
// 当前类别的语法示例说明。
func (panel *FilterSettings) View() ui.Element {
	return ui.Column().Style(design.FilterPanel).Children(func() {
		ui.Row().Style(design.FilterPanelHeader).Children(func() {
			ui.Text(locales.FilterSettings()).Style(design.FilterPanelTitle)
			ui.Box().Style(style.Grow(1))
			ui.Show(func() bool { return panel.hasFilters() }, func() {
				ui.Button(locales.FilterClearAll()).OnClick(panel.clearAll)
			})
			closeButton := ui.Box().
				Style(design.FilterPanelClose).
				Label(locales.FilterClose()).
				OnClick(panel.close)
			closeButton.Children(func() {
				ui.Icon(icons.WindowClose).Style(design.FilterPanelCloseIcon)
			})
		})
		ui.Row().Style(design.FilterKinds).Children(func() {
			for _, kind := range filterPanelKinds {
				panel.kindOption(kind)
			}
		})
		ui.Row().Style(design.FilterPanelRow).Children(func() {
			input := ui.TextInput(panel.draft).
				Placeholder(func() string { return filterKindPlaceholder(panel.kind.Get()) }).
				OnSubmit(panel.submit)
			input.Label(locales.FilterValueLabel())
			input.Style(design.FilterPanelInput)
			input.AutoFocus()
			panel.input = input
			ui.PrimaryButton(locales.Add()).OnClick(panel.submit)
		})
		ui.Show(func() bool { return panel.err.Get() != "" }, func() {
			ui.Text(panel.err).Style(design.FilterPanelError)
		})
		ui.Text(func() string { return filterKindHint(panel.kind.Get()) }).Style(design.FilterPanelHint)
	})
}

// kindOption 是类别选择行中的一个可点击选项。
func (panel *FilterSettings) kindOption(kind filterPanelKind) {
	label := filterKindLabel(kind)
	ui.Box().
		Style(design.FilterKind, style.Dynamic(func() style.Attr {
			if panel.kind.Get() == kind {
				return design.FilterKindActive
			}
			return style.Attr{}
		})).
		Label(label).
		OnClick(func() {
			panel.kind.Set(kind)
			panel.err.Set("")
			panel.focusInput()
		}).
		Children(func() {
			ui.Text(label)
		})
}

func (panel *FilterSettings) hasFilters() bool {
	return panel.filters != nil && len(panel.filters.Get()) > 0
}

// focusInput 把焦点放回面板的值输入框。
func (panel *FilterSettings) focusInput() {
	if panel.input != nil && panel.input.Valid() {
		panel.input.Focus()
	}
}

// submit 把当前类别与输入值拼成过滤语法并解析；合法时追加到 Filters
// 信号并清空输入，非法时在面板内显示错误提示。
func (panel *FilterSettings) submit() {
	if panel.filters == nil {
		return
	}
	draft := strings.TrimSpace(panel.draft.Peek())
	if draft == "" {
		panel.err.Set(locales.FilterInvalid())
		return
	}
	kind := panel.kind.Peek()
	filter, ok := parsePanelFilter(kind, draft)
	if !ok {
		panel.err.Set(locales.FilterInvalid())
		return
	}
	current := panel.filters.Peek()
	for _, existing := range current {
		if existing.Equal(filter) {
			panel.draft.Set("")
			panel.err.Set("")
			panel.focusInput()
			return
		}
	}
	panel.filters.Set(append(slices.Clone(current), filter))
	panel.draft.Set("")
	panel.err.Set("")
	panel.focusInput()
}

// parsePanelFilter 先把类别与输入值拼成标准语法；如果输入值本身就带有
// 冒号或排除前缀，也允许直接按原始语法解析，方便粘贴已有条件。
func parsePanelFilter(kind filterPanelKind, draft string) (files.Filter, bool) {
	if filter, ok := files.ParseFilterToken(panelFilterToken(kind, draft)); ok {
		return filter, true
	}
	if strings.Contains(draft, ":") || strings.HasPrefix(draft, "-") {
		return files.ParseFilterToken(draft)
	}
	return files.Filter{}, false
}

func panelFilterToken(kind filterPanelKind, draft string) string {
	switch kind {
	case filterPanelExt:
		return "ext:" + draft
	case filterPanelIn:
		return "in:" + draft
	case filterPanelSize:
		return "size:" + draft
	case filterPanelDate:
		return "date:" + draft
	case filterPanelIs:
		return "is:" + draft
	case filterPanelExclude:
		if strings.HasPrefix(draft, "-") {
			return draft
		}
		return "-" + draft
	default:
		return draft
	}
}

func filterKindLabel(kind filterPanelKind) string {
	switch kind {
	case filterPanelExt:
		return locales.SearchFilterType()
	case filterPanelIn:
		return locales.SearchFilterIn()
	case filterPanelSize:
		return locales.SearchFilterSize()
	case filterPanelDate:
		return locales.SearchFilterDate()
	case filterPanelIs:
		return locales.SearchFilterKind()
	case filterPanelExclude:
		return locales.SearchFilterExclude()
	default:
		return string(kind)
	}
}

func filterKindHint(kind filterPanelKind) string {
	switch kind {
	case filterPanelExt:
		return locales.FilterExtHint()
	case filterPanelIn:
		return locales.FilterInHint()
	case filterPanelSize:
		return locales.FilterSizeHint()
	case filterPanelDate:
		return locales.FilterDateHint()
	case filterPanelIs:
		return locales.FilterIsHint()
	case filterPanelExclude:
		return locales.FilterExcludeHint()
	default:
		return ""
	}
}

func filterKindPlaceholder(kind filterPanelKind) string {
	switch kind {
	case filterPanelExt:
		return locales.FilterExtPlaceholder()
	case filterPanelIn:
		return locales.FilterInPlaceholder()
	case filterPanelSize:
		return locales.FilterSizePlaceholder()
	case filterPanelDate:
		return locales.FilterDatePlaceholder()
	case filterPanelIs:
		return locales.FilterIsPlaceholder()
	case filterPanelExclude:
		return locales.FilterExcludePlaceholder()
	default:
		return ""
	}
}

// clearAll 清空全部过滤条件；焦点保持在面板里。
func (panel *FilterSettings) clearAll() {
	if panel.filters != nil {
		panel.filters.Set(nil)
	}
	panel.err.Set("")
	panel.focusInput()
}

// close 收起过滤设置面板并把焦点交还搜索输入框。
func (panel *FilterSettings) close() {
	panel.err.Set("")
	if panel.open != nil {
		panel.open.Set(false)
	}
	if panel.onClose != nil {
		panel.onClose()
	}
}
