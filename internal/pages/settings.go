package pages

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"koi/internal/design"
	"koi/internal/files"
	"koi/internal/icons"
	"koi/internal/launcher"
	"koi/locales"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SettingsOptions 是设置页需要的数据与回调。窗口控制通过回调注入，页面不
// 直接依赖具体窗口类型，方便在离屏测试里渲染。
type SettingsOptions struct {
	// AutoStartEnabled 读取系统当前的登录自启状态。
	AutoStartEnabled func() bool
	// SetAutoStart 启用或停用管理员权限的登录自启。
	SetAutoStart func(bool) error
	// Shortcut 是唤出启动器的全局快捷键信号，录制器直接编辑它。
	Shortcut *ui.Signal[ui.KeyShortcut]
	// SetShortcut 在快捷键录制完成或清除时保存并重新注册全局快捷键。
	SetShortcut func(ui.KeyShortcut)
	// PauseShortcut 在开始录制快捷键时临时注销全局快捷键。
	PauseShortcut func()
	// InitialIgnoreRules 是忽略路径列表的初始条目及启用状态。
	InitialIgnoreRules []files.IgnoreRule
	// SetIgnoreRules 在用户点击保存时保存并应用忽略路径规则。
	SetIgnoreRules func([]files.IgnoreRule)
	// RebuildIndex 手动触发文件索引的完整重建。
	RebuildIndex func()
	// IndexLoading 表示文件索引正在加载或重建，用于禁用重建按钮并显示进度文案。
	IndexLoading *ui.Signal[bool]
	// Engines 是内置与自定义搜索引擎列表。
	Engines *ui.Signal[[]launcher.SearchEngine]
	// DefaultEngine 是当前默认搜索引擎的 Id。
	DefaultEngine *ui.Signal[string]
	// SetDefaultEngine 切换并保存默认搜索引擎。
	SetDefaultEngine func(string)
	// AddEngine 校验并添加自定义搜索引擎。
	AddEngine func(name, url string) error
	// DeleteEngine 删除指定自定义搜索引擎。
	DeleteEngine func(string)
	// RefreshEngineIcons 忽略本地缓存，重新获取全部引擎图标。
	RefreshEngineIcons func()
	// RefreshingIcons 表示图标正在刷新，用于禁用按钮并显示进度文案。
	RefreshingIcons *ui.Signal[bool]
	// HomeLayout 是当前主页根页面显示形式。
	HomeLayout *ui.Signal[launcher.HomeLayout]
	// SetHomeLayout 切换并保存主页根页面显示形式。
	SetHomeLayout func(launcher.HomeLayout)
	// Locale 是当前语言选择：空字符串表示跟随系统语言，或 "zh-Hans"/"en"。
	Locale *ui.Signal[string]
	// SetLocale 切换并保存应用界面语言；空字符串表示跟随系统语言。
	SetLocale func(string)
	// Minimize / ToggleMaximize / Close 控制设置窗口。
	Minimize       func()
	ToggleMaximize func()
	Close          func()
	// Maximized 追踪窗口是否最大化，决定最大化按钮显示最大化还是还原图标。
	Maximized *ui.Signal[bool]
	// FileDialogSearch 是文件选择框悬浮搜索开关。
	FileDialogSearch *ui.Signal[bool]
	// SetFileDialogSearch 持久化开关状态并启停悬浮搜索。
	SetFileDialogSearch func(bool)
	// ClipboardPersistence 是剪贴板历史加密保存开关。
	ClipboardPersistence *ui.Signal[bool]
	// SetClipboardPersistence 持久化开关状态并启停磁盘保存。
	SetClipboardPersistence func(bool)
	// FileStats 返回文件索引的当前状态快照，供诊断分区展示。
	FileStats func() files.CatalogStats
}

// SettingsPane 是独立设置窗口的界面：自绘标题栏加可滚动的平铺设置项。
type SettingsPane struct {
	opts         SettingsOptions
	autoStart    *ui.Signal[bool]
	autoStartErr *ui.Signal[string]
	// ignorePaths 是忽略路径列表中当前展示的目录名顺序。
	ignorePaths *ui.Signal[[]string]
	// ignoreEnabled 按小写路径保存每个忽略项的勾选信号；删除条目后移除。
	ignoreEnabled map[string]*ui.Signal[bool]
	// ignoreScroll 跟踪忽略路径列表的滚动位置；ignoreY 保存包含当前帧
	// 尚未呈现的滚轮增量后的目标偏移，供 OnScroll 累加使用。
	ignoreScroll *ui.ScrollState
	ignoreY      float32
	// savedRules 是上次保存的忽略规则快照；ignoreDirty 表示当前列表相对
	// 快照是否有未保存的修改，控制保存按钮启用状态。
	savedRules  []files.IgnoreRule
	ignoreDirty *ui.Signal[bool]
	// recordingShortcut 标记快捷键录制器正在录制，期间不触发快捷键保存。
	recordingShortcut bool
	addingIgnore      *ui.Signal[bool]
	ignoreInput       *ui.Signal[string]
	ignoreErr         *ui.Signal[string]
	addingEngine      *ui.Signal[bool]
	engineName        *ui.Signal[string]
	engineURL         *ui.Signal[string]
	engineErr         *ui.Signal[string]
	// stats 是打开设置页时采样的索引状态快照；nil 表示还没有数据。
	stats *ui.Signal[*files.CatalogStats]
}

