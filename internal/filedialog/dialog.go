package filedialog

// Rect 是屏幕物理像素坐标下的矩形。
type Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func (r Rect) Width() int32  { return r.Right - r.Left }
func (r Rect) Height() int32 { return r.Bottom - r.Top }

// Dialog 是当前激活的标准文件对话框及其位置。
type Dialog struct {
	HWND   uintptr
	Bounds Rect
}

// DIPRect 是 MyGo 屏幕 DIP 坐标下的矩形。
type DIPRect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Callbacks 接收对话框状态变化；回调在监听 goroutine 中调用，调用方需要
// 自行投递到 UI 主线程。
type Callbacks struct {
	OnDialog func(Dialog)
	OnHide   func()
}
