// Package design 是 Koi 的设计系统。
//
// 界面代码从这里取文本样式、颜色、间距、尺寸、圆角和动效，不再直接写裸
// 数字或 style.Palette。颜色是 MyGo 主题调色板的别名，自动跟随明暗主题；
// 间距基于 4 DIP 网格；动效时长与曲线见 motion.go。需要新的值或新的样式
// 时，先加在这里，再在界面里使用。
package design

import "github.com/egoist/mygo/style"

// 间距：4 DIP 网格。
const (
	SpaceXS = 4
	SpaceSM = 8
	SpaceMD = 12
	SpaceLG = 16
	SpaceXL = 24
)

// 字体大小。
const (
	FontCaption = 12 // 路径、元信息、分组标题
	FontBody    = 14 // 正文
	FontTitle   = 16 // 条目标题、搜索框
	FontDisplay = 18 // 搜索图标等强调元素
)

// 尺寸。
const (
	IconRow                = 22  // 列表行图标
	RowMinHeight           = 44  // 列表行最小高度
	RowFileHeight          = 60  // 带路径的文件结果行固定高度
	UtilityHeight          = 32  // 底部工具栏高度
	UtilityIcon            = 14  // 底部工具栏图标
	SearchMinHeight        = 48  // 搜索栏高度
	ClipboardPreviewSide   = 640 // 图片预览解码后的最大边长
	ClipboardPreviewHeight = 190 // 图片预览框高度
	WindowTitleBarHeight   = 36  // 设置窗口自绘标题栏高度
	WindowButtonWidth      = 46  // 标题栏窗口按钮宽度
	WindowButtonIcon       = 14  // 标题栏窗口按钮图标边长
	SettingsWindowWidth    = 720 // 设置窗口初始宽度
	SettingsWindowHeight   = 560 // 设置窗口初始高度
	SettingsWindowMinW     = 560 // 设置窗口最小宽度
	SettingsWindowMinH     = 420 // 设置窗口最小高度
	IgnoreListHeight       = 200 // 忽略路径列表滚动容器高度
	HomeGridCellWidth      = 120 // 主页网格单元格最小宽度
	HomeGridCellHeight     = 88  // 主页网格单元格高度
	HomeGridPadding        = SpaceSM
	HomeGridGap            = SpaceSM
	// 文件选择框浮层：固定在对话框下方居中的搜索输入与结果列表。
	FileDialogWidth              = 480
	FileDialogMinWidth           = 240
	FileDialogInputHeight        = 52
	FileDialogResultHeight       = 46
	FileDialogStatusHeight       = 40
	FileDialogDividerHeight      = 1
	FileDialogPanelPaddingBottom = 4
	FileDialogBottomGap          = 8
	FileDialogMaxVisibleResults  = 6
	// FileDialogSearchBatch 是一次文件搜索请求的条目上限；选中项接近末尾时
	// 再按这个批量继续加载。
	FileDialogSearchBatch = 20
	// FileDialogLoadMoreThreshold 是距离已加载结果末尾多少条时自动加载下一批。
	FileDialogLoadMoreThreshold = 2
)

// 圆角。
const (
	RadiusSmall  = 6
	RadiusMedium = 8
	RadiusLarge  = 12
)

// PanelOpacity 是亚克力面板上背景层的透明度；文本与图标保持不透明。
const PanelOpacity = 0.4

// 颜色：主题调色板的语义别名。
var (
	Text      = style.Palette.Text
	TextMuted = style.Palette.TextMuted

	Background     = style.Palette.Background
	Surface        = style.Palette.Surface
	SurfaceHover   = style.Palette.SurfaceHover
	SurfacePressed = style.Palette.SurfacePressed
	Border         = style.Palette.Border

	Accent  = style.Palette.Accent
	Success = style.Palette.Success
	Warning = style.Palette.Warning
	Danger  = style.Palette.Danger
)

// 亚克力面板的颜色。背景只在 40% 的不透明度上叠一层中性色，选中的行
// 用半透明的中性高亮，避免在磨砂材质上出现不透明的灰块。
var (
	PanelTint = style.LightDark(
		style.RGBA(255, 255, 255, PanelOpacity),
		style.RGBA(24, 24, 27, PanelOpacity),
	)
	RowHover = style.LightDark(
		style.RGBA(0, 0, 0, 0.04),
		style.RGBA(255, 255, 255, 0.06),
	)
	RowSelected = style.LightDark(
		style.RGBA(0, 0, 0, 0.08),
		style.RGBA(255, 255, 255, 0.12),
	)
	// Divider 比通用边框略明显，用于搜索栏与内容区之间的分隔线。
	Divider = style.LightDark(
		style.RGBA(0, 0, 0, 0.14),
		style.RGBA(255, 255, 255, 0.18),
	)
	// WindowCloseHover 是设置窗口关闭按钮悬停时的标准红色底。
	WindowCloseHover = style.Hex("#E81123")
)

// 弹出菜单使用独立的实色表面，和亚克力面板背景区分开，避免选项浮在
// 半透明背景上看不清层级。
var (
	MenuSurface = style.LightDark(
		style.RGBA(244, 246, 250, 0.98),
		style.RGBA(32, 33, 39, 0.98),
	)
	MenuHover = style.LightDark(
		style.RGBA(0, 0, 0, 0.06),
		style.RGBA(255, 255, 255, 0.08),
	)
	MenuSelected = style.LightDark(
		style.RGBA(0, 0, 0, 0.09),
		style.RGBA(255, 255, 255, 0.12),
	)
)

// 表单输入框表面：比菜单更轻，仍然和面板背景区分。
var (
	FieldSurface = style.LightDark(
		style.RGBA(255, 255, 255, 0.92),
		style.RGBA(255, 255, 255, 0.08),
	)
)