// NewSettingsPane 创建设置页面状态与信号。
func NewSettingsPane(opts SettingsOptions) *SettingsPane {
	if opts.Maximized == nil {
		opts.Maximized = ui.NewSignal(false)
	}
	if opts.IndexLoading == nil {
		opts.IndexLoading = ui.NewSignal(false)
	}
	if opts.Shortcut == nil {
		opts.Shortcut = ui.NewSignal(ui.KeyShortcut{})
	}
	if opts.FileDialogSearch == nil {
		opts.FileDialogSearch = ui.NewSignal(true)
	}
	if opts.ClipboardPersistence == nil {
		opts.ClipboardPersistence = ui.NewSignal(false)
	}
	paths := make([]string, 0, len(opts.InitialIgnoreRules))
	enabled := make(map[string]*ui.Signal[bool], len(opts.InitialIgnoreRules))
	for _, rule := range opts.InitialIgnoreRules {
		path := strings.TrimSpace(rule.Path)
		if path == "" {
			continue
		}
		key := strings.ToLower(path)
		if _, exists := enabled[key]; exists {
			continue
		}
		paths = append(paths, path)
		enabled[key] = ui.NewSignal(rule.Enabled)
	}
	pane := &SettingsPane{
		opts:          opts,
		autoStart:     ui.NewSignal(false),
		autoStartErr:  ui.NewSignal(""),
		ignorePaths:   ui.NewSignalFunc(paths, slices.Equal),
		ignoreEnabled: enabled,
		ignoreScroll:  ui.NewScrollState(),
		ignoreDirty:   ui.NewSignal(false),
		addingIgnore:  ui.NewSignal(false),
		ignoreInput:   ui.NewSignal(""),
		ignoreErr:     ui.NewSignal(""),
		addingEngine:  ui.NewSignal(false),
		engineName:    ui.NewSignal(""),
		engineURL:     ui.NewSignal(""),
		engineErr:     ui.NewSignal(""),
		stats:         ui.NewSignal[*files.CatalogStats](nil),
	}
	pane.savedRules = pane.ignoreRules()
	return pane
}

// Refresh 在每次显示设置窗口前同步系统状态，并关闭上次未完成的添加表单。
func (pane *SettingsPane) Refresh() {
	if pane.opts.AutoStartEnabled != nil {
		pane.autoStart.Set(pane.opts.AutoStartEnabled())
	}
	pane.autoStartErr.Set("")
	pane.cancelAddIgnore()
	pane.cancelAddEngine()
	pane.refreshStats()
}

// refreshStats 采样一次文件索引状态；设置窗口每次显示前调用。
func (pane *SettingsPane) refreshStats() {
	if pane.opts.FileStats == nil {
		return
	}
	stats := pane.opts.FileStats()
	pane.stats.Set(&stats)
}

// View 建立设置窗口的根界面：固定标题栏在上，设置项平铺在滚动区域里。
func (pane *SettingsPane) View() ui.Element {
	pane.bindEffects()
	return ui.Column().Style(design.SettingsRoot).Children(func() {
		pane.titleBar()
		ui.ScrollView().Style(design.SettingsScroll).Children(func() {
			pane.generalSection()
			pane.startupSection()
			pane.filterSection()
			pane.engineSection()
			pane.diagnosticsSection()
		})
	})
}

