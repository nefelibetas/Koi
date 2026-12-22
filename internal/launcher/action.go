package launcher

import (
	"runtime"

	"koi/internal/icons"
	"koi/locales"
)

// ActionItems 返回主页根页面展示的动作项：全部显式搜索模式、添加书签，
// 以及 Windows 上的系统动作。
//
// 名字取当前语言，语言切换后要重新调用。动作项没有大小和更新时间，
// Size 统一为 -1（未知），列表不显示右侧信息。
func ActionItems() []ContentItem {
	items := make([]ContentItem, 0, len(AllModes)+4)
	for _, mode := range AllModes {
		items = append(items, ContentItem{
			Id:   ActionModeId(mode),
			Icon: ModeIcon(mode),
			Name: modeName(mode),
			Size: -1,
		})
	}
	if runtime.GOOS == "windows" {
		items = append(items, windowsActions()...)
	}
	items = append(items,
		ContentItem{
			Id:   ActionAddBookmark,
			Icon: icons.BookmarkPlus,
			Name: locales.AddBookmark(),
			Size: -1,
		},
	)
	return items
}

// windowsActions 返回 Windows 的系统动作。它们不是 InstalledApps 里的
// 应用，也不参与启动器搜索，只在主页根页面的动作列表中出现。
func windowsActions() []ContentItem {
	return []ContentItem{
		{
			Id:   ActionControlPanel,
			Icon: icons.ControlPanel,
			Name: locales.ControlPanel(),
			Size: -1,
		},
		{
			Id:   ActionTaskManager,
			Icon: icons.TaskManager,
			Name: locales.TaskManager(),
			Size: -1,
		},
		{
			Id:   ActionSettings,
			Icon: icons.Settings,
			Name: locales.WindowsSettings(),
			Size: -1,
		},
	}
}

// modeName 返回搜索模式在界面上的名字。
func modeName(mode PageKind) string {
	switch mode {
	case PageApps:
		return locales.ModeApps()
	case PageFiles:
		return locales.ModeFiles()
	case PageWindows:
		return locales.ModeWindows()
	case PageWeb:
		return locales.ModeWeb()
	case PageClipboard:
		return locales.ModeClipboard()
	case PageTools:
		return locales.ModeTools()
	default:
		return string(mode)
	}
}
