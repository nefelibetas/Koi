//go:build windows

package filedialog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// navigateMu 串行化对话框导航，避免连续确认两个结果时相互抢占焦点、
// 覆盖文件名输入框或竞争 LockWindowUpdate。
var navigateMu sync.Mutex

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shcore   = syscall.NewLazyDLL("shcore.dll")

	procSetWinEventHook          = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent           = user32.NewProc("UnhookWinEvent")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procPeekMessageW             = user32.NewProc("PeekMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW       = user32.NewProc("PostThreadMessageW")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procSetFocus                 = user32.NewProc("SetFocus")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procFindWindowExW            = user32.NewProc("FindWindowExW")
	procGetDlgCtrlID             = user32.NewProc("GetDlgCtrlID")
	procGetDlgItem               = user32.NewProc("GetDlgItem")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procIsWindow                 = user32.NewProc("IsWindow")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procGetParent                = user32.NewProc("GetParent")
	procGetGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	procSendInput                = user32.NewProc("SendInput")
	procSendMessageW             = user32.NewProc("SendMessageW")
	procLockWindowUpdate         = user32.NewProc("LockWindowUpdate")
	procRedrawWindow             = user32.NewProc("RedrawWindow")
	procGetAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	procMonitorFromRect          = user32.NewProc("MonitorFromRect")
	procMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow          = user32.NewProc("GetDpiForWindow")

	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procGetDpiForMonitor      = shcore.NewProc("GetDpiForMonitor")
	procGetCurrentThreadID    = kernel32.NewProc("GetCurrentThreadId")
)

const (
	eventSystemForeground     = 0x0003
	eventObjectCreate         = 0x8000
	eventObjectDestroy        = 0x8001
	eventObjectShow           = 0x8002
	eventObjectHide           = 0x8003
	eventObjectLocationChange = 0x800B
	winEventOutOfContext      = 0x0000
	dwmwaExtendedFrameBounds  = 9
	monitorDefaultToNearest   = 2
	mdteffectiveDPI           = 0
	pmNoRemove                = 0x0000
	wmQuit                    = 0x0012
	wmGetText                 = 0x000D
	emSetSel                  = 0x00B1
	emReplaceSel              = 0x00C2
	rdwInvalidate             = 0x0001
	rdwErase                  = 0x0004
	rdwFrame                  = 0x0400
	rdwAllChildren            = 0x0080
	rdwUpdateNow              = 0x0100
	vkShift                   = 0x10
	vkControl                 = 0x11
	vkMenu                    = 0x12
	vkReturn                  = 0x0D
	vkLWin                    = 0x5B
	vkRWin                    = 0x5C
	vkL                       = 0x4C
	vkD                       = 0x44
	keyEventFKeyUp            = 0x0002
	keyEventUnicode           = 0x0004
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winPoint struct {
	X int32
	Y int32
}

type winMsg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       winPoint
	LPrivate uint32
}

type guiThreadInfo struct {
	Size        uint32
	Flags       uint32
	Active      uintptr
	Focus       uintptr
	Capture     uintptr
	MenuOwner   uintptr
	MoveSize    uintptr
	CaretHandle uintptr
	CaretRect   winRect
}

type winMonitorInfo struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
}