// bindEffects 把设置项的开关变化接到外部回调。首次挂载只记录初始值，
// 不重复写系统状态。
func (pane *SettingsPane) bindEffects() {
	firstAutoStart := true
	suppressAutoStart := false
	ui.Watch(
		func() bool { return pane.autoStart.Get() },
		func(enabled, _ bool) {
			if firstAutoStart {
				firstAutoStart = false
				return
			}
			if suppressAutoStart {
				suppressAutoStart = false
				return
			}
			if pane.opts.SetAutoStart == nil {
				return
			}
			if err := pane.opts.SetAutoStart(enabled); err != nil {
				pane.autoStartErr.Set(err.Error())
				// 失败时把开关拨回实际状态；下一次 Watch 只处理这次回拨。
				suppressAutoStart = true
				pane.autoStart.Set(!enabled)
				return
			}
			pane.autoStartErr.Set("")
		},
	)
	ui.Watch(
		func() float32 { return pane.ignoreScroll.Y() },
		func(y, _ float32) { pane.ignoreY = y },
	)
	firstShortcut := true
	ui.Watch(
		func() ui.KeyShortcut { return pane.opts.Shortcut.Get() },
		func(shortcut, _ ui.KeyShortcut) {
			if firstShortcut {
				firstShortcut = false
				return
			}
			if pane.recordingShortcut {
				return
			}
			if pane.opts.SetShortcut != nil {
				pane.opts.SetShortcut(shortcut)
			}
		},
	)
	firstFileDialogSearch := true
	ui.Watch(
		func() bool { return pane.opts.FileDialogSearch.Get() },
		func(enabled, _ bool) {
			if firstFileDialogSearch {
				firstFileDialogSearch = false
				return
			}
			if pane.opts.SetFileDialogSearch != nil {
				pane.opts.SetFileDialogSearch(enabled)
			}
		},
	)
	firstClipboardPersistence := true
	ui.Watch(
		func() bool { return pane.opts.ClipboardPersistence.Get() },
		func(enabled, _ bool) {
			if firstClipboardPersistence {
				firstClipboardPersistence = false
				return
			}
			if pane.opts.SetClipboardPersistence != nil {
				pane.opts.SetClipboardPersistence(enabled)
			}
		},
	)
}

// titleBar 是自绘标题栏：左侧标题，右侧最小化、最大化/还原、关闭按钮。
func (pane *SettingsPane) titleBar() {
	ui.Row().Style(design.SettingsTitleBar).DragWindow().Children(func() {
		ui.Text(locales.Settings()).Style(design.SettingsTitle)
		ui.Box().Style(style.Grow(1))
		ui.Row().Style(design.SettingsWindowControls).Children(func() {
			ui.Box().
				Style(design.SettingsWindowButton).
				Label(locales.WindowMinimize()).
				OnClick(pane.minimize).
				Children(func() {
					ui.Icon(icons.WindowMinimize).Style(design.SettingsWindowIcon)
				})
			ui.Box().
				Style(design.SettingsWindowButton).
				MaximizeButton().
				Label(func() string {
					if pane.opts.Maximized.Get() {
						return locales.WindowRestore()
					}
					return locales.WindowMaximize()
				}).
				OnClick(pane.toggleMaximize).
				Children(func() {
					ui.Dynamic(func() {
						if pane.opts.Maximized.Get() {
							ui.Icon(icons.WindowRestore).Style(design.SettingsWindowIcon)
						} else {
							ui.Icon(icons.WindowMaximize).Style(design.SettingsWindowIcon)
						}
					})
				})
			ui.Box().
				Style(design.SettingsWindowCloseButton).
				Group().
				Label(locales.WindowClose()).
				OnClick(pane.close).
				Children(func() {
					ui.Icon(icons.WindowClose).Style(design.SettingsWindowCloseIcon)
				})
		})
	})
}

// generalSection 是应用通用配置：界面语言。
func (pane *SettingsPane) generalSection() {
	ui.Column().Style(design.SettingsSection).Children(func() {
		ui.Text(locales.SettingsGeneral()).Style(design.SettingsSectionTitle)
		pane.languageRow()
		pane.switchRow(
			locales.SettingsFileDialogSearch(),
			locales.SettingsFileDialogSearchHint(),
			pane.opts.FileDialogSearch,
			locales.SettingsFileDialogSearch(),
		)
		pane.switchRow(
			locales.SettingsClipboardPersistence(),
			locales.SettingsClipboardPersistenceHint(),
			pane.opts.ClipboardPersistence,
			locales.SettingsClipboardPersistence(),
		)
	})
}

// languageRow 是界面语言设置行：跟随系统、简体中文、English。
func (pane *SettingsPane) languageRow() {
	ui.Row().Style(design.SettingsRow).Children(func() {
		ui.Column().Style(design.SettingsRowText).Children(func() {
			ui.Text(locales.SettingsLanguage()).Style(design.SettingsRowTitle)
			ui.Text(locales.SettingsLanguageHint()).Style(design.SettingsRowHint)
		})
		ui.Row().Style(design.SettingsSegmented).Children(func() {
			pane.languageOption(locales.LanguageSystem(), "")
			pane.languageOption(i18n.Autonym("zh-Hans"), "zh-Hans")
			pane.languageOption(i18n.Autonym("en"), "en")
		})
	})
}

