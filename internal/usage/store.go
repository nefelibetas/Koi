// Package usage 记录应用和文件的打开次数与最近使用时间，用于在同匹配
// 质量内按热度排序。记录只保存在内存和一个 JSON 文件里，按分数保留
// 前 maxEntries 项。
package usage

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// maxEntries 是持久化保留的热度条目上限。
	maxEntries = 1000
	// saveDelay 合并短时间内的连续记录后再写盘；退出时由调用方 Flush。
	saveDelay = 2 * time.Second
)

const (
	hour = int64(time.Hour / time.Second)
	day  = 24 * hour
)

// Entry 是单个条目的使用记录。ID 是启动器条目 ID（app:…、file:…），
// 文件路径统一按 ASCII 忽略大小写保存。
type Entry struct {
	ID       string `json:"id"`
	Count    int    `json:"count"`
	LastUsed int64  `json:"lastUsed"`
}

// Store 是使用记录的内存表和 JSON 持久化。
type Store struct {
	mu      sync.Mutex
	path    string
	entries map[string]Entry
	timer   *time.Timer
	dirty   bool
}

// Open 读取使用记录文件；文件不存在或损坏时返回空表，不阻止启动。
func Open(path string) *Store {
	store := &Store{path: path, entries: map[string]Entry{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("read usage: %v", err)
		}
		return store
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		log.Printf("parse usage: %v", err)
		return store
	}
	for _, entry := range entries {
		key := normalizeID(entry.ID)
		if key == "" || entry.Count <= 0 || entry.LastUsed <= 0 {
			continue
		}
		// 同一 ID 出现多次时保留次数和最近时间更高的记录。
		current, ok := store.entries[key]
		if !ok || entry.Count > current.Count || (entry.Count == current.Count && entry.LastUsed > current.LastUsed) {
			entry.ID = key
			store.entries[key] = entry
		}
	}
	return store
}

// Record 记录一次打开，时间取当前时间。
func (store *Store) Record(id string) {
	store.RecordAt(id, time.Now())
}

// RecordAt 在指定时间记录一次打开，供测试使用固定时钟。
func (store *Store) RecordAt(id string, now time.Time) {
	key := normalizeID(id)
	if store == nil || key == "" {
		return
	}
	store.mu.Lock()
	entry := store.entries[key]
	entry.ID = key
	entry.Count++
	entry.LastUsed = now.Unix()
	store.entries[key] = entry
	store.dirty = true
	if store.timer == nil {
		store.timer = time.AfterFunc(saveDelay, store.flush)
	}
	store.mu.Unlock()
}

// Score 返回指定条目在 now 时刻的热度分数；没有记录时返回 0。
// 分数是打开次数乘以按最近使用时间分档的权重。
func (store *Store) Score(id string, now time.Time) int64 {
	if store == nil {
		return 0
	}
	key := normalizeID(id)
	store.mu.Lock()
	entry, ok := store.entries[key]
	store.mu.Unlock()
	if !ok {
		return 0
	}
	return scoreOf(entry, now)
}

// Scores 对每个有正分数的条目调用 fn。fn 在持有存储锁时运行，不能回调
// Store 的方法；需要缓存或排序时由调用方在回调里处理。
func (store *Store) Scores(now time.Time, fn func(id string, score int64)) {
	if store == nil || fn == nil {
		return
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	for _, entry := range store.entries {
		if score := scoreOf(entry, now); score > 0 {
			fn(entry.ID, score)
		}
	}
}

// Flush 立即把未保存的记录写盘，供退出流程调用。
func (store *Store) Flush() {
	if store == nil {
		return
	}
	store.mu.Lock()
	if store.timer != nil {
		store.timer.Stop()
		store.timer = nil
	}
	if !store.dirty {
		store.mu.Unlock()
		return
	}
	entries := store.snapshotLocked()
	store.mu.Unlock()
	store.write(entries)
}

// flush 是防抖定时器的回调，在后台 goroutine 里写盘。
func (store *Store) flush() {
	store.mu.Lock()
	store.timer = nil
	if !store.dirty {
		store.mu.Unlock()
		return
	}
	entries := store.snapshotLocked()
	store.mu.Unlock()
	store.write(entries)
}

// snapshotLocked 按热度保留前 maxEntries 项并替换内存表，使长期运行时的
// 条目数也受上限约束。调用方必须持有 store.mu。
func (store *Store) snapshotLocked() []Entry {
	now := time.Now()
	entries := make([]Entry, 0, len(store.entries))
	for _, entry := range store.entries {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		si, sj := scoreOf(entries[i], now), scoreOf(entries[j], now)
		if si != sj {
			return si > sj
		}
		if entries[i].LastUsed != entries[j].LastUsed {
			return entries[i].LastUsed > entries[j].LastUsed
		}
		return entries[i].ID < entries[j].ID
	})
	if len(entries) > maxEntries {
		entries = entries[:maxEntries]
	}
	kept := make(map[string]Entry, len(entries))
	for _, entry := range entries {
		kept[entry.ID] = entry
	}
	store.entries = kept
	store.dirty = false
	return entries
}

func (store *Store) write(entries []Entry) {
	if store.path == "" {
		return
	}
	data, err := json.MarshalIndent(entries, "", "\t")
	if err != nil {
		log.Printf("encode usage: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(store.path), 0o755); err != nil {
		log.Printf("create usage directory: %v", err)
		return
	}
	if err := os.WriteFile(store.path, data, 0o644); err != nil {
		log.Printf("write usage: %v", err)
	}
}

// scoreOf 用最近使用时间分档权重乘以打开次数；最近打开的次数权重更高，
// 时间越久权重越低，但不会降到 0。
func scoreOf(entry Entry, now time.Time) int64 {
	if entry.Count <= 0 || entry.LastUsed <= 0 {
		return 0
	}
	age := now.Unix() - entry.LastUsed
	if age < 0 {
		age = 0
	}
	weight := int64(25)
	switch {
	case age < hour:
		weight = 400
	case age < day:
		weight = 300
	case age < 7*day:
		weight = 200
	case age < 30*day:
		weight = 100
	}
	return int64(entry.Count) * weight
}

// normalizeID 把文件路径统一成 ASCII 小写，与文件索引 fold 的大小写规则
// 保持一致；应用 ID 保持原样。
func normalizeID(id string) string {
	const prefix = "file:"
	if !strings.HasPrefix(id, prefix) {
		return id
	}
	raw := []byte(id)
	for i := len(prefix); i < len(raw); i++ {
		if raw[i] >= 'A' && raw[i] <= 'Z' {
			raw[i] += 'a' - 'A'
		}
	}
	return string(raw)
}