func winClassName(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [256]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func processID(hwnd uintptr) uint32 {
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func threadID(hwnd uintptr) uint32 {
	if hwnd == 0 {
		return 0
	}
	tid, _, _ := procGetWindowThreadProcessID.Call(hwnd, 0)
	return uint32(tid)
}

func isWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func isWindowVisible(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

func isIconic(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsIconic.Call(hwnd)
	return r != 0
}

func parentWindow(hwnd uintptr) uintptr {
	if hwnd == 0 {
		return 0
	}
	p, _, _ := procGetParent.Call(hwnd)
	return p
}

func directChildByClass(parent uintptr, class string) uintptr {
	if parent == 0 || class == "" {
		return 0
	}
	cls, err := syscall.UTF16PtrFromString(class)
	if err != nil {
		return 0
	}
	child, _, _ := procFindWindowExW.Call(parent, 0, uintptr(unsafe.Pointer(cls)), 0)
	return child
}

func dialogItem(hwnd uintptr, id int32) uintptr {
	if hwnd == 0 {
		return 0
	}
	child, _, _ := procGetDlgItem.Call(hwnd, uintptr(id))
	return child
}

func hasAncestor(hwnd, ancestor uintptr) bool {
	for h := hwnd; h != 0; h = parentWindow(h) {
		if h == ancestor {
			return true
		}
	}
	return false
}

func hasAncestorClass(hwnd uintptr, class string) bool {
	for h := hwnd; h != 0; h = parentWindow(h) {
		if winClassName(h) == class {
			return true
		}
	}
	return false
}

// isDialogClass 报告窗口是否为 Win32 公共对话框使用的 #32770 类。
func isDialogClass(hwnd uintptr) bool {
	return winClassName(hwnd) == "#32770"
}

// isFileDialogCandidate 通过现代公共文件对话框的控件结构识别窗口，避免把
// 消息框等普通 #32770 对话框误判成文件选择器。
func isFileDialogCandidate(hwnd uintptr) bool {
	if hwnd == 0 || isDialogClass(hwnd) == false {
		return false
	}
	if !isWindowVisible(hwnd) || isIconic(hwnd) {
		return false
	}
	if pid := processID(hwnd); pid == 0 || pid == uint32(os.Getpid()) {
		return false
	}
	var scan dialogScan
	scanChildren(hwnd, 0, &scan)
	if scan.count == 0 {
		return false
	}
	if scan.duiView && (scan.directUI || scan.shellDefView || scan.addressBand || scan.fileNameCombo) {
		return true
	}
	// 部分 Windows App SDK / 新版选择器不经过 DUIViewWndClassName，但仍保留
	// Explorer 地址栏与 Shell 视图结构。
	return scan.directUI && scan.addressBand && scan.shellDefView
}

type dialogScan struct {
	duiView       bool
	directUI      bool
	shellDefView  bool
	addressBand   bool
	fileNameCombo bool
	count         int
}

func scanChildren(parent uintptr, depth int, scan *dialogScan) {
	if depth > 12 || scan.count >= 2048 {
		return
	}
	var after uintptr
	for {
		child, _, _ := procFindWindowExW.Call(parent, after, 0, 0)
		if child == 0 {
			return
		}
		after = child
		scan.count++
		class := winClassName(child)
		switch class {
		case "DUIViewWndClassName":
			scan.duiView = true
		case "DirectUIHWND":
			scan.directUI = true
		case "SHELLDLL_DefView":
			scan.shellDefView = true
		case "Address Band Root", "Breadcrumb Parent", "Search Box":
			scan.addressBand = true
		case "ComboBoxEx32":
			if id, _, _ := procGetDlgCtrlID.Call(child); int32(id) == 0x047C {
				scan.fileNameCombo = true
			}
		}
		scanChildren(child, depth+1, scan)
		if scan.count >= 2048 {
			return
		}
	}
}

// windowBounds 返回窗口在屏幕物理像素坐标下的可见边框；优先使用 DWM 的
// 扩展边框，避免把 Windows 11 的不可见缩放边框算进去。
func windowBounds(hwnd uintptr) (Rect, bool) {
	if !isWindow(hwnd) {
		return Rect{}, false
	}
	var wr winRect
	r, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&wr)), unsafe.Sizeof(wr))
	if uint32(r) != 0 {
		ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
		if ok == 0 {
			return Rect{}, false
		}
	}
	if wr.Right <= wr.Left || wr.Bottom <= wr.Top {
		return Rect{}, false
	}
	return Rect{Left: wr.Left, Top: wr.Top, Right: wr.Right, Bottom: wr.Bottom}, true
}

func scaled(v, num, den int) int {
	return floorDiv(2*v*num+den, 2*den)
}

func floorDiv(a, b int) int {
	q, r := a/b, a%b
	if r < 0 {
		q--
	}
	return q
}