// languageOption 是分段控件中的一个语言选项；tag 为空表示跟随系统。
func (pane *SettingsPane) languageOption(label, tag string) {
	ui.Box().
		Style(design.SettingsSegment, style.Dynamic(func() style.Attr {
			if pane.opts.Locale != nil && pane.opts.Locale.Get() == tag {
				return design.SettingsSegmentActive
			}
			return style.Attr{}
		})).
		Label(label).
		OnClick(func() {
			if pane.opts.SetLocale != nil {
				pane.opts.SetLocale(tag)
			}
		}).
		Children(func() {
			ui.Text(label)
		})
}

// startupSection 是开机自启动配置。
func (pane *SettingsPane) startupSection() {
	ui.Column().Style(design.SettingsSection).Children(func() {
		ui.Text(locales.SettingsStartup()).Style(design.SettingsSectionTitle)
		pane.switchRow(
			locales.AutoStart(),
			locales.AutoStartHint(),
			pane.autoStart,
			locales.AutoStart(),
		)
		pane.shortcutRow()
		pane.homeLayoutRow()
		ui.Show(
			func() bool { return pane.autoStartErr.Get() != "" },
			func() { ui.Text(pane.autoStartErr).Style(design.SettingsError) },
		)
	})
}

// shortcutRow 是唤出启动器的全局快捷键设置行，右侧由 ShortcutRecorder
// 负责录制；开始录制时暂停已注册的全局快捷键，结束后保存并重新注册。
func (pane *SettingsPane) shortcutRow() {
	ui.Row().Style(design.SettingsRow).Children(func() {
		ui.Column().Style(design.SettingsRowText).Children(func() {
			ui.Text(locales.SettingsShortcut()).Style(design.SettingsRowTitle)
			ui.Text(locales.SettingsShortcutHint()).Style(design.SettingsRowHint)
		})
		recorder := ui.ShortcutRecorder(pane.opts.Shortcut)
		// Enter 及其组合键由启动器内部使用（Enter 提交、Ctrl+Enter 以管理员
		// 身份运行），注册成全局唤出键会抢占这些操作，录制时直接拒绝。
		recorder.Validate(func(shortcut ui.KeyShortcut) error {
			if shortcut.Key == ui.KeyEnter {
				return errors.New(locales.ShortcutReserved())
			}
			return nil
		})
		recorder.OnRecording(func(recording bool) {
			pane.recordingShortcut = recording
			if recording {
				if pane.opts.PauseShortcut != nil {
					pane.opts.PauseShortcut()
				}
				return
			}
			if pane.opts.SetShortcut != nil {
				pane.opts.SetShortcut(pane.opts.Shortcut.Peek())
			}
		})
		recorder.Label(locales.SettingsShortcut())
		recorder.Style(design.SettingsShortcutRecorder)
	})
}

// homeLayoutRow 是主页根页面的显示形式设置：列表或网格。
func (pane *SettingsPane) homeLayoutRow() {
	ui.Row().Style(design.SettingsRow).Children(func() {
		ui.Column().Style(design.SettingsRowText).Children(func() {
			ui.Text(locales.SettingsHomeLayout()).Style(design.SettingsRowTitle)
			ui.Text(locales.SettingsHomeLayoutHint()).Style(design.SettingsRowHint)
		})
		ui.Row().Style(design.SettingsSegmented).Children(func() {
			pane.homeLayoutOption(locales.HomeLayoutList(), launcher.HomeLayoutList)
			pane.homeLayoutOption(locales.HomeLayoutGrid(), launcher.HomeLayoutGrid)
		})
	})
}

// homeLayoutOption 是分段控件中的一个布局选项。
func (pane *SettingsPane) homeLayoutOption(label string, layout launcher.HomeLayout) {
	ui.Box().
		Style(design.SettingsSegment, style.Dynamic(func() style.Attr {
			if pane.opts.HomeLayout != nil && pane.opts.HomeLayout.Get() == layout {
				return design.SettingsSegmentActive
			}
			return style.Attr{}
		})).
		Label(label).
		OnClick(func() {
			if pane.opts.SetHomeLayout != nil {
				pane.opts.SetHomeLayout(layout)
			}
		}).
		Children(func() {
			ui.Text(label)
		})
}

