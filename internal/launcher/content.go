package launcher

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// HighlightRange 是 Name 中需要高亮的字符范围，单位是 rune 下标，左闭右开。
type HighlightRange struct {
	Start int
	End   int
}

// ItemId 是条目的稳定标识，格式为 "来源:标识"：冒号前的来源说明条目是
// 什么，冒号后的部分由来源决定。动作项以 "action:" 开头，应用是
// "app:"+应用 ID，文件是 "file:"+路径，书签是 "bookmark:"+书签 ID。
type ItemId string

// ContentItem 是 ContentPane 展示的一行，可以是任意类型。
type ContentItem struct {
	// Id 是条目的稳定标识：列表按它建行，选中态也按它记录。
	Id ItemId
	// Icon 是行图标，解码一次后复用：应用、文件是 *ui.Bitmap，
	// 模式、书签是 *ui.SVG；nil 表示没有图标。
	Icon ui.ImageSource
	// IconKey 是异步图标的缓存键，如应用路径；行第一次显示时才创建
	// 图标信号并加载，为空时使用静态 Icon。
	IconKey string
	// IconColor 是 SVG 图标的颜色；位图图标自带颜色，忽略它。
	// 零值跟随文本颜色。
	IconColor style.Color
	// Name 是条目的主文本。
	Name string
	// Highlights 是 Name 中命中搜索词的范围：界面会加粗并用强调色标注。
	// 为空时按普通文本显示。
	Highlights []HighlightRange
	// Path 是条目的路径或地址，为空时不显示。
	Path string
	// Size 是条目的大小（字节）；-1 表示未知，不显示。
	Size int64
	// LatestTime 是最后更新时间；零值表示未知，不显示。
	LatestTime time.Time
	// CopyText 是内置小工具合成条目要复制到剪贴板的文本；普通条目为空。
	CopyText string
}
