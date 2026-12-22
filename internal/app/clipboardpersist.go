package app

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"koi/internal/clipboard"
)

// clipboardSaveDelay 合并短时间内的剪贴板变化后再加密写盘。
const clipboardSaveDelay = 800 * time.Millisecond

// clipboardFile 是剪贴板历史持久化文件的路径，与 settings.json 同目录。
func clipboardFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Koi", "clipboard.dat")
}

// clipboardPersister 把剪贴板历史异步、防抖、按当前用户加密写盘。所有
// 文件写入都在 writeMu 下串行执行，因此关闭开关时删除文件不会和正在
// 进行的写入交错；generation/seq 用来丢弃开关切换或防抖前的过期任务。
type clipboardPersister struct {
	mu         sync.Mutex
	writeMu    sync.Mutex
	path       string
	history    *clipboard.History
	enabled    bool
	generation uint64
	seq        uint64
	timer      *time.Timer
	delay      time.Duration
}

func newClipboardPersister(path string, history *clipboard.History, enabled bool, delay time.Duration) *clipboardPersister {
	if delay <= 0 {
		delay = clipboardSaveDelay
	}
	return &clipboardPersister{
		path:    path,
		history: history,
		enabled: enabled,
		delay:   delay,
	}
}

// loadSavedClipboard 解密已保存的历史并追加到内存历史，返回最新的历史
// 列表信号值。持久化文件按最新在前保存，这里按最旧在前恢复，使 AddEntry
// 的容量淘汰规则保持正确。
func loadSavedClipboard(path string, history *clipboard.History) ([]clipboard.Entry, error) {
	entries, err := clipboard.LoadHistory(path)
	if err != nil {
		return nil, err
	}
	for i := len(entries) - 1; i >= 0; i-- {
		history.AddEntry(entries[i])
	}
	return history.Entries(), nil
}

// Notify 在剪贴板历史变化后调用，合并短时间内的多次变化后再写盘。
func (persister *clipboardPersister) Notify() {
	persister.mu.Lock()
	if !persister.enabled || persister.history == nil {
		persister.mu.Unlock()
		return
	}
	persister.seq++
	seq := persister.seq
	if persister.timer != nil {
		persister.timer.Stop()
	}
	persister.timer = time.AfterFunc(persister.delay, func() { persister.fire(seq) })
	persister.mu.Unlock()
}

func (persister *clipboardPersister) fire(seq uint64) {
	persister.mu.Lock()
	if !persister.enabled || persister.seq != seq {
		persister.mu.Unlock()
		return
	}
	persister.timer = nil
	generation := persister.generation
	persister.mu.Unlock()
	persister.write(generation)
}

// write 在当前 generation 仍有效时把历史加密写盘。写盘前在 writeMu 下
// 再次确认开关状态，避免与关闭操作的删除文件交错。
func (persister *clipboardPersister) write(generation uint64) {
	if persister.history == nil {
		return
	}
	persister.writeMu.Lock()
	defer persister.writeMu.Unlock()
	persister.mu.Lock()
	ok := persister.enabled && persister.generation == generation
	persister.mu.Unlock()
	if !ok {
		return
	}
	if err := clipboard.SaveHistory(persister.path, persister.history.Entries()); err != nil {
		log.Printf("save clipboard history: %v", err)
	}
}

// SetEnabled 切换持久化：开启时立即异步保存当前内存历史，关闭时停止
// 写入并删除已保存的加密文件。
func (persister *clipboardPersister) SetEnabled(enabled bool) {
	persister.mu.Lock()
	changed := persister.enabled != enabled
	persister.enabled = enabled
	if changed {
		persister.generation++
	}
	generation := persister.generation
	if persister.timer != nil {
		persister.timer.Stop()
		persister.timer = nil
	}
	persister.seq++
	persister.mu.Unlock()
	if !changed {
		return
	}
	if !enabled {
		persister.writeMu.Lock()
		if err := os.Remove(persister.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("remove clipboard history: %v", err)
		}
		persister.writeMu.Unlock()
		return
	}
	if persister.history != nil {
		go persister.write(generation)
	}
}

// Flush 立即写入未保存的历史，供退出流程调用。
func (persister *clipboardPersister) Flush() {
	persister.mu.Lock()
	if persister.timer != nil {
		persister.timer.Stop()
		persister.timer = nil
	}
	persister.seq++
	enabled := persister.enabled
	generation := persister.generation
	persister.mu.Unlock()
	if enabled {
		persister.write(generation)
	}
}

// notifyClipboardChanged 在剪贴板历史增删后通知持久化控制器。
func (launcher *Launcher) notifyClipboardChanged() {
	if launcher.clipboardPersist != nil {
		launcher.clipboardPersist.Notify()
	}
}

// FlushClipboardPersistence 立即保存尚未落盘的剪贴板历史，供退出流程调用。
func (launcher *Launcher) FlushClipboardPersistence() {
	if launcher.clipboardPersist != nil {
		launcher.clipboardPersist.Flush()
	}
}