// filterSection 是文件搜索的忽略路径配置：可滚动列表内逐项勾选启用、
// 支持删除与添加，下方提供手动重建索引入口。
func (pane *SettingsPane) filterSection() {
	ui.Column().Style(design.SettingsSection).Children(func() {
		ui.Text(locales.SettingsIgnorePaths()).Style(design.SettingsSectionTitle)
		ui.ScrollView().
			TrackScroll(pane.ignoreScroll).
			Style(design.SettingsIgnoreList).
			OnScroll(pane.scrollIgnore).
			Children(func() {
				ui.For(
					pane.ignorePaths,
					func(path string) string { return strings.ToLower(path) },
					func(path string) { pane.ignoreRow(path) },
				)
			})
		ui.Text(locales.SettingsIgnoreHint()).Style(design.SettingsSectionHint)
		ui.Show(
			func() bool { return !pane.addingIgnore.Get() },
			func() {
				ui.Row().
					Style(design.SettingsAddRow).
					Label(locales.AddIgnorePath()).
					OnClick(pane.startAddIgnore).
					Children(func() {
						ui.Icon(icons.Plus).Style(design.SettingsAddIcon)
						ui.Text(locales.AddIgnorePath()).Style(design.SettingsAddText)
					})
			},
		)
		ui.Show(
			func() bool { return pane.addingIgnore.Get() },
			pane.addIgnoreForm,
		)
		ui.Row().Style(design.SettingsActionRow).Children(func() {
			ui.Dynamic(func() {
				loading := pane.opts.IndexLoading.Get()
				label := locales.RebuildIndex()
				if loading {
					label = locales.RebuildingIndex()
				}
				ui.Button(label).
					Style(design.DangerButton).
					Disabled(loading).
					OnClick(pane.rebuildIndex)
			})
			ui.PrimaryButton(locales.Save()).
				Disabled(func() bool { return !pane.ignoreDirty.Get() }).
				OnClick(pane.saveIgnoreRules)
		})
	})
}

// scrollIgnore 由忽略路径列表自己消费滚轮和触控板滚动：滚到边界后也
// 不再传给外层设置页。ignoreY 会累加当前帧内尚未呈现的滚轮增量。
func (pane *SettingsPane) scrollIgnore(event ui.ScrollEvent) bool {
	_, dy := event.Distance()
	if dy == 0 {
		return true
	}
	y := pane.ignoreY + dy
	if maxY := pane.ignoreScroll.MaxY(); y > maxY {
		y = maxY
	}
	if y < 0 {
		y = 0
	}
	if y != pane.ignoreY {
		pane.ignoreY = y
		pane.ignoreScroll.ScrollTo(0, y)
	}
	return true
}

// addIgnoreForm 是添加忽略路径的内联表单。
func (pane *SettingsPane) addIgnoreForm() {
	ui.Column().Style(design.SettingsForm).Children(func() {
		ui.Text(locales.IgnorePathLabel()).Style(design.FormHint)
		input := ui.TextInput(pane.ignoreInput).
			Placeholder(locales.IgnorePathPlaceholder()).
			OnSubmit(pane.submitIgnore)
		input.Label(locales.IgnorePathLabel())
		input.Style(design.FormInput)
		input.AutoFocus()
		ui.Show(
			func() bool { return pane.ignoreErr.Get() != "" },
			func() { ui.Text(pane.ignoreErr).Style(design.FormError) },
		)
		ui.Row().Style(design.SettingsFormActions).Children(func() {
			ui.Button(locales.Cancel()).OnClick(pane.cancelAddIgnore)
			ui.PrimaryButton(locales.Add()).OnClick(pane.submitIgnore)
		})
	})
}

func (pane *SettingsPane) startAddIgnore() {
	pane.ignoreInput.Set("")
	pane.ignoreErr.Set("")
	pane.addingIgnore.Set(true)
}

func (pane *SettingsPane) cancelAddIgnore() {
	pane.addingIgnore.Set(false)
	pane.ignoreInput.Set("")
	pane.ignoreErr.Set("")
}

func (pane *SettingsPane) submitIgnore() {
	path := strings.TrimSpace(pane.ignoreInput.Peek())
	if path == "" {
		pane.ignoreErr.Set(locales.IgnorePathRequired())
		return
	}
	if strings.ContainsAny(path, `\/`) {
		pane.ignoreErr.Set(locales.IgnorePathInvalid())
		return
	}
	key := strings.ToLower(path)
	for _, existing := range pane.ignorePaths.Peek() {
		if strings.ToLower(existing) == key {
			pane.ignoreErr.Set(locales.IgnorePathDuplicate())
			return
		}
	}
	paths := pane.ignorePaths.Peek()
	next := make([]string, 0, len(paths)+1)
	next = append(next, paths...)
	next = append(next, path)
	// 新添加的路径默认勾选启用并立即保存、重建文件索引。
	pane.ignoreEnabled[key] = ui.NewSignal(true)
	pane.ignorePaths.Set(next)
	pane.addingIgnore.Set(false)
	pane.ignoreInput.Set("")
	pane.ignoreErr.Set("")
	pane.updateIgnoreDirty()
}

