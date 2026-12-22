package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"koi/internal/clipboard"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func savedTextEntry(text string, at time.Time) clipboard.Entry {
	return clipboard.Entry{
		CapturedAt: at,
		Kind:       clipboard.KindText,
		Items: []clipboard.Item{{
			Representations: []clipboard.Representation{{Format: transfer.Text, Data: []byte(text)}},
		}},
		Formats:   []clipboard.FormatInfo{{Format: transfer.Text, Size: len(text)}},
		TotalSize: int64(len(text)),
	}
}

func TestLoadSavedClipboardPreservesOrder(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI persistence requires Windows")
	}
	path := filepath.Join(t.TempDir(), "clipboard.dat")
	now := time.Now()
	saved := []clipboard.Entry{
		savedTextEntry("newer", now),
		savedTextEntry("older", now.Add(-time.Minute)),
	}
	if err := clipboard.SaveHistory(path, saved); err != nil {
		t.Fatal(err)
	}
	history := clipboard.NewHistory()
	entries, err := loadSavedClipboard(path, history)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Text() != "newer" || entries[1].Text() != "older" {
		t.Fatalf("restored = %+v", entries)
	}
	if got := history.Entries(); len(got) != 2 || got[0].Text() != "newer" {
		t.Fatalf("history order = %+v", got)
	}
}

func TestClipboardPersisterToggleAndDebounce(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI persistence requires Windows")
	}
	path := filepath.Join(t.TempDir(), "Koi", "clipboard.dat")
	history := clipboard.NewHistory()
	if _, ok := history.AddEntry(savedTextEntry("first", time.Now())); !ok {
		t.Fatal("failed to add first entry")
	}
	persister := newClipboardPersister(path, history, false, 10*time.Millisecond)

	// 默认关闭时不写盘。
	persister.Notify()
	persister.Flush()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("disabled persistence created file: %v", err)
	}

	// 开启时立即异步保存当前历史；Flush 确保写入完成后校验。
	persister.SetEnabled(true)
	persister.Flush()
	entries, err := clipboard.LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Text() != "first" {
		t.Fatalf("after enable = %+v", entries)
	}

	// 防抖保存：新增条目后经延时自动写盘。
	if _, ok := history.AddEntry(savedTextEntry("second", time.Now())); !ok {
		t.Fatal("failed to add second entry")
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	persister.Notify()
	// 只通过 stat 等待原子替换完成，再一次性解密读取；在 Windows 上一边
	// 轮询读取目标文件一边重命名会因共享冲突导致写入失败。
	deadline := time.Now().Add(2 * time.Second)
	for {
		info, statErr := os.Stat(path)
		if statErr == nil && !info.ModTime().Equal(before.ModTime()) {
			entries, err = clipboard.LoadHistory(path)
			if err == nil && len(entries) == 2 && entries[0].Text() == "second" && entries[1].Text() == "first" {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("debounced save did not finish: entries=%+v err=%v", entries, err)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// 关闭时删除已保存文件，之后的通知不再写盘。
	persister.SetEnabled(false)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("after disable file still exists: %v", err)
	}
	if _, ok := history.AddEntry(savedTextEntry("third", time.Now())); !ok {
		t.Fatal("failed to add third entry")
	}
	persister.Notify()
	persister.Flush()
	time.Sleep(30 * time.Millisecond)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("notify after disable recreated file: %v", err)
	}
}

func TestSetClipboardPersistenceWiring(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI persistence requires Windows")
	}
	isolateConfigDir(t)
	history := clipboard.NewHistory()
	if _, ok := history.AddEntry(savedTextEntry("kept", time.Now())); !ok {
		t.Fatal("failed to add entry")
	}
	path := filepath.Join(t.TempDir(), "clipboard.dat")
	launcher := &Launcher{
		Clipboard:            history,
		ClipboardPersistence: ui.NewSignal(false),
		clipboardPersist:     newClipboardPersister(path, history, false, 0),
	}
	launcher.setClipboardPersistence(true)
	if !launcher.ClipboardPersistence.Peek() {
		t.Fatal("signal not enabled")
	}
	if !loadSettings().PersistClipboard {
		t.Fatal("settings not saved")
	}
	launcher.FlushClipboardPersistence()
	if entries, err := clipboard.LoadHistory(path); err != nil || len(entries) != 1 {
		t.Fatalf("persisted = %+v err=%v", entries, err)
	}

	launcher.setClipboardPersistence(false)
	if launcher.ClipboardPersistence.Peek() || loadSettings().PersistClipboard {
		t.Fatal("disable not saved")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file kept after disable: %v", err)
	}
}
