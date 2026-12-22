package launcher

import (
	"koi/internal/icons"

	"github.com/egoist/mygo/ui"
)

// PageKind 描述主面板当前展示的页面。它与 Query 分离：Query 是输入框
// 的绑定状态，PageKind 明确表达当前是主页、主页混合搜索还是某个显式模式。
type PageKind string

const (
	// PageHome 是主页根页面，Query 恒为空，展示书签与动作项；显示为列表
	// 还是网格由用户的 homeLayout 配置决定。
	PageHome PageKind = "home"
	// PageHomeSearch 是主页混合搜索结果（应用 + 文件），始终使用列表展示。
	PageHomeSearch PageKind = "home-search"
	// PageApps 是显式应用搜索模式，Query 为空时展示全部应用。
	PageApps PageKind = "app"
	// PageFiles 是显式文件搜索模式。
	PageFiles PageKind = "files"
	// PageWindows 是显式窗口切换模式，Query 为空时按 Z 顺序展示全部窗口。
	PageWindows PageKind = "windows"
	// PageWeb 是网页搜索模式。
	PageWeb PageKind = "web"
	// PageClipboard 是剪贴板历史模式。
	PageClipboard PageKind = "clipboard"
	// PageTools 是小工具模式。Tool 为空时展示工具选择列表，非空时展示
	// 对应工具的参数输入与结果。
	PageTools PageKind = "tools"
)

// SearchSection 是主页混合搜索结果当前查看的来源。
type SearchSection string

const (
	SectionApps    SearchSection = "apps"
	SectionFiles   SearchSection = "files"
	SectionWindows SearchSection = "windows"
)

// PageState 是主面板的完整页面状态。Section 只在 Kind 为 PageHomeSearch
// 时有意义；Tool 只在 Kind 为 PageTools 时有意义，为空表示工具选择列表；
// ToolMode 只在具体工具模式下有意义（目前用于 Base64 的编码/解码切换）。
type PageState struct {
	Kind     PageKind
	Section  SearchSection
	Tool     string
	ToolMode string
}

// IsExplicitMode 报告当前是否为可通过动作项进入的显式搜索模式。
func (p PageState) IsExplicitMode() bool {
	switch p.Kind {
	case PageApps, PageFiles, PageWindows, PageWeb, PageClipboard, PageTools:
		return true
	default:
		return false
	}
}

// IsHomeSearch 报告当前是否为主页混合搜索结果。
func (p PageState) IsHomeSearch() bool {
	return p.Kind == PageHomeSearch
}

// AllModes 是动作列表里可进入的全部显式搜索模式，按展示顺序排列。
var AllModes = []PageKind{
	PageApps,
	PageFiles,
	PageWindows,
	PageWeb,
	PageClipboard,
	PageTools,
}

// ModeIcon 返回页面或搜索模式对应的图标，未知值回退到放大镜。
func ModeIcon(kind PageKind) *ui.SVG {
	switch kind {
	case PageApps:
		return icons.Apps
	case PageFiles:
		return icons.Files
	case PageWindows:
		return icons.Window
	case PageWeb:
		return icons.Web
	case PageClipboard:
		return icons.Clipboard
	case PageTools:
		return icons.Tools
	default:
		return icons.Search
	}
}