// ignoreRow 是忽略路径列表的一行：整行或复选框都可切换启用，右侧删除按钮
// 移除该条目。勾选变化通过 Watch 保存并应用，首次挂载只记录初始值。
func (pane *SettingsPane) ignoreRow(path string) {
	checked := pane.ignoreEnabled[strings.ToLower(path)]
	if checked == nil {
		return
	}
	first := true
	ui.Watch(
		func() bool { return checked.Get() },
		func(_, _ bool) {
			if first {
				first = false
				return
			}
			pane.updateIgnoreDirty()
		},
	)
	ui.Row().
		Style(design.SettingsIgnoreRow).
		OnClick(func() { checked.Set(!checked.Peek()) }).
		Children(func() {
			ui.Checkbox(checked, "").Label(path)
			ui.Text(path).Style(design.SettingsIgnorePath)
			ui.Box().
				Style(design.SettingsDeleteButton).
				Label(locales.ContextDelete()).
				OnClick(func() { pane.deleteIgnoreRule(path) }).
				Children(func() {
					ui.Icon(icons.Trash).Style(design.SettingsDeleteIcon)
				})
		})
}

// ignoreRules 由当前列表顺序和各项勾选状态生成规则列表。
func (pane *SettingsPane) ignoreRules() []files.IgnoreRule {
	paths := pane.ignorePaths.Peek()
	rules := make([]files.IgnoreRule, 0, len(paths))
	for _, path := range paths {
		enabled := false
		if signal := pane.ignoreEnabled[strings.ToLower(path)]; signal != nil {
			enabled = signal.Peek()
		}
		rules = append(rules, files.IgnoreRule{Path: path, Enabled: enabled})
	}
	return rules
}

// deleteIgnoreRule 从列表移除一条忽略路径并通知外部保存与应用。
func (pane *SettingsPane) deleteIgnoreRule(path string) {
	key := strings.ToLower(path)
	paths := pane.ignorePaths.Peek()
	next := make([]string, 0, len(paths))
	for _, item := range paths {
		if strings.ToLower(item) != key {
			next = append(next, item)
		}
	}
	if len(next) == len(paths) {
		return
	}
	pane.ignorePaths.Set(next)
	delete(pane.ignoreEnabled, key)
	pane.updateIgnoreDirty()
}

// updateIgnoreDirty 比较当前列表与上次保存的快照，更新保存按钮状态。
func (pane *SettingsPane) updateIgnoreDirty() {
	pane.ignoreDirty.Set(!slices.Equal(pane.ignoreRules(), pane.savedRules))
}

// saveIgnoreRules 把当前忽略路径列表交给外部保存并应用；之后保存按钮
// 回到禁用状态，直到用户再次修改。
func (pane *SettingsPane) saveIgnoreRules() {
	if pane.opts.SetIgnoreRules == nil {
		return
	}
	rules := pane.ignoreRules()
	pane.opts.SetIgnoreRules(rules)
	pane.savedRules = slices.Clone(rules)
	pane.ignoreDirty.Set(false)
}

// rebuildIndex 请求外部手动触发一次完整索引重建。
func (pane *SettingsPane) rebuildIndex() {
	if pane.opts.RebuildIndex != nil {
		pane.opts.RebuildIndex()
	}
}

// switchRow 是一行设置开关：左侧标题与说明，右侧 Switch。
func (pane *SettingsPane) switchRow(title, hint string, on *ui.Signal[bool], label string) {
	ui.Row().Style(design.SettingsRow).Children(func() {
		ui.Column().Style(design.SettingsRowText).Children(func() {
			ui.Text(title).Style(design.SettingsRowTitle)
			ui.Text(hint).Style(design.SettingsRowHint)
		})
		ui.Switch(on, "").Label(label)
	})
}

