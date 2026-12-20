//go:build !windows

package filedialog

import "errors"

// Watcher 在非 Windows 平台为空实现，保持应用跨平台编译。
type Watcher struct{}

func StartWatcher(Callbacks) (*Watcher, error) { return &Watcher{}, nil }

func (w *Watcher) SetOverlayWindow(uintptr) {}
func (w *Watcher) Refresh()                 {}
func (w *Watcher) Stop()                    {}

func DialogDIPGeometry(uintptr, Rect, int) (DIPRect, DIPRect, bool) {
	return DIPRect{}, DIPRect{}, false
}

func FocusWindow(uintptr) bool { return false }

func NavigateToFolder(uintptr, string) error {
	return errors.New("filedialog: Windows only")
}
