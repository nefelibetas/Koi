package pages

import (
	"strings"

	"koi/internal/design"
	"koi/internal/icons"
	"koi/internal/launcher"
	"koi/locales"

	"github.com/egoist/mygo/ui"
)

// UtilityPane 是主内容区下方的工具栏：左侧固定显示设置入口，右侧随
// 当前选中对象和模式显示可用快捷键提示。
type UtilityPane struct {
	contentPane  *ContentPane
	onSettings   func()
	indexLoading *ui.Signal[bool]
	// canRunAsAdmin 报告选中条目是否支持 Ctrl+Enter 以管理员身份运行；
	// 为 nil 时按条目类型回退到内置判断。
	canRunAsAdmin func(launcher.ContentItem) bool
}

// NewUtilityPane 创建工具栏。contentPane 用来读取当前选中项与模式；
// onSettings 是点击设置入口时的行为，为 nil 时入口只显示不响应；
// indexLoading 为真时在设置入口右侧显示索引中状态；canRunAsAdmin 决定
// 选中条目是否显示管理员运行提示。
func NewUtilityPane(contentPane *ContentPane, onSettings func(), indexLoading *ui.Signal[bool], canRunAsAdmin func(launcher.ContentItem) bool) *UtilityPane {
	return &UtilityPane{contentPane: contentPane, onSettings: onSettings, indexLoading: indexLoading, canRunAsAdmin: canRunAsAdmin}
}

// View 建立工具栏：左侧固定设置入口及索引中状态，右侧动态快捷键提示。
func (pane *UtilityPane) View() ui.Element {
	return ui.Row().Style(design.UtilityBar).Children(func() {
		ui.Row().Style(design.UtilityLeft).Children(func() {
			settings := ui.Row().Style(design.UtilitySettings)
			if pane.onSettings != nil {
				settings.OnClick(pane.onSettings)
			}
			settings.Children(func() {
				ui.Icon(icons.Settings).Style(design.UtilitySettingsIcon)
				ui.Text(locales.Settings()).Style(design.UtilitySettingsText)
			})
			ui.Show(
				func() bool { return pane.indexLoading != nil && pane.indexLoading.Get() },
				func() {
					ui.Row().Style(design.UtilityIndexing).Children(func() {
						ui.Spinner().Label(locales.FilesIndexing()).Style(design.UtilityIndexingSpinner)
						ui.Text(locales.FilesIndexing()).Style(design.UtilityLabel)
					})
				},
			)
		})
		ui.Row().Style(design.UtilityHints).Children(func() {
			ui.Dynamic(func() {
				label, admin := pane.hints()
				if pane.contentPane != nil && pane.contentPane.isHomeSearch() &&
					!pane.contentPane.hasFiltersPeek() && !pane.contentPane.toolSearchPeek() {
					utilityHint("Tab", locales.SwitchMixedResults())
				}
				utilityHint("Enter", label)
				if admin {
					utilityHint("Ctrl + Enter", locales.ContextRunAsAdmin())
				}
			})
		})
	})
}

// utilityHint 显示一个快捷键提示：小按键帽加动作文本。
func utilityHint(key, label string) {
	ui.Row().Style(design.UtilityHint).Children(func() {
		ui.Text(key).Style(design.UtilityKey)
		ui.Text(label).Style(design.UtilityLabel)
	})
}

// hints 返回右侧主操作文本以及是否显示管理员运行提示。主文本对应
// Enter 实际执行的动作：应用是运行、文件是打开、剪贴板是复制，网页
// 输入关键词时是搜索，添加表单打开时是添加。
func (pane *UtilityPane) hints() (label string, admin bool) {
	contentPane := pane.contentPane
	if contentPane == nil {
		return locales.ContextRun(), false
	}
	if contentPane.addingShown() || contentPane.bookmarkFormShown() {
		return locales.Add(), false
	}
	if item, ok := contentPane.SelectedItem(); ok {
		id := string(item.Id)
		switch {
		case strings.HasPrefix(id, "app:"):
			return locales.ContextRun(), pane.canAdmin(item)
		case strings.HasPrefix(id, "file:"):
			return locales.Open(), false
		case strings.HasPrefix(id, "clipboard:"):
			return locales.ContextCopy(), false
		case strings.HasPrefix(id, "window:"):
			return locales.WindowSwitch(), false
		case strings.HasPrefix(id, "toolpick:"):
			return locales.Open(), false
		case strings.HasPrefix(id, "tool:"):
			return locales.ContextCopy(), false
		case strings.HasPrefix(id, "bookmark:"):
			return locales.Open(), pane.canAdmin(item)
		case item.Id == launcher.ActionAddBookmark:
			return locales.Add(), false
		case strings.HasPrefix(id, "action:mode:"):
			return locales.Open(), false
		case strings.HasPrefix(id, "action:"):
			return locales.Open(), false
		default:
			return locales.ContextRun(), false
		}
	}
	if contentPane.pageState.Get().Kind == launcher.PageWeb &&
		strings.TrimSpace(contentPane.query.Get()) != "" {
		return locales.Search(), false
	}
	return locales.ContextRun(), false
}

// canAdmin 报告选中条目是否应显示 Ctrl+Enter 以管理员身份运行提示。
// 没有外部判断时按旧行为只对应用搜索结果显示。
func (pane *UtilityPane) canAdmin(item launcher.ContentItem) bool {
	if pane.canRunAsAdmin != nil {
		return pane.canRunAsAdmin(item)
	}
	return strings.HasPrefix(string(item.Id), "app:")
}
