package app

import (
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"koi/internal/apps"
	"koi/internal/design"
	"koi/internal/filedialog"
	"koi/internal/files"
	"koi/internal/pages"
	"koi/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// fileDialogOverlay 把 Windows 文件对话框监听、搜索结果和悬浮窗口连在一起。
// 监听回调来自后台 goroutine，所有窗口和界面信号更新都投递到主线程。
type fileDialogOverlay struct {
	l         *Launcher
	pane      *pages.FileDialogPane
	fileIcons *apps.Catalog
	window    atomic.Pointer[mygo.Window]
	watcher   *filedialog.Watcher
	stopped   atomic.Bool
	// searchLimit 是本轮查询已加载的结果上限，取选中项接近末尾时按批量扩大；
	// searchHasMore 表示索引里还有未加载的匹配。
	searchLimit   int
	searchHasMore bool

	// 以下状态只在主线程读写。
	activeDialog uintptr
	dialogRect   filedialog.DIPRect
	workRect     filedialog.DIPRect
	lastBounds   mygo.Rectangle
	hasBounds    bool
}

func newFileDialogOverlay(l *Launcher) *fileDialogOverlay {
	overlay := &fileDialogOverlay{l: l, searchLimit: design.FileDialogSearchBatch}
	overlay.fileIcons = apps.New(overlay.postMain, overlay.iconScale)
	overlay.pane = pages.NewFileDialogPane(pages.FileDialogPaneOptions{
		FilesLoading: l.Files.Loading,
		FilesError:   l.Files.Error,
		Icon:         overlay.fileIcons.Icon,
		OnActivate:   overlay.activate,
		OnLoadMore:   overlay.loadMore,
		OnEscape:     overlay.returnFocus,
	})
	return overlay
}

// iconScale 取当前显示器的最大缩放，确保异分辨率多屏下的结果图标清晰。
func (overlay *fileDialogOverlay) iconScale() float64 {
	scale := 1.0
	for _, display := range mygo.Screen.Displays() {
		if display.ScaleFactor > scale {
			scale = display.ScaleFactor
		}
	}
	return scale
}

func (overlay *fileDialogOverlay) start() {
	watcher, err := filedialog.StartWatcher(filedialog.Callbacks{
		OnDialog: func(dialog filedialog.Dialog) {
			overlay.enqueue(func() { overlay.showDialog(dialog) })
		},
		OnHide: func() {
			overlay.enqueue(overlay.hideDialog)
		},
	})
	if err != nil {
		log.Print("start file dialog watcher: ", err)
		return
	}
	overlay.watcher = watcher
}

// stop 在应用退出前卸载系统钩子；之后迟到的回调都会被忽略。
func (overlay *fileDialogOverlay) stop() {
	if !overlay.stopped.CompareAndSwap(false, true) {
		return
	}
	if overlay.watcher != nil {
		overlay.watcher.Stop()
	}
}

func (overlay *fileDialogOverlay) enqueue(fn func()) {
	if overlay.stopped.Load() {
		return
	}
	if win := overlay.window.Load(); win != nil {
		win.Update(fn)
		return
	}
	// 浮层窗口按需创建：还没打开过时借主面板把创建动作投递到主线程。
	overlay.l.Panel.Update(func() {
		if overlay.stopped.Load() {
			return
		}
		win := overlay.ensureWindow()
		if win != nil {
			win.Update(fn)
		}
	})
}

func (overlay *fileDialogOverlay) ensureWindow() *mygo.Window {
	if win := overlay.window.Load(); win != nil {
		return win
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             "Koi",
		Width:             design.FileDialogWidth,
		Height:            design.FileDialogInputHeight,
		Hidden:            true,
		Panel:             true,
		Frameless:         true,
		Transparent:       true,
		CornerRadius:      design.RadiusLarge,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableClose:      true,
		DisableFullScreen: true,
		Content:           ui.View(overlay.view),
	})
	overlay.window.Store(win)
	win.OnFocus(func() { overlay.pane.Focus() })
	win.OnClose(func(event *mygo.CloseEvent) {
		if overlay.l.Quitting {
			return
		}
		event.PreventDefault()
		win.Hide()
	})
	if overlay.watcher != nil {
		overlay.watcher.SetOverlayWindow(win.NativeHandle())
	}
	return win
}

