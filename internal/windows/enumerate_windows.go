//go:build windows

package windows

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	gwlExStyle  = -20
	wsExToolWin = 0x00000080
	dwmwaCloak  = 14
	swRestore   = 9

	processQueryLimitedInformation = 0x1000
)

var exStyleIndex = int32(gwlExStyle)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procEnumWindows               = user32.NewProc("EnumWindows")
	procIsWindow                  = user32.NewProc("IsWindow")
	procIsWindowVisible           = user32.NewProc("IsWindowVisible")
	procIsIconic                  = user32.NewProc("IsIconic")
	procGetWindowTextLengthW      = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW            = user32.NewProc("GetWindowTextW")
	procGetClassNameW             = user32.NewProc("GetClassNameW")
	procGetWindowLongW            = user32.NewProc("GetWindowLongW")
	procGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	procDwmGetWindowAttribute     = dwmapi.NewProc("DwmGetWindowAttribute")
	procGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procShowWindowAsync           = user32.NewProc("ShowWindowAsync")
	procBringWindowToTop          = user32.NewProc("BringWindowToTop")
	procSetFocus                  = user32.NewProc("SetFocus")
	procAttachThreadInput         = user32.NewProc("AttachThreadInput")
	procGetCurrentThreadId        = kernel32.NewProc("GetCurrentThreadId")
	procOpenProcess               = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle               = kernel32.NewProc("CloseHandle")
)

// 这些窗口属于桌面或任务栏外壳，不在 Alt+Tab 列表中。
var shellClasses = map[string]bool{
	"Progman":                true,
	"WorkerW":                true,
	"Shell_TrayWnd":          true,
	"Shell_SecondaryTrayWnd": true,
}

var (
	enumMu          sync.Mutex
	enumWindows     []Window
	enumProcessName map[uint32]string
	ownProcessID    = uint32(os.Getpid())
	enumCallback    = syscall.NewCallback(enumWindowProc)
)

// List 返回当前可见、有标题、未 cloaked 的顶层窗口（最上层在前），
// 跳过本进程窗口、工具窗口和桌面/任务栏外壳窗口。
func List() ([]Window, error) {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumWindows = enumWindows[:0]
	enumProcessName = make(map[uint32]string)
	r1, _, callErr := procEnumWindows.Call(enumCallback, 0)
	if r1 == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, errors.New("windows: EnumWindows failed")
	}
	result := make([]Window, len(enumWindows))
	copy(result, enumWindows)
	return result, nil
}

func enumWindowProc(hwnd uintptr, _ uintptr) uintptr {
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	style, _, _ := procGetWindowLongW.Call(hwnd, uintptr(uint32(exStyleIndex)))
	if style&wsExToolWin != 0 {
		return 1
	}
	if shellClasses[className(hwnd)] {
		return 1
	}
	var cloaked uint32
	hr, _, _ := procDwmGetWindowAttribute.Call(
		hwnd,
		dwmwaCloak,
		uintptr(unsafe.Pointer(&cloaked)),
		unsafe.Sizeof(cloaked),
	)
	if hr == 0 && cloaked != 0 {
		return 1
	}
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return 1
	}
	buffer := make([]uint16, int(length)+1)
	copied, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if copied == 0 {
		return 1
	}
	title := strings.TrimSpace(syscall.UTF16ToString(buffer[:int(copied)]))
	if title == "" {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == ownProcessID {
		return 1
	}
	process, ok := enumProcessName[pid]
	if !ok {
		process = processName(pid)
		enumProcessName[pid] = process
	}
	enumWindows = append(enumWindows, Window{
		Handle:    hwnd,
		Title:     title,
		Process:   process,
		ProcessID: pid,
	})
	return 1
}

func className(hwnd uintptr) string {
	var buffer [256]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buffer[:int(n)])
}

func processName(pid uint32) string {
	handle, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return ""
	}
	defer procCloseHandle.Call(handle)
	buffer := make([]uint16, 1024)
	size := uint32(len(buffer))
	ok, _, _ := procQueryFullProcessImageName.Call(handle, 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)))
	if ok == 0 || size == 0 {
		return ""
	}
	return filepath.Base(syscall.UTF16ToString(buffer[:size]))
}

// Activate 把指定窗口切到前台；最小化的窗口会先恢复。直接
// SetForegroundWindow 失败时临时把当前线程输入队列附加到前台窗口和
// 目标窗口的线程上重试。
func Activate(hwnd uintptr) error {
	if hwnd == 0 {
		return errors.New("windows: invalid window handle")
	}
	if ok, _, _ := procIsWindow.Call(hwnd); ok == 0 {
		return errors.New("windows: window no longer exists")
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindowAsync.Call(hwnd, swRestore)
	}
	if ok, _, _ := procSetForegroundWindow.Call(hwnd); ok != 0 {
		return nil
	}
	foreground, _, _ := procGetForegroundWindow.Call()
	targetThread, _, _ := procGetWindowThreadProcessId.Call(hwnd, 0)
	currentThread, _, _ := procGetCurrentThreadId.Call()
	var foregroundThread uintptr
	if foreground != 0 {
		foregroundThread, _, _ = procGetWindowThreadProcessId.Call(foreground, 0)
	}
	attachedTarget := false
	if currentThread != 0 && targetThread != 0 && currentThread != targetThread {
		if ok, _, _ := procAttachThreadInput.Call(currentThread, targetThread, 1); ok != 0 {
			attachedTarget = true
		}
	}
	attachedForeground := false
	if currentThread != 0 && foregroundThread != 0 &&
		foregroundThread != currentThread && foregroundThread != targetThread {
		if ok, _, _ := procAttachThreadInput.Call(currentThread, foregroundThread, 1); ok != 0 {
			attachedForeground = true
		}
	}
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	procSetFocus.Call(hwnd)
	if attachedTarget {
		procAttachThreadInput.Call(currentThread, targetThread, 0)
	}
	if attachedForeground {
		procAttachThreadInput.Call(currentThread, foregroundThread, 0)
	}
	if foreground, _, _ = procGetForegroundWindow.Call(); foreground == hwnd {
		return nil
	}
	return errors.New("windows: could not bring window to the foreground")
}
