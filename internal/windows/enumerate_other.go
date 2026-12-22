//go:build !windows

package windows

import "errors"

// List 在非 Windows 平台没有可枚举的顶层窗口。
func List() ([]Window, error) {
	return nil, nil
}

// Activate 在非 Windows 平台不支持窗口切换。
func Activate(uintptr) error {
	return errors.New("windows: window switching is only supported on Windows")
}