// view 在浮层窗口创建时注册搜索触发：查询变化或文件索引版本变化都会重新
// 查询当前关键词；索引加载/错误状态变化只重新布局。
func (overlay *fileDialogOverlay) view() {
	type searchState struct {
		query   string
		version int
	}
	ui.Watch(
		func() searchState {
			return searchState{
				query:   strings.TrimSpace(overlay.pane.QuerySignal().Get()),
				version: overlay.l.Files.Version.Get(),
			}
		},
		func(state, previous searchState) {
			if state.query != previous.query {
				overlay.pane.SetMessage("")
				overlay.searchLimit = design.FileDialogSearchBatch
				overlay.searchHasMore = false
				overlay.fileIcons.ClearPendingIcons()
			}
			if state.query != previous.query || state.version != previous.version {
				overlay.search(state.query)
				return
			}
			overlay.layout()
		},
	)
	// FilesLoading/FilesError 变化会改变状态行高度或内容，但不触发重新搜索；
	// 读取它们一次让布局在索引加载完成后更新。
	ui.Watch(
		func() struct {
			loading bool
			err     string
		} {
			return struct {
				loading bool
				err     string
			}{
				loading: overlay.l.Files.Loading.Get(),
				err:     overlay.l.Files.Error.Get(),
			}
		},
		func(_, _ struct {
			loading bool
			err     string
		}) {
			overlay.layout()
		},
	)
	overlay.pane.View()
}

func (overlay *fileDialogOverlay) search(query string) {
	if query == "" {
		overlay.searchHasMore = false
		overlay.pane.SetResults(nil, false)
	} else {
		limit := max(overlay.searchLimit, design.FileDialogSearchBatch)
		results, hasMore := overlay.l.Files.SearchLimit(query, limit)
		overlay.searchLimit = limit
		overlay.searchHasMore = hasMore
		overlay.pane.SetResults(results, hasMore)
	}
	overlay.layout()
}

// loadMore 在选中项接近已加载结果末尾时扩大本轮搜索上限，重新查询同一关键词。
func (overlay *fileDialogOverlay) loadMore() {
	query := strings.TrimSpace(overlay.pane.QuerySignal().Peek())
	if query == "" || !overlay.searchHasMore {
		return
	}
	overlay.searchLimit += design.FileDialogSearchBatch
	overlay.search(query)
}

func (overlay *fileDialogOverlay) showDialog(dialog filedialog.Dialog) {
	if overlay.stopped.Load() || !overlay.l.fileDialogEnabled.Peek() {
		overlay.hideDialog()
		return
	}
	if overlay.activeDialog != dialog.HWND {
		overlay.activeDialog = dialog.HWND
		overlay.pane.Reset()
		overlay.hasBounds = false
	}
	minDPI := minimumDisplayDPI()
	dialogRect, workRect, ok := filedialog.DialogDIPGeometry(dialog.HWND, dialog.Bounds, minDPI)
	if !ok {
		overlay.hideDialog()
		return
	}
	overlay.dialogRect = dialogRect
	overlay.workRect = workRect
	overlay.layout()
	win := overlay.window.Load()
	if win == nil {
		return
	}
	if !win.IsVisible() {
		win.ShowInactive()
	}
}

func (overlay *fileDialogOverlay) hideDialog() {
	if win := overlay.window.Load(); win != nil && win.IsVisible() {
		win.Hide()
	}
	if overlay.activeDialog != 0 || overlay.hasBounds {
		overlay.activeDialog = 0
		overlay.hasBounds = false
		overlay.pane.Reset()
	}
}

func (overlay *fileDialogOverlay) layout() {
	win := overlay.window.Load()
	if win == nil || overlay.activeDialog == 0 {
		return
	}
	height := overlay.pane.Height()
	width := fileDialogOverlayWidth(overlay.dialogRect.Width, overlay.workRect.Width)
	x, y := fileDialogOverlayPosition(overlay.dialogRect, overlay.workRect, width, height)
	bounds := mygo.Rectangle{X: x, Y: y, Width: width, Height: height}
	if overlay.hasBounds && bounds == overlay.lastBounds {
		return
	}
	overlay.hasBounds = true
	overlay.lastBounds = bounds
	win.SetBounds(bounds)
}

