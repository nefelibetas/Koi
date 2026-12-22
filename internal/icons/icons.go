// Package icons 提供启动器界面使用的图标。
//
// 图标取自 Lucide（ISC 许可证，见 LICENSE），以 SVG 随二进制嵌入，
// 在包初始化时解析一次，之后在所有窗口和视图中共享。
package icons

import (
	"embed"
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed svg/*.svg
var files embed.FS

var (
	// Search 是未知搜索模式的回退图标。
	Search = must("search")
	// Apps 表示搜索应用模式。
	Apps = must("layout-grid")
	// Files 表示搜索文件模式。
	Files = must("file")
	// Window 表示窗口切换模式。
	Window = must("app-window")
	// Web 表示搜索网页模式。
	Web = must("globe")
	// Clipboard 表示剪贴板模式。
	Clipboard = must("clipboard")
	// Tools 表示主页上的小工具入口。
	Tools = must("wrench")
	// Filter 是搜索栏过滤设置按钮的漏斗图标。
	Filter = must("filter")
	// Calculator / Clock / Code / Fingerprint / Hash 是小工具列表图标。
	Calculator  = must("calculator")
	Clock       = must("clock")
	Code        = must("code")
	Fingerprint = must("fingerprint")
	Hash        = must("hash")
	// Image 表示图片内容。
	Image = must("image")
	// Back 是返回默认搜索模式的箭头，位于模式图标左侧。
	Back = must("arrow-left")
	// ChevronDown 表示展开更多选项。
	ChevronDown = must("chevron-down")
	// Bookmark 表示已保存的书签。
	Bookmark = must("bookmark")
	// BookmarkPlus 表示添加书签。
	BookmarkPlus = must("bookmark-plus")
	// ControlPanel 表示控制面板。
	ControlPanel = must("sliders-horizontal")
	// TaskManager 表示任务管理器。
	TaskManager = must("activity")
	// Settings 表示系统设置。
	Settings = must("settings")
	// Plus 表示新增。
	Plus = must("plus")
	// WindowMinimize / WindowMaximize / WindowRestore / WindowClose 是设置窗口
	// 自绘标题栏上的最小化、最大化、还原与关闭图标。
	WindowMinimize = must("minus")
	WindowMaximize = must("square")
	WindowRestore  = must("copy")
	WindowClose    = must("x")
	// Check 表示已选中或已启用。
	Check = must("check")
	// Trash 表示删除。
	Trash = must("trash-2")

	// 右键菜单图标：单色模板，由菜单项决定显示颜色。
	// Play 表示运行或打开。
	PlayMenu = mustMenu("play")
	// ShieldMenu 表示以管理员身份运行。
	ShieldMenu = mustMenu("shield")
	// CopyMenu 表示复制或复制路径。
	CopyMenu = mustMenu("copy")
	// Folder 表示文件夹结果的占位图标。
	Folder = must("folder-open")
	// FolderOpenMenu 表示打开文件位置或在文件夹中打开。
	FolderOpenMenu = mustMenu("folder-open")
	// PinMenu 表示固定到主页。
	PinMenu = mustMenu("pin")
	// TrashMenu 表示删除。
	TrashMenu = mustMenu("trash-2")
	// ArrowUpMenu 表示上移。
	ArrowUpMenu = mustMenu("arrow-up")
	// ArrowDownMenu 表示下移。
	ArrowDownMenu = mustMenu("arrow-down")
	// AppWindowMenu 表示打开方式。
	AppWindowMenu = mustMenu("app-window")
	// InfoMenu 表示属性。
	InfoMenu = mustMenu("info")
)

// must 读取并解析嵌入的图标；图标文件缺失或无法解析属于编程错误，直接 panic。
func must(name string) *ui.SVG {
	data, err := files.ReadFile("svg/" + name + ".svg")
	if err != nil {
		panic(fmt.Errorf("icons: %w", err))
	}
	return ui.MustParseSVG(data)
}

// mustMenu 把嵌入的 SVG 转成菜单图标模板。菜单只保存它一次，多个菜单项
// 复用同一个指针；模板图标会跟随菜单文字或 IconColor 上色。
func mustMenu(name string) *mygo.MenuIcon {
	icon, err := mygo.NewMenuIconSVG(must(name), true)
	if err != nil {
		panic(fmt.Errorf("icons: menu %s: %w", name, err))
	}
	return icon
}