// DialogDIPGeometry 把对话框物理像素边框换算成 MyGo 屏幕 DIP 坐标，同时返回
// 对话框所在显示器的工作区。minDPI 应取当前所有显示器的最小 DPI，与 MyGo
// 自身的 DIP 空间算法保持一致。
func DialogDIPGeometry(hwnd uintptr, bounds Rect, minDPI int) (dialog, work DIPRect, ok bool) {
	if bounds.Right <= bounds.Left || bounds.Bottom <= bounds.Top {
		return DIPRect{}, DIPRect{}, false
	}
	if minDPI <= 0 {
		minDPI = 96
	}
	var r winRect
	r = winRect{Left: bounds.Left, Top: bounds.Top, Right: bounds.Right, Bottom: bounds.Bottom}
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultToNearest)
	if mon == 0 && hwnd != 0 {
		// MonitorFromRect 在异常输入下失败时退回到窗口所在显示器。
		mon, _, _ = procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	}
	if mon == 0 {
		return DIPRect{}, DIPRect{}, false
	}
	info := winMonitorInfo{Size: uint32(unsafe.Sizeof(winMonitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return DIPRect{}, DIPRect{}, false
	}
	dpi := monitorDPI(mon, hwnd)
	baseX := scaled(int(info.Monitor.Left), 96, minDPI)
	baseY := scaled(int(info.Monitor.Top), 96, minDPI)
	toDIP := func(r winRect) DIPRect {
		return DIPRect{
			X:      baseX + scaled(int(r.Left)-int(info.Monitor.Left), 96, dpi),
			Y:      baseY + scaled(int(r.Top)-int(info.Monitor.Top), 96, dpi),
			Width:  scaled(int(r.Right-r.Left), 96, dpi),
			Height: scaled(int(r.Bottom-r.Top), 96, dpi),
		}
	}
	return toDIP(r), toDIP(info.Work), true
}

func monitorDPI(mon, hwnd uintptr) int {
	if procGetDpiForMonitor.Find() == nil {
		var dx, dy uint32
		r, _, _ := procGetDpiForMonitor.Call(mon, mdteffectiveDPI, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
		if uint32(r) == 0 && dx > 0 {
			return int(dx)
		}
	}
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi > 0 {
			return int(dpi)
		}
	}
	return 96
}

// FocusWindow 把目标窗口带到前台并等待它真正成为前台窗口。直接激活失败时
// 会临时附加前台与目标线程的输入队列，绕过 Windows 的前台锁限制。
func FocusWindow(hwnd uintptr) bool {
	if hwnd == 0 || !isWindow(hwnd) {
		return false
	}
	if foregroundWindow() == hwnd {
		return true
	}
	procSetForegroundWindow.Call(hwnd)
	if foregroundWindow() == hwnd {
		return true
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cur, _, _ := procGetCurrentThreadID.Call()
	fg := foregroundWindow()
	fgTid := uintptr(threadID(fg))
	targetTid := uintptr(threadID(hwnd))
	attachedFg := false
	attachedTarget := false
	if fgTid != 0 && fgTid != cur {
		if ok, _, _ := procAttachThreadInput.Call(cur, fgTid, 1); ok != 0 {
			attachedFg = true
		}
	}
	if targetTid != 0 && targetTid != cur && targetTid != fgTid {
		if ok, _, _ := procAttachThreadInput.Call(cur, targetTid, 1); ok != 0 {
			attachedTarget = true
		}
	}
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	procSetFocus.Call(hwnd)
	if attachedTarget {
		procAttachThreadInput.Call(cur, targetTid, 0)
	}
	if attachedFg {
		procAttachThreadInput.Call(cur, fgTid, 0)
	}
	return waitForeground(hwnd, 150*time.Millisecond)
}

func waitForeground(hwnd uintptr, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if foregroundWindow() == hwnd {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func foregroundWindow() uintptr {
	fg, _, _ := procGetForegroundWindow.Call()
	return fg
}

func asyncKeyDown(vk int) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return uint16(r)&0x8000 != 0
}

func modifiersDown() bool {
	return asyncKeyDown(vkShift) || asyncKeyDown(vkControl) || asyncKeyDown(vkMenu) ||
		asyncKeyDown(vkLWin) || asyncKeyDown(vkRWin) || asyncKeyDown(vkReturn)
}

func waitKeysUp(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for modifiersDown() {
		if time.Now().After(deadline) {
			return errors.New("filedialog: modifier keys are still held")
		}
		time.Sleep(8 * time.Millisecond)
	}
	return nil
}

func sendCtrlL() error {
	inputs := []winInput{
		newKeyInput(vkControl, false),
		newKeyInput(vkL, false),
		newKeyInput(vkL, true),
		newKeyInput(vkControl, true),
	}
	return sendInputs(inputs)
}

func sendEnter() error {
	if err := sendInputs([]winInput{newKeyInput(vkReturn, false)}); err != nil {
		return err
	}
	// 真实键盘按下与抬起之间存在间隔；连续的零间隔事件偶尔会被目标窗口
	// 合并或忽略，导致路径写进了文件名框却没有触发目录跳转。
	time.Sleep(12 * time.Millisecond)
	return sendInputs([]winInput{newKeyInput(vkReturn, true)})
}

func sendAltD() error {
	return sendInputs([]winInput{
		newKeyInput(vkMenu, false),
		newKeyInput(vkD, false),
		newKeyInput(vkD, true),
		newKeyInput(vkMenu, true),
	})
}

// replaceEditText 把编辑框的内容一次性替换成 text。与逐字符 SendInput
// 相比，它不会触发自动完成下拉和逐字重绘，也不会把路径闪给用户。
func replaceEditText(edit uintptr, text string) error {
	if edit == 0 {
		return errors.New("filedialog: edit control is missing")
	}
	units, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	procSendMessageW.Call(edit, emSetSel, 0, ^uintptr(0))
	if len(units) > 0 {
		procSendMessageW.Call(edit, emReplaceSel, 1, uintptr(unsafe.Pointer(&units[0])))
	}
	return nil
}

// editText 读取另一个进程编辑框的文本。
func editText(edit uintptr) string {
	if edit == 0 || !isWindow(edit) {
		return ""
	}
	var buf [1024]uint16
	n, _, _ := procSendMessageW.Call(edit, wmGetText, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// findFileNameEdit 查找对话框底部的文件名/文件夹名输入框。Open 对话框的
// 文件名框位于 ComboBoxEx32 下，Save 对话框位于 DirectUI 的 FloatNotifySink
// 下，文件夹选择器的文件夹名框直接属于 #32770；按最靠下的可见 Edit 识别。
func findFileNameEdit(hwnd uintptr) uintptr {
	if hwnd == 0 || !isWindow(hwnd) {
		return 0
	}
	var best uintptr
	var bestBottom int32
	var found bool
	var walk func(parent uintptr)
	walk = func(parent uintptr) {
		var after uintptr
		for {
			child, _, _ := procFindWindowExW.Call(parent, after, 0, 0)
			if child == 0 {
				return
			}
			after = child
			if winClassName(child) == "Edit" && isWindowVisible(child) &&
				!hasAncestorClass(child, "ReBarWindow32") &&
				!hasAncestorClass(child, "SHELLDLL_DefView") &&
				!hasAncestorClass(child, "SearchEditBoxWrapperClass") {
				var rect winRect
				if ok, _, _ := procGetWindowRect.Call(child, uintptr(unsafe.Pointer(&rect))); ok != 0 {
					if !found || rect.Bottom > bestBottom {
						best = child
						bestBottom = rect.Bottom
						found = true
					}
				}
			}
			walk(child)
		}
	}
	walk(hwnd)
	return best
}

// focusedThreadWindow 返回对话框线程当前拥有键盘焦点的控件。
func focusedThreadWindow(hwnd uintptr) uintptr {
	tid := threadID(hwnd)
	if tid == 0 {
		return 0
	}
	var info guiThreadInfo
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := procGetGUIThreadInfo.Call(uintptr(tid), uintptr(unsafe.Pointer(&info))); ok != 0 {
		return info.Focus
	}
	return 0
}

// focusChildWindow 把键盘焦点交给对话框里的指定控件；跨线程 SetFocus 需要
// 临时附加对话框线程的输入队列，随后恢复独立队列。
func focusChildWindow(hwnd, child uintptr) bool {
	if hwnd == 0 || child == 0 || !isWindow(hwnd) || !isWindow(child) {
		return false
	}
	if focusedThreadWindow(hwnd) == child {
		return true
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cur, _, _ := procGetCurrentThreadID.Call()
	targetTid := uintptr(threadID(hwnd))
	attached := false
	if targetTid != 0 && targetTid != cur {
		if ok, _, _ := procAttachThreadInput.Call(cur, targetTid, 1); ok != 0 {
			attached = true
		}
	}
	procSetFocus.Call(child)
	if attached {
		procAttachThreadInput.Call(cur, targetTid, 0)
	}
	deadline := time.Now().Add(100 * time.Millisecond)
	for {
		if focusedThreadWindow(hwnd) == child {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}

// addressBreadcrumbText 返回地址栏面包屑工具栏的当前文本，用于确认导航已经
// 落到目标目录；导航期间重绘被冻结时该文本仍会更新。
func addressBreadcrumbText(hwnd uintptr) string {
	worker := directChildByClass(hwnd, "WorkerW")
	if worker == 0 {
		return ""
	}
	rebar := directChildByClass(worker, "ReBarWindow32")
	if rebar == 0 {
		return ""
	}
	band := directChildByClass(rebar, "Address Band Root")
	if band == 0 {
		return ""
	}
	progress := directChildByClass(band, "msctls_progress32")
	if progress == 0 {
		return ""
	}
	breadcrumb := directChildByClass(progress, "Breadcrumb Parent")
	if breadcrumb == 0 || !isWindowVisible(breadcrumb) {
		return ""
	}
	toolbar := directChildByClass(breadcrumb, "ToolbarWindow32")
	if toolbar == 0 {
		return ""
	}
	var buf [1024]uint16
	n, _, _ := procSendMessageW.Call(toolbar, wmGetText, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// breadcrumbPath 从地址栏文本（如“地址: C:\Windows”或“Address: C:\Windows”）
// 中取出路径部分。
func breadcrumbPath(text string) string {
	text = strings.TrimSpace(text)
	for _, sep := range []string{": ", "： "} {
		if i := strings.Index(text, sep); i > 0 && !strings.ContainsAny(text[:i], `\/`) {
			return strings.TrimSpace(text[i+len(sep):])
		}
	}
	return text
}

func sameFolderPath(a, b string) bool {
	norm := func(path string) string {
		path = filepath.Clean(strings.TrimSpace(path))
		return strings.TrimRight(path, `\/`)
	}
	a, b = norm(a), norm(b)
	return a != "" && b != "" && strings.EqualFold(a, b)
}

func waitFileNameNavigation(hwnd, edit uintptr, folder string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if sameFolderPath(breadcrumbPath(addressBreadcrumbText(hwnd)), folder) {
			return nil
		}
		if time.Now().After(deadline) {
			// 少数对话框的面包屑文本不提供完整路径；若输入框已被消费（不再是
			// 我们写入的目录路径），视为已跳转。
			if current := findFileNameEdit(hwnd); current == 0 ||
				!strings.EqualFold(strings.TrimSpace(editText(current)), strings.TrimSpace(folder)) {
				return nil
			}
			return errors.New("filedialog: folder did not open")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// navigateViaFileNameEdit 用对话框底部的文件名输入框完成目录跳转：输入目录
// 路径后回车，Explorer 公共对话框会直接进入该目录。它不展开地址栏，也不改变
// 地址栏内容，因此没有可见的地址栏闪动。返回 false 表示未找到输入框，可回退到
// 地址栏方式。
func navigateViaFileNameEdit(hwnd uintptr, folder string) (bool, error) {
	edit := findFileNameEdit(hwnd)
	if edit == 0 {
		return false, nil
	}
	if sameFolderPath(breadcrumbPath(addressBreadcrumbText(hwnd)), folder) {
		return true, nil
	}
	previous := editText(edit)
	restorePrevious := func() {
		current := findFileNameEdit(hwnd)
		if current == 0 || !isWindow(current) {
			return
		}
		for range 2 {
			_ = replaceEditText(current, previous)
			if strings.EqualFold(editText(current), previous) {
				return
			}
		}
	}
	restore := func() {
		restorePrevious()
	}
	const attempts = 3
	for attempt := range attempts {
		if !isWindow(hwnd) || !isWindow(edit) {
			restore()
			return false, errors.New("filedialog: dialog closed during navigation")
		}
		if sameFolderPath(breadcrumbPath(addressBreadcrumbText(hwnd)), folder) {
			restore()
			return true, nil
		}
		// 每次发送回车前都重新确认对话框在前台且焦点确实在文件名框，
		// 防止浮层或其他窗口在等待按键释放期间抢回前台。
		if foregroundWindow() != hwnd {
			if !FocusWindow(hwnd) {
				if attempt < attempts-1 {
					time.Sleep(15 * time.Millisecond)
					continue
				}
				restore()
				return true, errors.New("filedialog: could not focus dialog")
			}
		}
		if focusedThreadWindow(hwnd) != edit {
			if !focusChildWindow(hwnd, edit) {
				if attempt == 0 {
					restore()
					return false, nil
				}
				continue
			}
		}
		if err := replaceEditText(edit, folder); err != nil {
			restore()
			return true, err
		}
		if !strings.EqualFold(strings.TrimSpace(editText(edit)), strings.TrimSpace(folder)) {
			restore()
			return true, errors.New("filedialog: could not write target folder into filename edit")
		}
		// 写入路径后焦点或前台可能被抢走，发送回车前再校验一次。
		if foregroundWindow() != hwnd {
			_ = FocusWindow(hwnd)
		}
		if focusedThreadWindow(hwnd) != edit {
			_ = focusChildWindow(hwnd, edit)
		}
		if foregroundWindow() != hwnd || focusedThreadWindow(hwnd) != edit {
			if attempt < attempts-1 {
				continue
			}
			restore()
			return true, fmt.Errorf("filedialog: dialog lost foreground or filename focus before Enter (dot=%s)", addressDiagnostics(hwnd))
		}
		if err := sendEnter(); err != nil {
			restore()
			return true, err
		}
		// 回车被消费后文件名框的内容通常立刻改变（清空或变成上一个文件名），
		// 或面包屑已经更新；若 300ms 内完全无变化，说明这次回车未被接收。
		consumedAt := time.Now()
		for time.Since(consumedAt) < 300*time.Millisecond {
			if sameFolderPath(breadcrumbPath(addressBreadcrumbText(hwnd)), folder) {
				restore()
				return true, nil
			}
			current := findFileNameEdit(hwnd)
			if current == 0 || !isWindow(current) {
				restore()
				return true, nil
			}
			if !strings.EqualFold(strings.TrimSpace(editText(current)), strings.TrimSpace(folder)) {
				if err := waitFileNameNavigation(hwnd, current, folder, 1200*time.Millisecond); err != nil {
					restore()
					return true, err
				}
				restore()
				return true, nil
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	restore()
	return true, fmt.Errorf("filedialog: folder did not open (dot=%s)", addressDiagnostics(hwnd))
}

// dialogRedraw 在导航期间冻结对话框及子窗口的绘制，避免用户看到地址栏展开、
// 路径被改写和页面切换的中间帧；导航完成后一次性恢复并立即重绘。
type dialogRedraw struct {
	locked bool
}

func freezeDialogRedraw(hwnd uintptr) *dialogRedraw {
	redraw := &dialogRedraw{}
	if hwnd == 0 || !isWindow(hwnd) {
		return redraw
	}
	if ok, _, _ := procLockWindowUpdate.Call(hwnd); ok != 0 {
		redraw.locked = true
	}
	return redraw
}

func (redraw *dialogRedraw) restore(hwnd uintptr) {
	if redraw == nil {
		return
	}
	if redraw.locked {
		procLockWindowUpdate.Call(0)
		redraw.locked = false
	}
	if hwnd != 0 && isWindow(hwnd) {
		// 必须同步完成重绘：仅 Invalidate 时，LockWindowUpdate 解锁后对话框
		// 可能迟迟不处理 WM_PAINT，屏幕上仍保留旧目录画面，直到下一次输入
		// 才刷新，看起来就像跳转失败。
		procRedrawWindow.Call(hwnd, 0, 0, rdwInvalidate|rdwErase|rdwFrame|rdwAllChildren|rdwUpdateNow)
	}
}

// NavigateToFolder 在标准文件对话框中聚焦地址栏并跳转到 folder。
// 调用方应放在后台 goroutine 中执行；现代地址栏需要短暂输入导航命令。
// 导航期间冻结对话框重绘，用户看到的是目录直接切换，而不是地址栏闪动。
func NavigateToFolder(hwnd uintptr, folder string) error {
	navigateMu.Lock()
	defer navigateMu.Unlock()
	if hwnd == 0 || !isWindow(hwnd) {
		return errors.New("filedialog: dialog no longer exists")
	}
	folder = filepath.Clean(folder)
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("filedialog: target folder is unavailable: %s", folder)
	}
	// 先等 Enter 等按键从悬浮输入框释放，再把前台切给对话框；否则按住的
	// Enter 可能自动重复并触发对话框默认按钮。
	if err := waitKeysUp(1200 * time.Millisecond); err != nil {
		return fmt.Errorf("filedialog: wait keys up: %w (dot=%s)", err, addressDiagnostics(hwnd))
	}
	if !FocusWindow(hwnd) {
		return fmt.Errorf("filedialog: could not focus dialog (dot=%s)", addressDiagnostics(hwnd))
	}
	if foregroundWindow() != hwnd {
		return fmt.Errorf("filedialog: dialog lost foreground (dot=%s)", addressDiagnostics(hwnd))
	}
	// LockWindowUpdate 必须在同一个系统线程上解锁：Go 协程可能在等待或
	// 搜索期间迁移到其他线程，导致解锁失败、画面停在旧目录，用户看到
	// “路径没有跳转”。锁住当前线程直到恢复重绘完成。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	redraw := freezeDialogRedraw(hwnd)
	defer redraw.restore(hwnd)

	addrErr := navigateViaAddressBar(hwnd, folder)
	if addrErr == nil {
		return nil
	}
	// 地址栏方式不可用时，尝试直接通过文件名框的原生目录跳转行为。
	// 这条路径同样处于重绘冻结中，完成后会恢复原文件名。
	handled, fileErr := navigateViaFileNameEdit(hwnd, folder)
	if handled && fileErr == nil {
		return nil
	}
	if fileErr != nil {
		return fmt.Errorf("%w (address error: %v, dot=%s)", fileErr, addrErr, addressDiagnostics(hwnd))
	}
	return fmt.Errorf("%w (dot=%s)", addrErr, addressDiagnostics(hwnd))
}

// navigateViaAddressBar 展开对话框原生地址栏并输入目标目录。整个过程在外层
// 的 LockWindowUpdate 冻结期内完成，用户看不到地址栏展开的中间帧。
func navigateViaAddressBar(hwnd uintptr, folder string) error {
	var lastErr error
	const attempts = 3
	for range attempts {
		if sameFolderPath(breadcrumbPath(addressBreadcrumbText(hwnd)), folder) {
			return nil
		}
		if foregroundWindow() != hwnd {
			if !FocusWindow(hwnd) {
				lastErr = errors.New("filedialog: dialog lost foreground while opening address bar")
				time.Sleep(15 * time.Millisecond)
				continue
			}
		}
		edit := focusedAddressEditor(hwnd)
		if edit == 0 {
			if err := sendCtrlL(); err != nil {
				lastErr = fmt.Errorf("filedialog: send Ctrl+L: %w", err)
				continue
			}
			var err error
			edit, err = waitAddressEditor(hwnd, 500*time.Millisecond)
			if err != nil {
				ctrlErr := err
				// 某些对话框不响应 Ctrl+L，退回 Explorer 的 Alt+D 地址栏快捷键。
				if altErr := sendAltD(); altErr != nil {
					lastErr = fmt.Errorf("filedialog: send Alt+D: %w (Ctrl+L=%v)", altErr, ctrlErr)
					continue
				}
				edit, err = waitAddressEditor(hwnd, 800*time.Millisecond)
				if err != nil {
					lastErr = fmt.Errorf("filedialog: address bar did not receive focus: Ctrl+L=%v Alt+D=%v", ctrlErr, err)
					time.Sleep(15 * time.Millisecond)
					continue
				}
			}
		}
		if foregroundWindow() != hwnd || focusedAddressEditor(hwnd) != edit {
			lastErr = errors.New("filedialog: address bar lost foreground or focus")
			time.Sleep(15 * time.Millisecond)
			continue
		}
		if err := replaceEditText(edit, folder); err != nil {
			lastErr = err
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(editText(edit)), strings.TrimSpace(folder)) {
			lastErr = errors.New("filedialog: could not write target folder into address bar")
			continue
		}
		if foregroundWindow() != hwnd || focusedAddressEditor(hwnd) != edit {
			lastErr = errors.New("filedialog: address bar lost foreground or focus before Enter")
			time.Sleep(15 * time.Millisecond)
			continue
		}
		if err := sendEnter(); err != nil {
			lastErr = err
			continue
		}
		// 等待回车被地址栏消费，或面包屑直接更新到目标目录。
		consumed := false
		consumedAt := time.Now()
		for time.Since(consumedAt) < 350*time.Millisecond {
			if sameFolderPath(breadcrumbPath(addressBreadcrumbText(hwnd)), folder) {
				return nil
			}
			if !isWindow(edit) || !isWindowVisible(edit) || focusedAddressEditor(hwnd) != edit {
				consumed = true
				break
			}
			time.Sleep(2 * time.Millisecond)
		}
		if !consumed {
			lastErr = errors.New("filedialog: address bar Enter was not accepted")
			continue
		}
		if err := waitAddressBarNavigation(hwnd, folder, 1500*time.Millisecond); err != nil {
			lastErr = err
			time.Sleep(15 * time.Millisecond)
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("filedialog: address bar navigation failed")
	}
	return lastErr
}

// waitAddressBarNavigation 在地址栏回车已被消费后等待目录切换完成。标准
// 对话框的面包屑文本会更新到目标路径；若某个实现完全不提供可读面包屑文本，
// 则在地址栏已收起的情况下视为成功。
func waitAddressBarNavigation(hwnd uintptr, folder string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	readable := false
	var unreadableSince time.Time
	for {
		text := strings.TrimSpace(addressBreadcrumbText(hwnd))
		if text != "" {
			readable = true
			unreadableSince = time.Time{}
			if sameFolderPath(breadcrumbPath(text), folder) {
				return nil
			}
		} else if unreadableSince.IsZero() {
			unreadableSince = time.Now()
		}
		if time.Now().After(deadline) {
			if !readable {
				return nil
			}
			return fmt.Errorf("filedialog: folder did not open (breadcrumb=%q)", text)
		}
		// 完全读不到面包屑文本的对话框没有可等待的确认信号；地址栏已被
		// 消费且经过短暂稳定期后即可视为跳转完成。
		if !readable && !unreadableSince.IsZero() && time.Since(unreadableSince) > 300*time.Millisecond {
			return nil
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitAddressEditor(hwnd uintptr, timeout time.Duration) (uintptr, error) {
	deadline := time.Now().Add(timeout)
	for {
		if editor := focusedAddressEditor(hwnd); editor != 0 {
			return editor, nil
		}
		if time.Now().After(deadline) {
			return 0, errors.New("filedialog: address bar did not receive focus")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// focusedAddressEditor 返回地址栏编辑框，并确认当前焦点确实在对话框的
// ReBar 地址栏编辑框里，避免误改搜索框或文件名输入框。
func focusedAddressEditor(hwnd uintptr) uintptr {
	tid := threadID(hwnd)
	if tid == 0 {
		return 0
	}
	var info guiThreadInfo
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := procGetGUIThreadInfo.Call(uintptr(tid), uintptr(unsafe.Pointer(&info)))
	if ok != 0 {
		if info.Focus != 0 && isAddressBarEdit(info.Focus, hwnd) {
			return info.Focus
		}
		return 0
	}
	// 仅在 GetGUIThreadInfo 调用失败时按 Explorer 地址栏固定结构兜底；
	// 若焦点明确在文件名框等其他控件上，绝不把它误当成地址栏。
	if editor := findAddressBarEdit(hwnd); editor != 0 && isWindowVisible(editor) && foregroundWindow() == hwnd {
		return editor
	}
	return 0
}

func isAddressBarEdit(focus, hwnd uintptr) bool {
	if focus == 0 || !hasAncestor(focus, hwnd) || winClassName(focus) != "Edit" {
		return false
	}
	return hasAncestorClass(focus, "ReBarWindow32") || hasAncestorClass(focus, "Address Band Root")
}

// addressDiagnostics 汇总前台窗口、目标线程焦点与控件祖先链，便于定位
// 不同文件对话框在地址栏获取焦点阶段的差异。
func addressDiagnostics(hwnd uintptr) string {
	fg := foregroundWindow()
	focusClass := ""
	chain := ""
	tid := threadID(hwnd)
	if tid != 0 {
		var info guiThreadInfo
		info.Size = uint32(unsafe.Sizeof(info))
		if ok, _, _ := procGetGUIThreadInfo.Call(uintptr(tid), uintptr(unsafe.Pointer(&info))); ok != 0 && info.Focus != 0 {
			focusClass = winClassName(info.Focus)
			var linked string
			for h := info.Focus; h != 0 && h != hwnd; h = parentWindow(h) {
				if linked != "" {
					linked += "<-"
				}
				linked += winClassName(h)
			}
			chain = linked
		}
	}
	return fmt.Sprintf("fg=%#x(%s) focusClass=%s chain=%s", fg, winClassName(fg), focusClass, chain)
}

func findAddressBarEdit(hwnd uintptr) uintptr {
	worker := directChildByClass(hwnd, "WorkerW")
	if worker == 0 {
		return 0
	}
	rebar := directChildByClass(worker, "ReBarWindow32")
	if rebar == 0 {
		return 0
	}
	band := directChildByClass(rebar, "Address Band Root")
	if band == 0 {
		return 0
	}
	progress := directChildByClass(band, "msctls_progress32")
	if progress == 0 {
		return 0
	}
	comboEx := directChildByClass(progress, "ComboBoxEx32")
	if comboEx == 0 {
		return 0
	}
	combo := dialogItem(comboEx, 0xA205)
	if combo == 0 {
		combo = directChildByClass(comboEx, "ComboBox")
	}
	if combo == 0 {
		return 0
	}
	edit := dialogItem(combo, 0xA205)
	if edit == 0 {
		edit = directChildByClass(combo, "Edit")
	}
	return edit
}

func sendInputs(inputs []winInput) error {
	if len(inputs) == 0 {
		return nil
	}
	sent, _, err := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if int(sent) != len(inputs) {
		if err != nil {
			return fmt.Errorf("filedialog: SendInput: %w", err)
		}
		return errors.New("filedialog: SendInput was blocked")
	}
	return nil
}