// diagnosticsSection 展示文件索引的只读运行状态：条目数、忽略规则
// 排除量、各卷 USN 状态、索引缓存与进程内存。数据在打开设置窗口时采样。
func (pane *SettingsPane) diagnosticsSection() {
	ui.Column().Style(design.SettingsSection).Children(func() {
		ui.Text(locales.SettingsDiagnostics()).Style(design.SettingsSectionTitle)
		ui.Dynamic(func() {
			stats := pane.stats.Get()
			if stats == nil {
				return
			}
			if stats.Error != "" {
				message := locales.FilesIndexFailed()
				if stats.Error == files.ErrorAccessDenied {
					message = locales.FilesNeedAdmin()
				}
				ui.Text(message).Style(design.SettingsError)
			} else if stats.Loading {
				ui.Text(locales.FilesIndexing()).Style(design.SettingsSectionHint)
			}
			pane.diagnosticRow(locales.DiagnosticsEntries(), locales.DiagnosticsItemsValue(formatCount(stats.Entries)))
			pane.diagnosticRow(locales.DiagnosticsExcluded(), locales.DiagnosticsItemsValue(formatCount(stats.Excluded)))
			pane.diagnosticRow(
				locales.DiagnosticsIgnoredRules(),
				locales.DiagnosticsIgnoredValue(strconv.Itoa(len(stats.IgnorePaths))),
			)
			ui.Text(locales.DiagnosticsVolumes()).Style(design.SettingsRowTitle)
			if len(stats.Volumes) == 0 {
				ui.Text(locales.DiagnosticsNoVolumes()).Style(design.SettingsSectionHint)
			} else {
				for _, volume := range stats.Volumes {
					pane.volumeRow(volume)
				}
			}
			if stats.DatabaseSize == 0 && stats.LastSaved.IsZero() {
				pane.diagnosticRow(locales.DiagnosticsDatabase(), locales.DiagnosticsNoDatabase())
			} else {
				pane.diagnosticRow(locales.DiagnosticsDatabase(), formatSize(stats.DatabaseSize))
			}
			if stats.DatabasePath != "" {
				ui.Text(stats.DatabasePath).Style(design.SettingsSectionHint)
			}
			if !stats.LastSaved.IsZero() {
				ui.Text(locales.DiagnosticsLastSaved(formatTime(stats.LastSaved))).Style(design.SettingsSectionHint)
			}
			pane.diagnosticRow(
				locales.DiagnosticsMemory(),
				formatSize(int64(stats.WorkingSet))+" / "+formatSize(int64(stats.PrivateBytes)),
			)
		})
	})
}

// diagnosticRow 是诊断分区里的一行：左侧标题，右侧数值。
func (pane *SettingsPane) diagnosticRow(title, value string) {
	ui.Row().Style(design.SettingsRow).Children(func() {
		ui.Text(title).Style(design.SettingsRowTitle)
		ui.Box().Style(style.Grow(1))
		ui.Text(value).Style(design.SettingsRowValue)
	})
}

// volumeRow 是诊断分区里的一个卷状态行：挂载点与条目/USN 摘要。
func (pane *SettingsPane) volumeRow(volume files.VolumeStats) {
	entries := formatCount(volume.Entries)
	detail := locales.DiagnosticsVolumeInactive(entries)
	if volume.JournalActive {
		detail = locales.DiagnosticsVolumeActive(entries)
	}
	ui.Row().Style(design.SettingsRow).Children(func() {
		ui.Column().Style(design.SettingsRowText).Children(func() {
			ui.Text(volume.Root).Style(design.SettingsRowTitle)
			ui.Text(detail).Style(design.SettingsRowHint)
		})
	})
}

// formatCount 给整数加上千位分隔符，例如 2865535 → 2,865,535。
func formatCount(value int) string {
	text := strconv.Itoa(value)
	if len(text) <= 3 {
		return text
	}
	prefix := len(text) % 3
	var builder strings.Builder
	if prefix > 0 {
		builder.WriteString(text[:prefix])
	}
	for index := prefix; index < len(text); index += 3 {
		if builder.Len() > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(text[index : index+3])
	}
	return builder.String()
}

// engineSection 是搜索引擎配置：引擎列表、默认引擎选择、图标刷新与
// 添加入口。
func (pane *SettingsPane) engineSection() {
	ui.Column().Style(design.SettingsSection).Children(func() {
		ui.Row().Style(design.SettingsSectionHeader).Children(func() {
			ui.Text(locales.SettingsSearchEngines()).Style(design.SettingsSectionHeading)
			ui.Dynamic(func() {
				refreshing := pane.opts.RefreshingIcons != nil && pane.opts.RefreshingIcons.Get()
				label := locales.RefreshEngineIcons()
				if refreshing {
					label = locales.RefreshingEngineIcons()
				}
				ui.Button(label).
					Disabled(refreshing).
					OnClick(func() {
						if !refreshing && pane.opts.RefreshEngineIcons != nil {
							pane.opts.RefreshEngineIcons()
						}
					})
			})
		})
		if pane.opts.Engines != nil {
			ui.For(pane.opts.Engines, func(engine launcher.SearchEngine) string {
				return engine.Id
			}, func(engine launcher.SearchEngine) {
				pane.engineRow(engine)
			})
		}
		ui.Show(
			func() bool { return !pane.addingEngine.Get() },
			func() {
				ui.Row().
					Style(design.SettingsAddRow).
					Label(locales.AddSearchEngine()).
					OnClick(pane.startAddEngine).
					Children(func() {
						ui.Icon(icons.Plus).Style(design.SettingsAddIcon)
						ui.Text(locales.AddSearchEngine()).Style(design.SettingsAddText)
					})
			},
		)
		ui.Show(
			func() bool { return pane.addingEngine.Get() },
			pane.addEngineForm,
		)
	})
}

