package app

import (
	"errors"
	"log"

	"koi/internal/design"
	"koi/internal/files"
	"koi/internal/shell"
	"koi/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// openSettings 显示设置窗口；首次打开时创建，之后复用同一窗口，并在显示前
// 重新同步系统状态。
func (l *Launcher) openSettings() {
	if l.settingsPane != nil {
		l.settingsPane.Refresh()
	}
	if l.settingsWindow == nil {
		l.createSettingsWindow()
	}
	win := l.settingsWindow
	if win == nil {
		return
	}
	if win.IsMinimized() {
		win.Restore()
	}
	win.Show()
	win.Focus()
}

// createSettingsWindow 创建无边框、自绘标题栏的设置窗口。窗口关闭时只隐藏，
// 下次打开复用，视图和信号无需重建。
func (l *Launcher) createSettingsWindow() {
	l.settingsMaximized.Set(false)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             locales.Settings(),
		Width:             design.SettingsWindowWidth,
		Height:            design.SettingsWindowHeight,
		MinWidth:          design.SettingsWindowMinW,
		MinHeight:         design.SettingsWindowMinH,
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		Content:           ui.View(l.SettingsView),
	})
	l.settingsWindow = win
	mygo.App.OnLocaleChanged(func(string) { win.SetTitle(locales.Settings()) })
	win.OnClose(func(event *mygo.CloseEvent) {
		if l.Quitting {
			return
		}
		event.PreventDefault()
		win.Hide()
	})
	win.OnMaximize(func() { l.settingsMaximized.Set(true) })
	win.OnUnmaximize(func() { l.settingsMaximized.Set(false) })
}

// SettingsView 建立设置窗口的界面。
func (l *Launcher) SettingsView() {
	if l.settingsPane != nil {
		l.settingsPane.View()
	}
}

// closeSettings 隐藏设置窗口；窗口关闭与点击关闭按钮共用。
func (l *Launcher) closeSettings() {
	if l.settingsWindow != nil {
		l.settingsWindow.Hide()
	}
}

// autoStartEnabled 报告登录时管理员自启的计划任务是否已注册。
func (l *Launcher) autoStartEnabled() bool {
	return shell.AutostartEnabled()
}

// setAutoStart 创建或删除管理员权限的登录自启计划任务。状态没有变化时
// 不调用 schtasks，这样从系统同步状态时是幂等的。
func (l *Launcher) setAutoStart(enabled bool) error {
	if shell.AutostartEnabled() == enabled {
		return nil
	}
	if err := shell.SetAutostart(enabled); err != nil {
		log.Print("set autostart: ", err)
		return errors.New(locales.AutoStartFailed())
	}
	return nil
}

// applyIgnoreRules 保存忽略路径列表及其启用状态，并让文件目录按新的启用
// 规则重建索引。
func (l *Launcher) applyIgnoreRules(rules []files.IgnoreRule) {
	cloned := make([]files.IgnoreRule, len(rules))
	copy(cloned, rules)
	l.settings.IgnoreRules = cloned
	l.settings.IgnoreRulesVersion = files.IgnoreRulesVersion
	saveSettings(l.settings)
	l.Files.ApplyFilterOptions(files.FilterOptionsFromRules(cloned))
}

// rebuildFileIndex 手动触发文件索引的完整重建，丢弃数据库缓存。
func (l *Launcher) rebuildFileIndex() {
	l.Files.Rebuild()
}

// setClipboardPersistence 切换剪贴板历史加密持久化并保存开关状态；关闭时
// 删除已保存的加密文件，避免磁盘残留历史。
func (l *Launcher) setClipboardPersistence(enabled bool) {
	if l.ClipboardPersistence != nil && l.ClipboardPersistence.Peek() != enabled {
		l.ClipboardPersistence.Set(enabled)
	}
	if l.settings.PersistClipboard != enabled {
		l.settings.PersistClipboard = enabled
		saveSettings(l.settings)
	}
	if l.clipboardPersist != nil {
		l.clipboardPersist.SetEnabled(enabled)
	}
}

// setLocale 切换应用界面语言并保存；空字符串表示跟随系统语言。语言切换
// 不改变设置窗口的布局，只更新选中状态和窗口标题。
func (l *Launcher) setLocale(tag string) {
	mygo.App.SetLocale(tag)
	l.locale.Set(mygo.App.ChosenLocale())
}

// setDefaultEngine 切换默认搜索引擎并写入 settings.json。
func (l *Launcher) setDefaultEngine(id string) {
	if id == "" {
		return
	}
	if l.SearchEngine.Peek() != id {
		l.SearchEngine.Set(id)
	}
	if l.settings.SearchEngine != id {
		l.settings.SearchEngine = id
		saveSettings(l.settings)
	}
}
