package design

import "github.com/egoist/mygo/style"

var (
	// Page 是窗口根布局：填满窗口，左右留出页面边距。背景只铺
	// PanelOpacity 的不透明度，让亚克力材质透出来；文本不受影响。
	Page = style.Of(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(0, SpaceSM),
		style.Background(PanelTint),
	)

	// SearchArea 是搜索栏与过滤条件标记行的竖向容器。
	SearchArea = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.NoShrink(true),
	)
	// SearchBar 是搜索框所在的行。
	SearchBar = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(SpaceMD, SpaceMD),
		style.MinHeight(SearchMinHeight),
	)
	// SearchPrefix 是搜索框左侧的模式图标区；返回箭头与模式图标之间
	// 留出与搜索栏一致的间距。
	SearchPrefix = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceSM),
	)
	// SearchIcon 是搜索框左侧的图标，颜色随主题的次要文本；显隐与让位
	// 都走 MotionVisibility。
	SearchIcon = style.Of(
		style.FontSize(FontDisplay),
		style.TextColor(TextMuted),
		MotionVisibility,
	)
	// SearchInput 是搜索输入框：透明背景与边框，占满剩余宽度。
	SearchInput = style.Of(
		style.Grow(1),
		style.FontSize(FontTitle),
		style.Background(style.Transparent),
		style.BorderColor(style.Transparent),
		style.Focused(style.BorderColor(style.Transparent)),
		style.Hover(style.BorderColor(style.Transparent)),
		MotionFade,
	)
	// SearchToolChip 是工具模式下搜索栏左侧的具体工具标签。
	SearchToolChip = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceXS),
		style.Padding(SpaceXS, SpaceSM),
		style.Radius(RadiusMedium),
		style.Background(FieldSurface),
		style.NoShrink(true),
	)
	// SearchToolChipIcon 是工具标签里的图标。
	SearchToolChipIcon = style.Of(
		style.Width(14),
		style.Height(14),
		style.TextColor(Accent),
		style.NoShrink(true),
	)
	// SearchToolChipText 是工具标签里的工具名称。
	SearchToolChipText = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(Text),
		style.NoWrap(true),
	)
	// SearchToolSeparator 是工具标签和参数输入框之间的竖线；上下留出间距，
	// 避免竖线贴紧搜索栏上下边缘。
	SearchToolSeparator = style.Of(
		style.FontSize(FontTitle),
		style.TextColor(TextMuted),
		style.Padding(SpaceXS, SpaceXS),
		style.NoShrink(true),
	)
	// SearchToolMode 是工具模式下输入框右侧的模式切换控件（如 Base64 的
	// 编码/解码切换）外框。
	SearchToolMode = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(2),
		style.Padding(2),
		style.Radius(RadiusMedium),
		style.Background(FieldSurface),
		style.NoShrink(true),
	)
	// SearchToolModeOption 是模式切换控件中的一个选项。
	SearchToolModeOption = style.Of(
		style.Padding(SpaceXS, SpaceSM),
		style.Radius(RadiusSmall),
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.Hover(style.Background(RowHover)),
		style.Cursor(style.CursorPointer),
		MotionColors,
	)
	// SearchToolModeOptionActive 是当前选中的模式选项。
	SearchToolModeOptionActive = style.Of(
		style.Background(RowSelected),
		style.TextColor(Accent),
		style.FontWeight(style.Bold),
	)
	// SearchFilterButton 是搜索栏输入框右侧的过滤设置按钮。
	SearchFilterButton = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(SpaceXS),
		style.Padding(SpaceXS, SpaceSM),
		style.Radius(RadiusSmall),
		style.NoShrink(true),
		style.Hover(style.Background(SurfaceHover)),
		style.Focused(style.Background(SurfaceHover)),
		style.Cursor(style.CursorPointer),
		MotionVisibility,
	)
	// SearchFilterButtonActive 是过滤设置展开或存在过滤条件时的按钮底色。
	SearchFilterButtonActive = style.Of(
		style.Background(RowSelected),
	)
	// SearchFilterButtonIcon 是过滤设置按钮里的漏斗图标。
	SearchFilterButtonIcon = style.Of(
		style.Width(16),
		style.Height(16),
		style.TextColor(TextMuted),
	)
	// SearchFilterBadge 是过滤按钮上的数量徽标。
	SearchFilterBadge = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.MinWidth(16),
		style.Height(16),
		style.Padding(0, 4),
		style.Radius(8),
		style.Background(Accent),
		style.NoShrink(true),
	)
	// SearchFilterBadgeText 是数量徽标里的数字文本。
	SearchFilterBadgeText = style.Of(
		style.FontSize(10),
		style.FontWeight(style.Bold),
		style.TextColor(style.Palette.AccentText),
		style.NoWrap(true),
	)

	// SearchFilters 是搜索栏下方的过滤条件标记行。
	SearchFilters = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceXS),
		style.Padding(0, SpaceMD, SpaceSM, SpaceMD),
		style.NoShrink(true),
	)
	// FilterPanel 是内容区顶部展开的过滤设置面板。
	FilterPanel = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Gap(SpaceSM),
		style.Padding(SpaceSM, SpaceMD),
		style.Margin(0, 0, SpaceSM, 0),
		style.Radius(RadiusMedium),
		style.Background(FieldSurface),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.NoShrink(true),
	)
	// FilterPanelHeader 是过滤设置面板的标题行。
	FilterPanelHeader = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceSM),
	)
	// FilterPanelTitle 是过滤设置面板标题。
	FilterPanelTitle = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
		style.FontWeight(style.Bold),
	)
	// FilterPanelClose 是过滤设置面板右上角的关闭按钮。
	FilterPanelClose = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Width(24),
		style.Height(24),
		style.Radius(RadiusSmall),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(RowHover)),
		MotionColors,
	)
	// FilterPanelCloseIcon 是关闭按钮里的图标。
	FilterPanelCloseIcon = style.Of(
		style.Width(12),
		style.Height(12),
		style.TextColor(TextMuted),
	)
	// FilterKinds 是过滤类型的单选标签行。
	FilterKinds = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceXS),
	)
	// FilterKind 是一个过滤类型选项。
	FilterKind = style.Of(
		style.Padding(SpaceXS, SpaceMD),
		style.Radius(RadiusSmall),
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.Hover(style.Background(RowHover)),
		style.Cursor(style.CursorPointer),
		MotionColors,
	)
	// FilterKindActive 是当前选中的过滤类型选项。
	FilterKindActive = style.Of(
		style.Background(RowSelected),
		style.TextColor(Accent),
		style.FontWeight(style.Bold),
	)
	// FilterPanelRow 是过滤值输入与添加按钮所在的行。
	FilterPanelRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceSM),
	)
	// FilterPanelInput 是过滤设置面板里的值输入框。
	FilterPanelInput = style.Of(
		style.Grow(1),
		style.MinWidth(0),
		style.MinHeight(34),
		style.Padding(SpaceXS, SpaceSM),
		style.FontSize(FontBody),
		style.Background(Background),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.Radius(RadiusSmall),
		MotionColors,
	)
	// FilterPanelHint 是当前过滤类型的语法示例说明。
	FilterPanelHint = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
	)
	// FilterPanelError 是过滤条件解析失败时的提示。
	FilterPanelError = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(Danger),
	)
	// SearchFilterChip 是一个过滤条件标记：转化后的文案加移除按钮。
	SearchFilterChip = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceXS),
		style.Padding(SpaceXS, SpaceSM),
		style.Radius(RadiusMedium),
		style.Background(FieldSurface),
		style.NoShrink(true),
	)
	// SearchFilterChipText 是过滤条件标记里的文案。
	SearchFilterChipText = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(Text),
		style.SingleLine(true),
	)
	// SearchFilterClose 是过滤条件标记里的移除按钮。
	SearchFilterClose = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Width(16),
		style.Height(16),
		style.Radius(RadiusSmall),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(RowHover)),
		MotionColors,
	)
	// SearchFilterCloseIcon 是过滤条件移除按钮里的关闭图标。
	SearchFilterCloseIcon = style.Of(
		style.Width(10),
		style.Height(10),
		style.TextColor(TextMuted),
	)

	// SearchEngineTrigger 是网页模式下搜索栏右侧的搜索引擎选择器。
	SearchEngineTrigger = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(6),
		style.Padding(SpaceXS, SpaceSM),
		style.Radius(RadiusSmall),
		style.NoShrink(true),
		style.Hover(style.Background(SurfaceHover)),
		style.Focused(style.Background(SurfaceHover)),
		MotionVisibility,
	)
	// SearchEngineIcon 是选择器上的引擎图标。
	SearchEngineIcon = style.Of(
		style.Width(14),
		style.Height(14),
		style.NoShrink(true),
	)
	// SearchEngineText 是选择器上的引擎名称。
	SearchEngineText = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
	)
	// SearchEngineChevron 是选择器上的展开箭头。
	SearchEngineChevron = style.Of(
		style.Width(14),
		style.Height(14),
		style.TextColor(TextMuted),
	)
	// SearchEngineMenu 是搜索引擎选项的弹出面板。
	SearchEngineMenu = style.Of(
		style.Background(MenuSurface),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.Radius(RadiusMedium),
		style.Padding(SpaceXS),
		style.MinWidth(160),
		MotionMenu,
		MenuEnter,
		MenuExit,
	)
	// SearchEngineDivider 是搜索引擎菜单中新增入口前的分隔线。
	SearchEngineDivider = style.Of(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(Border),
		style.Margin(SpaceXS, 0),
	)
	// SearchEngineOption 是弹出的一个搜索引擎选项。
	SearchEngineOption = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(6, SpaceSM),
		style.Radius(RadiusSmall),
		style.FontSize(FontBody),
		style.Hover(style.Background(MenuHover)),
		style.Focused(style.Background(MenuHover)),
		style.Checked(style.Background(MenuSelected)),
		MotionColors,
	)
	// SearchEngineOptionIcon 是弹出的搜索引擎选项的图标。
	SearchEngineOptionIcon = style.Of(
		style.Width(16),
		style.Height(16),
		style.NoShrink(true),
	)

	// UtilityBar 是内容区下方的工具栏：左侧固定设置入口，右侧动态快捷键提示。
	UtilityBar = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Height(UtilityHeight),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Padding(0, SpaceSM),
		style.NoShrink(true),
	)
	// UtilityLeft 是工具栏左侧的设置入口及其右侧状态标记。
	UtilityLeft = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceSM),
	)
	// UtilityIndexing 是设置入口右侧的索引中状态标记。
	UtilityIndexing = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceXS),
	)
	// UtilityIndexingSpinner 是索引中状态的小尺寸加载指示器。
	UtilityIndexingSpinner = style.Of(
		style.Width(UtilityIcon),
		style.Height(UtilityIcon),
		style.TextColor(TextMuted),
	)
	// UtilityHints 是右侧动态快捷键提示组。
	UtilityHints = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceLG),
	)
	// UtilityHint 是单个快捷键提示：按键帽 + 动作文本。
	UtilityHint = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceXS),
	)
	// UtilityKey 是按键帽，比列表文本更小。
	UtilityKey = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.Background(RowHover),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.Radius(4),
		style.Padding(1, 6),
		style.NoWrap(true),
	)
	// UtilityLabel 是按键对应的动作文本。
	UtilityLabel = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.NoWrap(true),
	)
	// UtilitySettings 是左侧设置入口，图标与文本并排。
	UtilitySettings = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceXS),
		style.Padding(SpaceXS, SpaceXS),
		style.Radius(RadiusSmall),
		style.Hover(style.Background(RowHover)),
		style.Cursor(style.CursorPointer),
		MotionColors,
	)
	// UtilitySettingsIcon 是设置入口的图标。
	UtilitySettingsIcon = style.Of(
		style.Width(UtilityIcon),
		style.Height(UtilityIcon),
		style.TextColor(TextMuted),
	)
	// UtilitySettingsText 是设置入口的文本。
	UtilitySettingsText = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.NoWrap(true),
	)

	// Form 是添加表单的外层：直接平铺在内容区，不套卡片。
	Form = style.Of(
		style.Width(style.Fill),
		style.Grow(1),
		style.Padding(SpaceLG, SpaceXL),
	)
	// FormBody 是表单内容的列，只负责间距和对齐。
	FormBody = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Grow(1),
		style.Gap(SpaceMD),
	)
	// FormTitle 是表单标题。
	FormTitle = style.Of(
		style.FontSize(FontTitle),
		style.TextColor(Text),
	)
	// FormHint 是表单字段的辅助说明。
	FormHint = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
	)
	// FormInput 是表单输入框。
	FormInput = style.Of(
		style.Width(style.Fill),
		style.MinHeight(36),
		style.Padding(SpaceSM, SpaceMD),
		style.FontSize(FontBody),
		style.Background(FieldSurface),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.Radius(RadiusSmall),
		MotionColors,
	)
	// FormError 是表单错误提示。
	FormError = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(Danger),
	)
	// FormActions 是表单按钮行，贴住内容区右下角。
	FormActions = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Justify(style.End),
		style.Gap(SpaceSM),
		style.PaddingTop(SpaceSM),
	)
	// FormSpacer 把按钮推到内容区底部。
	FormSpacer = style.Of(
		style.Grow(1),
		style.MinHeight(SpaceMD),
	)

	// ContextMenu 是右键菜单面板：独立的实色表面，带边框、圆角和短动效。
	ContextMenu = style.Of(
		style.Background(MenuSurface),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.Radius(RadiusMedium),
		style.Padding(SpaceXS),
		style.MinWidth(184),
		MotionMenu,
		MenuEnter,
	)
	// ContextMenuItem 是右键菜单的一行；图标与间距由菜单组件负责，
	// 这里只统一行高、圆角与悬停/聚焦反馈。
	ContextMenuItem = style.Of(
		style.Padding(6, SpaceSM),
		style.Radius(RadiusSmall),
		style.FontSize(FontBody),
	)
	// ContextMenuSeparator 是菜单分组之间的分隔线。
	ContextMenuSeparator = style.Of(
		style.Margin(SpaceXS, 0),
	)

	// Content 是内容区：占满搜索栏下方剩余的高度，列表自己滚动。
	Content = style.Of(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Padding(SpaceXS, 0),
	)
	// Row 是列表行：图标、正文、右侧信息三段式。
	Row = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceMD),
		style.Padding(SpaceSM, SpaceMD),
		style.MinHeight(RowMinHeight),
		style.TextColor(Text),
		style.Radius(RadiusMedium),
		style.Hover(style.Background(RowHover)),
		style.Focused(style.Background(RowHover)),
		MotionColors,
	)
	// EmptyState 是空列表或加载中的提示：图标在上、文本在下，居中。
	EmptyState = style.Of(
		style.Grow(1),
		style.Width(style.Fill),
		style.Direction(style.Vertical),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(SpaceMD),
		style.Padding(SpaceMD),
	)
	// EmptyStateIcon 是空态图标的尺寸与颜色。
	EmptyStateIcon = style.Of(
		style.Width(40),
		style.Height(40),
		style.TextColor(TextMuted),
		MotionColors,
	)
	// EmptyStateText 是空态提示文本。
	EmptyStateText = style.Of(
		style.FontSize(FontBody),
		style.TextColor(TextMuted),
		style.TextAlign(style.Center),
	)
	// RowIcon 是列表行左侧的图标。
	RowIcon = style.Of(
		style.Width(IconRow),
		style.Height(IconRow),
		style.NoShrink(true),
	)
	// RowBody 是列表行中间的名称与路径。
	RowBody = style.Of(
		style.Direction(style.Vertical),
		style.Grow(1),
		style.MinWidth(0),
		style.Gap(SpaceXS),
	)
	// RowTitle 是列表行的名称。
	RowTitle = style.Of(
		style.FontSize(FontTitle),
		style.TextColor(Text),
		style.SingleLine(true),
	)
	// RowHighlight 是名称中命中搜索词的部分：加粗并跟随强调色。
	RowHighlight = style.Of(
		style.FontWeight(style.Bold),
		style.TextColor(Accent),
	)
	// RowDetail 是列表行的路径等次要文本。
	RowDetail = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.SingleLine(true),
	)
	// RowMeta 是列表行右侧的时间与大小。
	RowMeta = style.Of(
		style.Direction(style.Vertical),
		style.Align(style.End),
		style.Gap(SpaceXS),
		style.NoShrink(true),
	)
	// RowMetaText 是右侧时间与大小的文本。
	RowMetaText = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.TextAlign(style.End),
		style.NoWrap(true),
	)

	// HomeGrid 是主页网格内容区的外层：填满搜索栏与工具栏之间剩余的
	// 高度和宽度，内部滚动，保留内边距和单元格间距。
	HomeGrid = style.Of(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Padding(HomeGridPadding),
		style.Gap(HomeGridGap),
		style.Overflow(style.Scroll),
	)
	// HomeCell 是主页网格单元格内的纵向内容：图标在上、名称在下，居中。
	// 6px 内边距放在内容层而不是单元格本身，避免 GridView 尾行空位与
	// 真实单元格的弹性基准宽度不一致。
	HomeCell = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Padding(6),
		style.Gap(6),
	)
	// HomeCellIcon 是主页网格单元格的图标尺寸。
	HomeCellIcon = style.Of(
		style.Width(30),
		style.Height(30),
		style.NoShrink(true),
	)
	// HomeCellName 是主页网格单元格的名称，单行居中省略。
	HomeCellName = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(Text),
		style.TextAlign(style.Center),
		style.SingleLine(true),
		style.Width(style.Fill),
	)

	// MixedTabs 是主页混合搜索结果顶部的类别切换条。
	MixedTabs = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceXS),
		style.Padding(0, SpaceSM, SpaceSM, SpaceSM),
		style.NoShrink(true),
	)
	// MixedTab 是类别切换条中的一个选项，未选中时使用次要文字色。
	MixedTab = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceXS),
		style.Padding(SpaceXS, SpaceMD),
		style.Radius(RadiusMedium),
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.Hover(style.Background(RowHover)),
		style.Cursor(style.CursorPointer),
		MotionColors,
	)
	// MixedTabActive 是当前选中的类别标签：强调色文字、加粗并加底色。
	MixedTabActive = style.Of(
		style.Background(RowSelected),
		style.TextColor(Accent),
		style.FontWeight(style.Bold),
	)
	// MixedTabIcon 是类别标签左侧的图标尺寸。
	MixedTabIcon = style.Of(
		style.Width(14),
		style.Height(14),
		style.NoShrink(true),
	)

	// ClipboardSplit 是剪贴板模式内容区：左侧历史列表，右侧预览。
	ClipboardSplit = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Gap(SpaceMD),
	)
	// ClipboardListColumn 是左侧历史列表的列，宽度随面板伸缩但有上下限。
	ClipboardListColumn = style.Of(
		style.Width(style.Percent(42)),
		style.MinWidth(200),
		style.MaxWidth(380),
		style.Height(style.Fill),
		style.MinHeight(0),
	)
	// ClipboardDivider 是列表与预览之间的竖向分隔线。
	ClipboardDivider = style.Of(
		style.Width(1),
		style.Height(style.Fill),
		style.Background(Border),
		style.NoShrink(true),
	)
	// ClipboardPreview 是右侧预览列。
	ClipboardPreview = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Grow(1),
		style.MinWidth(0),
		style.MinHeight(0),
		style.Gap(SpaceSM),
	)
	// ClipboardPreviewScroll 让右侧内容（预览、元数据、格式）整体滚动。
	ClipboardPreviewScroll = style.Of(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Padding(SpaceMD),
	)
	// ClipboardPreviewContent 是预览滚动区内的纵向内容列。
	ClipboardPreviewContent = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Gap(SpaceMD),
	)
	// ClipboardPreviewHeader 是类型图标、类型名称与复制时间的标题行。
	ClipboardPreviewHeader = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(SpaceSM, SpaceMD, 0, SpaceMD),
	)
	// ClipboardPreviewKindIcon 是预览标题里的类型图标。
	ClipboardPreviewKindIcon = style.Of(
		style.Width(20),
		style.Height(20),
		style.NoShrink(true),
	)
	// ClipboardPreviewTitle 是预览标题里的类型名称。
	ClipboardPreviewTitle = style.Of(
		style.FontSize(FontTitle),
		style.TextColor(Text),
	)
	// FilePreviewTitle 是文件预览标题行里的文件名，单行显示并把剩余空间
	// 留给右侧时间。
	FilePreviewTitle = style.Of(
		style.FontSize(FontTitle),
		style.TextColor(Text),
		style.SingleLine(true),
		style.Grow(1),
		style.MinWidth(0),
	)
	// ClipboardPreviewBox 是文本等内容的预览框。
	ClipboardPreviewBox = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Padding(SpaceMD),
		style.Radius(RadiusMedium),
		style.Background(FieldSurface),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.Gap(SpaceSM),
	)
	// ClipboardPreviewImageBox 是图片预览框：固定高度并居中，保持比例。
	ClipboardPreviewImageBox = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Height(ClipboardPreviewHeight),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Padding(SpaceSM),
		style.Radius(RadiusMedium),
		style.Background(FieldSurface),
		style.BorderWidth(1),
		style.BorderColor(Border),
	)
	// ClipboardPreviewImage 是图片预览元素，在框内按比例完整显示。
	ClipboardPreviewImage = style.Of(
		style.Width(style.Fill),
		style.Height(style.Fill),
	)
	// ClipboardPreviewText 是文本预览正文，长单词/URL 也能断行。
	ClipboardPreviewText = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
		style.BreakAll(true),
	)
	// ClipboardPreviewPlaceholder 是图片加载中或无法预览时的占位文本。
	ClipboardPreviewPlaceholder = style.Of(
		style.FontSize(FontBody),
		style.TextColor(TextMuted),
	)
	// ClipboardSectionLabel 是“元数据”“格式”等分区标题。
	ClipboardSectionLabel = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
	)
	// ClipboardMetaRow 是一行元数据：左侧标签，右侧值。
	ClipboardMetaRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Start),
		style.Gap(SpaceMD),
	)
	// ClipboardMetaLabel 是元数据的标签列。
	ClipboardMetaLabel = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.Width(80),
		style.NoShrink(true),
	)
	// ClipboardMetaValue 是元数据的值，可换行。
	ClipboardMetaValue = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
		style.Grow(1),
		style.MinWidth(0),
		style.BreakAll(true),
	)
	// ClipboardFileRow 是文件预览中的一行。
	ClipboardFileRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(SpaceXS, 0),
	)

	// SettingsRoot 是设置窗口的根布局：普通不透明窗口，内容平铺在可滚动
	// 区域里，不使用亚克力面板的半透明背景。
	SettingsRoot = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(Background),
		style.TextColor(Text),
	)
	// SettingsTitleBar 是自绘标题栏：整行可拖动窗口，右侧放窗口按钮。
	SettingsTitleBar = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Height(WindowTitleBarHeight),
		style.Align(style.Center),
		style.Padding(0, 0, 0, SpaceLG),
		style.NoShrink(true),
	)
	// SettingsTitle 是标题栏中的窗口标题。
	SettingsTitle = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
	)
	// SettingsWindowControls 是标题栏右侧的窗口按钮组。
	SettingsWindowControls = style.Of(
		style.Direction(style.Horizontal),
		style.Height(style.Fill),
		style.Align(style.Center),
	)
	// SettingsWindowButton 是自绘的最小化与最大化/还原按钮。
	SettingsWindowButton = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Width(WindowButtonWidth),
		style.Height(WindowTitleBarHeight),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(SurfaceHover)),
		style.Focused(style.Background(SurfaceHover)),
		MotionColors,
	)
	// SettingsWindowCloseButton 是关闭按钮：悬停时显示标准红色底。
	SettingsWindowCloseButton = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Width(WindowButtonWidth),
		style.Height(WindowTitleBarHeight),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(WindowCloseHover)),
		style.Focused(style.Background(WindowCloseHover)),
		MotionColors,
	)
	// SettingsWindowIcon 是窗口按钮中的图标。
	SettingsWindowIcon = style.Of(
		style.Width(WindowButtonIcon),
		style.Height(WindowButtonIcon),
		style.TextColor(Text),
	)
	// SettingsWindowCloseIcon 是关闭按钮图标：悬停红色底时转为白色。
	SettingsWindowCloseIcon = style.Of(
		style.Width(WindowButtonIcon),
		style.Height(WindowButtonIcon),
		style.TextColor(Text),
		style.GroupHover(style.TextColor(style.RGBA(255, 255, 255, 1))),
	)
	// SettingsScroll 是设置页面的滚动区域。
	SettingsScroll = style.Of(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
		style.Padding(SpaceXL, SpaceXL),
	)
	// SettingsSection 是设置页面里的一个分组，直接平铺，不套卡片。
	SettingsSection = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Gap(SpaceXS),
	)
	// SettingsSectionTitle 是分组标题。
	SettingsSectionTitle = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.FontWeight(style.Bold),
		style.Padding(SpaceSM, 0, SpaceXS, SpaceXS),
	)
	// SettingsRow 是一行设置项：左侧标题和说明，右侧控件。
	SettingsRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceMD),
		style.Padding(SpaceSM, SpaceSM),
		style.MinHeight(RowMinHeight),
		style.Radius(RadiusMedium),
	)
	// SettingsRowText 是设置项左侧的标题与说明。
	SettingsRowText = style.Of(
		style.Direction(style.Vertical),
		style.Grow(1),
		style.MinWidth(0),
		style.Gap(2),
	)
	// SettingsRowTitle 是设置项标题。
	SettingsRowTitle = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
	)
	// SettingsRowHint 是设置项说明。
	SettingsRowHint = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
	)
	// SettingsRowValue 是诊断等设置项右侧的值文本。
	SettingsRowValue = style.Of(
		style.FontSize(FontBody),
		style.TextColor(TextMuted),
		style.SingleLine(true),
		style.NoShrink(true),
	)
	// SettingsError 是设置项失败时的提示。
	SettingsError = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(Danger),
		style.Padding(SpaceXS, SpaceSM),
	)
	// SettingsSectionHeader 是带右侧操作的设置分组标题行。
	SettingsSectionHeader = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Gap(SpaceSM),
		style.Padding(SpaceSM, 0, SpaceXS, SpaceXS),
	)
	// SettingsSectionHeading 是标题行中的分组标题。
	SettingsSectionHeading = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.FontWeight(style.Bold),
	)
	// SettingsSegmented 是两三个选项组成的单选分段控件外框。
	SettingsSegmented = style.Of(
		style.Direction(style.Horizontal),
		style.Gap(2),
		style.Padding(3),
		style.Radius(RadiusMedium),
		style.Background(FieldSurface),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.NoShrink(true),
	)
	// SettingsSegment 是分段控件中的一个选项。
	SettingsSegment = style.Of(
		style.Padding(SpaceXS, SpaceMD),
		style.Radius(RadiusSmall),
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(RowHover)),
		MotionColors,
	)
	// SettingsSegmentActive 是当前选中的分段选项。
	SettingsSegmentActive = style.Of(
		style.Background(RowSelected),
		style.TextColor(Accent),
		style.FontWeight(style.Bold),
	)
	// SettingsSectionHint 是分组末尾的补充说明。
	SettingsSectionHint = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.Padding(0, SpaceSM),
	)
	// SettingsIgnoreList 是忽略路径列表的可滚动容器。
	SettingsIgnoreList = style.Of(
		style.Width(style.Fill),
		style.Height(IgnoreListHeight),
		style.Padding(SpaceXS, SpaceSM),
		style.BorderWidth(1),
		style.BorderColor(Border),
		style.Radius(RadiusMedium),
	)
	// SettingsIgnoreRow 是忽略路径列表中的一行：复选框、路径名、删除按钮。
	SettingsIgnoreRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(SpaceXS, SpaceXS),
		style.MinHeight(34),
		style.Radius(RadiusSmall),
		style.Hover(style.Background(RowHover)),
		style.Cursor(style.CursorPointer),
		MotionColors,
	)
	// SettingsShortcutRecorder 是设置项右侧的快捷键录制控件，固定宽度避免行内跳动。
	SettingsShortcutRecorder = style.Of(
		style.Width(220),
		style.NoShrink(true),
	)
	// SettingsIgnorePath 是忽略路径行的目录名。
	SettingsIgnorePath = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
		style.Grow(1),
		style.MinWidth(0),
		style.SingleLine(true),
	)
	// SettingsActionRow 是忽略路径列表下方操作按钮的行：重建索引靠左，
	// 保存靠右。
	SettingsActionRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Padding(SpaceSM, SpaceSM),
	)
	// DangerButton 是危险操作按钮（如重建索引）：文本和边框使用危险色。
	DangerButton = style.Of(
		style.TextColor(Danger),
		style.BorderColor(Danger),
		style.Hover(style.Background(SurfaceHover), style.TextColor(Danger)),
		style.Pressed(style.Background(SurfacePressed), style.TextColor(Danger)),
	)

	// EngineRow 是设置页的搜索引擎行：图标、名称与地址、默认标记、删除按钮。
	EngineRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceMD),
		style.Padding(SpaceSM, SpaceSM),
		style.MinHeight(RowMinHeight),
		style.Radius(RadiusMedium),
		style.TextColor(Text),
		style.Hover(style.Background(RowHover)),
		style.Focused(style.Background(RowHover)),
		style.Cursor(style.CursorPointer),
		MotionColors,
	)
	// EngineRowIcon 是搜索引擎行的图标。
	EngineRowIcon = style.Of(
		style.Width(IconRow),
		style.Height(IconRow),
		style.NoShrink(true),
	)
	// EngineRowText 是引擎名称和地址。
	EngineRowText = style.Of(
		style.Direction(style.Vertical),
		style.Grow(1),
		style.MinWidth(0),
		style.Gap(2),
	)
	// EngineRowName 是引擎名称。
	EngineRowName = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
		style.SingleLine(true),
	)
	// EngineRowURL 是引擎搜索地址。
	EngineRowURL = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.SingleLine(true),
	)
	// EngineDefaultBadge 是“默认”标记：勾选图标加文字。
	EngineDefaultBadge = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Gap(SpaceXS),
		style.NoShrink(true),
	)
	// EngineDefaultIcon 是默认标记的勾选图标。
	EngineDefaultIcon = style.Of(
		style.Width(14),
		style.Height(14),
		style.TextColor(Accent),
	)
	// EngineDefaultText 是默认标记的文字。
	EngineDefaultText = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(Accent),
	)
	// SettingsDeleteButton 是搜索引擎删除按钮。
	SettingsDeleteButton = style.Of(
		style.Direction(style.Horizontal),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Width(28),
		style.Height(28),
		style.NoShrink(true),
		style.Radius(RadiusSmall),
		style.Cursor(style.CursorPointer),
		style.Hover(style.Background(RowSelected)),
		MotionColors,
	)
	// SettingsDeleteIcon 是删除按钮中的图标。
	SettingsDeleteIcon = style.Of(
		style.Width(WindowButtonIcon),
		style.Height(WindowButtonIcon),
		style.TextColor(TextMuted),
	)
	// SettingsAddRow 是“添加搜索引擎”入口，和引擎行同样的平铺样式。
	SettingsAddRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(SpaceSM, SpaceSM),
		style.MinHeight(RowMinHeight),
		style.Radius(RadiusMedium),
		style.TextColor(Accent),
		style.Hover(style.Background(RowHover)),
		style.Focused(style.Background(RowHover)),
		style.Cursor(style.CursorPointer),
		MotionColors,
	)
	// SettingsAddIcon 是添加入口的加号图标。
	SettingsAddIcon = style.Of(
		style.Width(16),
		style.Height(16),
		style.TextColor(Accent),
	)
	// SettingsAddText 是添加入口的文本。
	SettingsAddText = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Accent),
	)
	// FileDialogOverlay 是标准文件对话框下方搜索浮层的根容器。
	FileDialogOverlay = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(MenuSurface),
	)
	// FileDialogInputBar 是浮层顶部的搜索输入行。
	FileDialogInputBar = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Height(FileDialogInputHeight),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(0, SpaceMD),
		style.NoShrink(true),
	)
	// FileDialogSearchIcon 是搜索输入行左侧的放大镜。
	FileDialogSearchIcon = style.Of(
		style.Width(16),
		style.Height(16),
		style.TextColor(TextMuted),
		style.NoShrink(true),
	)
	// FileDialogInput 是浮层的搜索输入框：透明背景，占满输入行剩余宽度。
	FileDialogInput = style.Of(
		style.Grow(1),
		style.MinWidth(0),
		style.FontSize(FontTitle),
		style.Padding(SpaceXS, SpaceXS),
		style.Background(style.Transparent),
		style.BorderColor(style.Transparent),
		style.Focused(style.BorderColor(style.Transparent)),
		style.Hover(style.Background(style.Transparent), style.BorderColor(style.Transparent)),
		MotionFade,
	)
	// FileDialogDivider 是输入行与结果区之间的分隔线。
	FileDialogDivider = style.Of(
		style.Width(style.Fill),
		style.Height(FileDialogDividerHeight),
		style.Background(Border),
		style.NoShrink(true),
	)
	// FileDialogPanel 是结果/状态区域，底部留出一点空隙。
	FileDialogPanel = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Padding(0, 0, FileDialogPanelPaddingBottom, 0),
		style.NoShrink(true),
	)
	// FileDialogResultRow 是一条文件或文件夹结果行。
	FileDialogResultRow = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Height(FileDialogResultHeight),
		style.Align(style.Center),
		style.Padding(0, SpaceMD),
		style.Gap(SpaceSM),
		style.NoShrink(true),
	)
	// FileDialogResultIcon 是结果行左侧的文件/文件夹图标。
	FileDialogResultIcon = style.Of(
		style.Width(IconRow),
		style.Height(IconRow),
		style.TextColor(TextMuted),
		style.NoShrink(true),
	)
	// FileDialogResultBody 是结果行中名称与父目录的纵向容器。
	FileDialogResultBody = style.Of(
		style.Direction(style.Vertical),
		style.Grow(1),
		style.MinWidth(0),
		style.Gap(2),
	)
	// FileDialogResultRowSelected 是当前选中结果行的高亮背景。
	FileDialogResultRowSelected = style.Of(
		style.Background(RowSelected),
	)
	// FileDialogResultName 是结果行中的名称。
	FileDialogResultName = style.Of(
		style.FontSize(FontBody),
		style.TextColor(Text),
		style.SingleLine(true),
	)
	// FileDialogResultPath 是结果行中的父目录路径。
	FileDialogResultPath = style.Of(
		style.FontSize(FontCaption),
		style.TextColor(TextMuted),
		style.SingleLine(true),
	)
	// FileDialogStatus 是加载、无结果或跳转失败时的状态行容器。
	FileDialogStatus = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Height(FileDialogStatusHeight),
		style.Align(style.Center),
		style.Gap(SpaceSM),
		style.Padding(0, SpaceMD),
		style.NoShrink(true),
	)
	// FileDialogStatusText 是状态行中的文本。
	FileDialogStatusText = style.Of(
		style.Grow(1),
		style.MinWidth(0),
		style.FontSize(FontBody),
		style.TextColor(TextMuted),
		style.SingleLine(true),
	)
	// FileDialogStatusError 是跳转失败等错误状态下的文本颜色。
	FileDialogStatusError = style.Of(
		style.TextColor(Danger),
	)

	// SettingsForm 是设置页内展开的添加引擎表单。
	SettingsForm = style.Of(
		style.Direction(style.Vertical),
		style.Width(style.Fill),
		style.Gap(SpaceSM),
		style.Padding(SpaceMD, SpaceMD),
		style.Margin(SpaceXS, 0, 0, 0),
		style.Radius(RadiusMedium),
		style.BorderWidth(1),
		style.BorderColor(Border),
	)
	// SettingsFormActions 是表单按钮行。
	SettingsFormActions = style.Of(
		style.Direction(style.Horizontal),
		style.Width(style.Fill),
		style.Justify(style.End),
		style.Gap(SpaceSM),
		style.PaddingTop(SpaceXS),
	)
)