// engineRow 是一个搜索引擎条目：点击设为默认；右侧删除按钮对所有引擎
// 显示，只剩最后一个引擎时禁用删除。
func (pane *SettingsPane) engineRow(engine launcher.SearchEngine) {
	ui.Row().
		Style(design.EngineRow).
		OnClick(func() {
			if pane.opts.SetDefaultEngine != nil {
				pane.opts.SetDefaultEngine(engine.Id)
			}
		}).
		Children(func() {
			iconElement(engine.Icon, engine.IconColor, design.EngineRowIcon)
			ui.Column().Style(design.EngineRowText).Children(func() {
				ui.Text(engine.Name).Style(design.EngineRowName)
				ui.Text(engine.URL).Style(design.EngineRowURL)
			})
			ui.Show(
				func() bool {
					return pane.opts.DefaultEngine != nil && pane.opts.DefaultEngine.Get() == engine.Id
				},
				func() {
					ui.Row().Style(design.EngineDefaultBadge).Children(func() {
						ui.Icon(icons.Check).Style(design.EngineDefaultIcon)
						ui.Text(locales.SettingsDefaultEngine()).Style(design.EngineDefaultText)
					})
				},
			)
			ui.Box().
				Style(design.SettingsDeleteButton, style.Disabled(style.Opacity(0.35))).
				Label(locales.ContextDelete()).
				Disabled(func() bool {
					if pane.opts.Engines == nil {
						return true
					}
					return len(pane.opts.Engines.Get()) <= 1
				}).
				OnClick(func() {
					if pane.opts.Engines != nil && len(pane.opts.Engines.Peek()) <= 1 {
						return
					}
					if pane.opts.DeleteEngine != nil {
						pane.opts.DeleteEngine(engine.Id)
					}
				}).
				Children(func() {
					ui.Icon(icons.Trash).Style(design.SettingsDeleteIcon)
				})
		})
}

// addEngineForm 是设置页内展开的添加搜索引擎表单。
func (pane *SettingsPane) addEngineForm() {
	ui.Column().Style(design.SettingsForm).Children(func() {
		ui.Text(locales.EngineName()).Style(design.FormHint)
		nameInput := ui.TextInput(pane.engineName).Placeholder(locales.EngineName())
		nameInput.Label(locales.EngineName())
		nameInput.Style(design.FormInput)
		nameInput.AutoFocus()
		ui.Text(locales.EngineURL()).Style(design.FormHint)
		urlInput := ui.TextInput(pane.engineURL).
			Placeholder(locales.EngineURL()).
			OnSubmit(pane.submitEngine)
		urlInput.Label(locales.EngineURL())
		urlInput.Style(design.FormInput)
		ui.Text(locales.EngineURLHint()).Style(design.FormHint)
		ui.Show(
			func() bool { return pane.engineErr.Get() != "" },
			func() { ui.Text(pane.engineErr).Style(design.FormError) },
		)
		ui.Row().Style(design.SettingsFormActions).Children(func() {
			ui.Button(locales.Cancel()).OnClick(pane.cancelAddEngine)
			ui.PrimaryButton(locales.Add()).OnClick(pane.submitEngine)
		})
	})
}

func (pane *SettingsPane) startAddEngine() {
	pane.engineName.Set("")
	pane.engineURL.Set("")
	pane.engineErr.Set("")
	pane.addingEngine.Set(true)
}

func (pane *SettingsPane) cancelAddEngine() {
	pane.addingEngine.Set(false)
	pane.engineName.Set("")
	pane.engineURL.Set("")
	pane.engineErr.Set("")
}

func (pane *SettingsPane) submitEngine() {
	if pane.opts.AddEngine == nil {
		return
	}
	err := pane.opts.AddEngine(
		strings.TrimSpace(pane.engineName.Peek()),
		strings.TrimSpace(pane.engineURL.Peek()),
	)
	if err != nil {
		pane.engineErr.Set(err.Error())
		return
	}
	pane.cancelAddEngine()
}

func (pane *SettingsPane) minimize() {
	if pane.opts.Minimize != nil {
		pane.opts.Minimize()
	}
}

func (pane *SettingsPane) toggleMaximize() {
	if pane.opts.ToggleMaximize != nil {
		pane.opts.ToggleMaximize()
	}
}

func (pane *SettingsPane) close() {
	if pane.opts.Close != nil {
		pane.opts.Close()
	}
}
