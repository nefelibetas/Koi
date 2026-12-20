//go:build windows

package filedialog

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Windows 事件常量在 native_windows.go 中定义；这里只保留监听逻辑需要的
// 全局状态和回调。同一时间运行一个 Watcher。
var (
	currentWatcher atomic.Pointer[Watcher]
	winEventProc   = syscall.NewCallback(func(hook, event, hwnd, idObject, idChild, thread, time uintptr) uintptr {
		w := currentWatcher.Load()
		if w == nil {
			return 0
		}
		if uint32(event) == eventObjectLocationChange {
			// 只关心当前活动对话框或浮层自己的位置变化；其他窗口的移动
			// 不该唤醒刷新。
			h := uintptr(hwnd)
			if h != w.active.Load() && h != w.overlay.Load() {
				return 0
			}
		}
		w.wake()
		return 0
	})
)

// Watcher 监听桌面上的标准文件对话框，并在当前激活的对话框变化时通知
// 调用方。回调在后台 goroutine 中调用。
type Watcher struct {
	callbacks Callbacks

	wakeCh chan struct{}
	stopCh chan struct{}
	force  atomic.Bool

	active  atomic.Uintptr
	overlay atomic.Uintptr

	readyCh    chan struct{}
	threadDone chan struct{}
	loopDone   chan struct{}
	stopOnce   sync.Once

	mu       sync.Mutex
	threadID uint32
	hooks    []uintptr

	// 以下状态只由 loop goroutine 读写。
	shown  bool
	bounds Rect
}

// StartWatcher 安装 WinEvent Hook 并开始监听。返回的 Watcher 在不再使用时
// 必须调用 Stop。
func StartWatcher(callbacks Callbacks) (*Watcher, error) {
	w := &Watcher{
		callbacks:  callbacks,
		wakeCh:     make(chan struct{}, 1),
		stopCh:     make(chan struct{}),
		readyCh:    make(chan struct{}),
		threadDone: make(chan struct{}),
		loopDone:   make(chan struct{}),
	}
	currentWatcher.Store(w)
	go w.hookLoop()
	<-w.readyCh
	go w.loop()
	return w, nil
}

func (w *Watcher) hookLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.threadDone)

	tid, _, _ := procGetCurrentThreadID.Call()
	w.mu.Lock()
	w.threadID = uint32(tid)
	w.mu.Unlock()

	// 创建线程消息队列，确保 PostThreadMessage(WM_QUIT) 一定能送达。
	var msg winMsg
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, pmNoRemove, pmNoRemove, pmNoRemove)

	hook := func(min, max uint32) uintptr {
		h, _, _ := procSetWinEventHook.Call(uintptr(min), uintptr(max), 0,
			winEventProc, 0, 0, winEventOutOfContext)
		return h
	}
	hooks := []uintptr{
		hook(eventObjectCreate, eventObjectHide),
		hook(eventObjectLocationChange, eventObjectLocationChange),
		hook(eventSystemForeground, eventSystemForeground),
	}
	w.mu.Lock()
	for _, h := range hooks {
		if h != 0 {
			w.hooks = append(w.hooks, h)
		}
	}
	w.mu.Unlock()
	close(w.readyCh)

	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	w.mu.Lock()
	for _, h := range w.hooks {
		procUnhookWinEvent.Call(h)
	}
	w.hooks = nil
	w.mu.Unlock()
}

func (w *Watcher) loop() {
	defer close(w.loopDone)
	w.refresh()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-w.wakeCh:
			w.refresh()
		case <-ticker.C:
			w.refresh()
		}
	}
}

func (w *Watcher) wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}

// SetOverlayWindow 告诉监听器浮层窗口的句柄。浮层获得焦点时监听器仍把原
// 文件对话框当作活动目标，不会因为它失去前台焦点而隐藏浮层。
func (w *Watcher) SetOverlayWindow(hwnd uintptr) {
	w.overlay.Store(hwnd)
	w.wake()
}

// Refresh 请求立即重新检查当前前台窗口。即使活动对话框没有变化也会重新
// 发出 OnDialog，供启用开关重新打开浮层时使用。
func (w *Watcher) Refresh() {
	w.force.Store(true)
	w.wake()
}

// Stop 卸载 Hook 并停止监听 goroutine。
func (w *Watcher) Stop() {
	w.stopOnce.Do(func() {
		close(w.stopCh)
		<-w.loopDone
		w.mu.Lock()
		tid := w.threadID
		w.mu.Unlock()
		if tid != 0 {
			procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
		}
		<-w.threadDone
		currentWatcher.CompareAndSwap(w, nil)
	})
}

func (w *Watcher) refresh() {
	force := w.force.Swap(false)
	fg := foregroundWindow()
	overlay := w.overlay.Load()
	active := w.active.Load()

	if fg == overlay && active != 0 {
		if usableDialog(active) {
			w.publish(active, force)
			return
		}
		w.hide()
		return
	}
	if fg == active && active != 0 {
		if usableDialog(active) {
			w.publish(active, force)
			return
		}
		w.hide()
		return
	}
	if fg != 0 && fg != overlay && usableWindow(fg) && isFileDialogCandidate(fg) {
		w.publish(fg, force)
		return
	}
	w.hide()
}

func usableWindow(hwnd uintptr) bool {
	return hwnd != 0 && isWindow(hwnd) && isWindowVisible(hwnd) && !isIconic(hwnd)
}

func usableDialog(hwnd uintptr) bool {
	return usableWindow(hwnd) && isDialogClass(hwnd)
}

func (w *Watcher) publish(hwnd uintptr, force bool) {
	bounds, ok := windowBounds(hwnd)
	if !ok {
		w.hide()
		return
	}
	changed := !w.shown || w.active.Load() != hwnd || w.bounds != bounds
	w.active.Store(hwnd)
	if !changed && !force {
		return
	}
	w.shown = true
	w.bounds = bounds
	if w.callbacks.OnDialog != nil {
		w.callbacks.OnDialog(Dialog{HWND: hwnd, Bounds: bounds})
	}
}

func (w *Watcher) hide() {
	if w.shown {
		w.shown = false
		w.bounds = Rect{}
		if w.callbacks.OnHide != nil {
			w.callbacks.OnHide()
		}
	}
	w.active.Store(0)
}