func (overlay *fileDialogOverlay) activate(result files.Result) {
	hwnd := overlay.activeDialog
	if hwnd == 0 {
		return
	}
	folder, err := fileDialogTargetFolder(result)
	if err != nil {
		fileDialogLog("target failed: dialog=%#x result=%q isDir=%v err=%v", hwnd, result.Path, result.IsDir, err)
		overlay.pane.SetMessage(locales.FileDialogJumpFailed())
		overlay.layout()
		return
	}
	overlay.pane.Reset()
	overlay.layout()
	resultKind := "file"
	if result.IsDir {
		resultKind = "dir"
	}
	go func() {
		start := time.Now()
		if err := filedialog.NavigateToFolder(hwnd, folder); err != nil {
			log.Print("navigate file dialog: ", err)
			fileDialogLog("navigate failed: dialog=%#x result=%q kind=%s folder=%q elapsed=%v err=%v", hwnd, result.Path, resultKind, folder, time.Since(start), err)
			overlay.postMain(func() {
				if overlay.stopped.Load() || overlay.activeDialog != hwnd {
					return
				}
				overlay.pane.SetMessage(locales.FileDialogJumpFailed())
				overlay.layout()
			})
			return
		}
		fileDialogLog("navigate ok: dialog=%#x result=%q kind=%s folder=%q elapsed=%v", hwnd, result.Path, resultKind, folder, time.Since(start))
	}()
}

// fileDialogLog 把文件对话框跳转的错误与结果追加到配置目录日志，方便诊断
// 不同应用弹窗的兼容问题；写入失败不影响功能。
func fileDialogLog(format string, args ...any) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	path := filepath.Join(dir, "Koi", "logs", "filedialog.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	args = append([]any{time.Now().Format("2006-01-02 15:04:05.000")}, args...)
	_, _ = fmt.Fprintf(file, "%s "+format+"\n", args...)
}

func (overlay *fileDialogOverlay) returnFocus() {
	hwnd := overlay.activeDialog
	if hwnd == 0 {
		return
	}
	go filedialog.FocusWindow(hwnd)
}

func (overlay *fileDialogOverlay) postMain(fn func()) {
	if overlay.stopped.Load() {
		return
	}
	if win := overlay.window.Load(); win != nil {
		win.Update(fn)
		return
	}
	overlay.l.Panel.Update(fn)
}

// fileDialogTargetFolder 按需求计算跳转目录：目标是文件夹时进入文件夹本身，
// 目标是文件时进入文件所在目录。已不存在的结果会返回错误。
func fileDialogTargetFolder(result files.Result) (string, error) {
	if strings.TrimSpace(result.Path) == "" {
		return "", errors.New("empty result path")
	}
	target := result.Path
	if !result.IsDir {
		target = filepath.Dir(target)
	}
	if target == "" || target == "." {
		return "", errors.New("invalid target folder")
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return "", errors.New("target folder is unavailable")
	}
	return target, nil
}

func fileDialogOverlayWidth(dialogWidth, workWidth int) int {
	maxWidth := workWidth - 2*design.SpaceSM
	if maxWidth < 160 {
		maxWidth = 160
	}
	width := design.FileDialogWidth
	if dialogWidth > 0 {
		if limit := dialogWidth - 2*design.SpaceMD; width > limit {
			width = limit
		}
	}
	if width < design.FileDialogMinWidth {
		width = design.FileDialogMinWidth
	}
	if width > maxWidth {
		width = maxWidth
	}
	if width < 160 {
		width = 160
	}
	return width
}

func fileDialogOverlayPosition(dialog, work filedialog.DIPRect, width, height int) (x, y int) {
	x = dialog.X + (dialog.Width-width)/2
	minX := work.X
	maxX := work.X + work.Width - width
	if maxX < minX {
		maxX = minX
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}
	y = dialog.Y + dialog.Height + design.FileDialogBottomGap
	if y+height > work.Y+work.Height {
		if above := dialog.Y - design.FileDialogBottomGap - height; above >= work.Y {
			y = above
		} else {
			y = work.Y + work.Height - height
			if y < work.Y {
				y = work.Y
			}
		}
	}
	return x, y
}

func minimumDisplayDPI() int {
	displays := mygo.Screen.Displays()
	minDPI := 0
	for _, display := range displays {
		dpi := int(math.Round(display.ScaleFactor * 96))
		if dpi <= 0 {
			continue
		}
		if minDPI == 0 || dpi < minDPI {
			minDPI = dpi
		}
	}
	if minDPI == 0 {
		return 96
	}
	return minDPI
}

func (launcher *Launcher) setFileDialogSearch(enabled bool) {
	disabled := !enabled
	if launcher.settings.DisableFileDialogSearch != disabled {
		launcher.settings.DisableFileDialogSearch = disabled
		saveSettings(launcher.settings)
	}
	overlay := launcher.fileDialog
	if overlay == nil {
		return
	}
	if !enabled {
		overlay.postMain(overlay.hideDialog)
		return
	}
	if overlay.watcher != nil {
		overlay.watcher.Refresh()
	}
}

// StopFileDialogs 在应用退出前卸载文件对话框监听。
func (launcher *Launcher) StopFileDialogs() {
	if launcher.fileDialog != nil {
		launcher.fileDialog.stop()
	}
}
