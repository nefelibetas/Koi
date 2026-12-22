package pages

import (
	"slices"
	"testing"
	"time"

	"koi/internal/files"
	"koi/internal/launcher"

	"github.com/egoist/mygo/ui"
)

func TestSettingsClipboardPersistenceSwitch(t *testing.T) {
	enabled := ui.NewSignal(false)
	var calls []bool
	pane := NewSettingsPane(SettingsOptions{
		ClipboardPersistence:    enabled,
		SetClipboardPersistence: func(on bool) { calls = append(calls, on) },
	})
	tt := ui.NewTester(func() { pane.View() }, 720, 1400)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !tt.HasText("保存剪贴板历史") {
		t.Fatalf("settings missing clipboard persistence switch: %v", tt.Texts())
	}
	enabled.Set(true)
	tt.Frame()
	if len(calls) != 1 || !calls[0] {
		t.Fatalf("enable calls = %v", calls)
	}
	enabled.Set(false)
	tt.Frame()
	if len(calls) != 2 || calls[1] {
		t.Fatalf("disable calls = %v", calls)
	}
}

func TestSettingsDiagnostics(t *testing.T) {
	layout := ui.NewSignal(launcher.HomeLayoutList)
	lastSaved := time.Date(2026, 12, 22, 10, 30, 0, 0, time.Local)
	pane := NewSettingsPane(SettingsOptions{
		HomeLayout: layout,
		FileStats: func() files.CatalogStats {
			return files.CatalogStats{
				Entries:     2865535,
				Excluded:    42,
				IgnorePaths: []string{"windows", "node_modules"},
				Volumes: []files.VolumeStats{
					{Root: `C:\`, Entries: 2865535, JournalActive: true},
					{Root: `D:\`, Entries: 100, JournalActive: false},
				},
				DatabasePath: `C:\Users\Test\AppData\Local\Koi\files.db`,
				DatabaseSize: 12 << 20,
				LastSaved:    lastSaved,
				WorkingSet:   180 << 20,
				PrivateBytes: 120 << 20,
			}
		},
	})
	pane.Refresh()
	tt := ui.NewTester(func() { pane.View() }, 720, 1400)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()

	for _, want := range []string{
		"索引与诊断",
		"2,865,535 条",
		"42 条",
		"2 项",
		`C:\`,
		"2,865,535 条 · USN 增量正常",
		"100 条 · USN 不可用",
		"12.0 MB",
		`C:\Users\Test\AppData\Local\Koi\files.db`,
		"上次保存 2026-12-22 10:30",
		"180.0 MB / 120.0 MB",
	} {
		if !tt.HasText(want) {
			t.Fatalf("diagnostics missing %q: %v", want, tt.Texts())
		}
	}
}

func TestSettingsHomeLayoutAndRefreshIcons(t *testing.T) {
	layout := ui.NewSignal(launcher.HomeLayoutList)
	refreshing := ui.NewSignal(false)
	var layouts []launcher.HomeLayout
	refreshCalls := 0
	pane := NewSettingsPane(SettingsOptions{
		HomeLayout:      layout,
		RefreshingIcons: refreshing,
		SetHomeLayout: func(next launcher.HomeLayout) {
			layouts = append(layouts, next)
			layout.Set(next)
		},
		RefreshEngineIcons: func() {
			refreshCalls++
		},
	})
	tt := ui.NewTester(func() { pane.View() }, 720, 1200)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()

	if err := tt.Click("网格"); err != nil {
		t.Fatalf("click 网格: %v", err)
	}
	if got := layout.Peek(); got != launcher.HomeLayoutGrid {
		t.Fatalf("layout after clicking 网格 = %q", got)
	}
	if err := tt.Click("列表"); err != nil {
		t.Fatalf("click 列表: %v", err)
	}
	if got := layout.Peek(); got != launcher.HomeLayoutList {
		t.Fatalf("layout after clicking 列表 = %q", got)
	}
	if !slices.Equal(layouts, []launcher.HomeLayout{launcher.HomeLayoutGrid, launcher.HomeLayoutList}) {
		t.Fatalf("layout callbacks = %v", layouts)
	}

	if err := tt.Click("刷新图标"); err != nil {
		t.Fatalf("click 刷新图标: %v", err)
	}
	if refreshCalls != 1 {
		t.Fatalf("refresh calls = %d", refreshCalls)
	}

	refreshing.Set(true)
	tt.Frame()
	if !tt.HasText("正在刷新图标…") {
		t.Fatalf("refreshing state missing: %v", tt.Texts())
	}
}
