// Package clipboard 保存系统剪贴板变化的内存历史，并提供可选的加密持久化。
//
// 每次变化保存完整快照：所有 item 及其全部 representation 的原始字节，
// 因此复制回剪贴板时可以恢复文本、HTML、图片、文件列表以及自定义格式。
// 历史默认只保存在内存中；调用方可以用 SaveHistory/LoadHistory 按需将其
// 加密写入磁盘。
package clipboard

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// Kind 是条目主要内容的分类，只用于列表图标和默认预览；Entry 仍保留
// 全部格式。
type Kind string

const (
	// KindText 是文本内容，包括纯文本、HTML 和 Markdown。
	KindText Kind = "text"
	// KindImage 包含 PNG 图片。
	KindImage Kind = "image"
	// KindFiles 包含本地文件或目录列表。
	KindFiles Kind = "files"
	// KindOther 是其他无法预览的格式。
	KindOther Kind = "other"
)

// Representation 是剪贴板中的一种格式及其读取到的字节。
type Representation struct {
	Format transfer.Format
	Data   []byte
}

// Item 是剪贴板中的一个 item，包含同一内容的多种格式。
type Item struct {
	Representations []Representation
}

// FormatInfo 是格式列表中展示的一项；Size 是同格式所有表示的总字节数。
type FormatInfo struct {
	Format transfer.Format
	Size   int
}

// FileInfo 描述文件列表中的一个路径及其创建历史时的状态。
type FileInfo struct {
	Path    string
	Name    string
	Size    int64 // -1 表示无法读取大小
	Missing bool
}

// Entry 是一次剪贴板变化保存的完整快照。
type Entry struct {
	ID         string
	CapturedAt time.Time
	Kind       Kind
	Items      []Item
	Formats    []FormatInfo
	Files      []FileInfo
	// ImageWidth 和 ImageHeight 是 PNG 图片的像素尺寸；非图片或解码失败时为 0。
	ImageWidth  int
	ImageHeight int
	// ImageSize 是主 PNG 表示的字节数。
	ImageSize int64
	// TotalSize 是所有表示字节数的总和。
	TotalSize int64
}

// FromData 把 MyGo 的剪贴板快照转换成内存条目。读取失败的格式会被跳过，
// 其余格式照常保留，满足“能读多少读多少”。
func FromData(data transfer.Data, capturedAt time.Time) (Entry, bool) {
	entry := Entry{CapturedAt: capturedAt}
	formatSizes := make(map[transfer.Format]int)
	var formatOrder []transfer.Format
	for _, item := range data.Items() {
		var reps []Representation
		for _, format := range item.Formats() {
			data, err := item.Read(format)
			if err != nil {
				continue
			}
			reps = append(reps, Representation{Format: format, Data: data})
			if _, ok := formatSizes[format]; !ok {
				formatOrder = append(formatOrder, format)
			}
			formatSizes[format] += len(data)
			entry.TotalSize += int64(len(data))
		}
		if len(reps) > 0 {
			entry.Items = append(entry.Items, Item{Representations: reps})
		}
	}
	if len(entry.Items) == 0 {
		return Entry{}, false
	}
	for _, format := range formatOrder {
		entry.Formats = append(entry.Formats, FormatInfo{Format: format, Size: formatSizes[format]})
	}

	paths := entry.filePaths()
	if len(paths) > 0 {
		entry.Kind = KindFiles
		entry.Files = make([]FileInfo, 0, len(paths))
		for _, path := range paths {
			info := FileInfo{Path: path, Name: filepath.Base(path), Size: -1}
			if stat, err := os.Stat(path); err == nil {
				info.Size = stat.Size()
			} else if os.IsNotExist(err) {
				info.Missing = true
			}
			entry.Files = append(entry.Files, info)
		}
	} else if pngData := entry.ImagePNG(); len(pngData) > 0 {
		entry.Kind = KindImage
		entry.ImageSize = int64(len(pngData))
		if config, err := png.DecodeConfig(bytes.NewReader(pngData)); err == nil {
			entry.ImageWidth, entry.ImageHeight = config.Width, config.Height
		}
	} else if entry.hasText() {
		entry.Kind = KindText
	} else {
		entry.Kind = KindOther
	}
	return entry, true
}

// hasText 报告快照里是否有可预览的文本格式。
func (entry Entry) hasText() bool {
	for _, item := range entry.Items {
		for _, rep := range item.Representations {
			if isTextFormat(rep.Format) {
				return true
			}
		}
	}
	return false
}

func isTextFormat(format transfer.Format) bool {
	return format == transfer.Text || format == transfer.HTML || format == transfer.Markdown ||
		strings.HasPrefix(string(format), "text/")
}

// filePaths 从文件列表或 URI 列表中解析本地路径。
func (entry Entry) filePaths() []string {
	var items []transfer.Item
	for _, item := range entry.Items {
		var reps []transfer.Representation
		for _, rep := range item.Representations {
			if rep.Format == transfer.FileList || rep.Format == transfer.URIList {
				reps = append(reps, transfer.Bytes(rep.Format, rep.Data))
			}
		}
		if len(reps) > 0 {
			items = append(items, transfer.NewItem(reps...))
		}
	}
	if len(items) == 0 {
		return nil
	}
	paths, err := transfer.New(items...).Files()
	if err != nil {
		return nil
	}
	return paths
}

// ImagePNG 返回快照中的 PNG 数据，没有时返回 nil。返回值是内部字节切片，
// 调用方只能读取，不能修改。
func (entry Entry) ImagePNG() []byte {
	for _, item := range entry.Items {
		for _, rep := range item.Representations {
			if rep.Format == transfer.PNG {
				return rep.Data
			}
		}
	}
	return nil
}

// Text 返回用于预览的文本：优先 text/plain，其次 Markdown，再退到 HTML。
func (entry Entry) Text() string {
	for _, preferred := range []transfer.Format{transfer.Text, transfer.Markdown, transfer.HTML} {
		var parts []string
		for _, item := range entry.Items {
			for _, rep := range item.Representations {
				if rep.Format == preferred {
					parts = append(parts, string(rep.Data))
				}
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	var parts []string
	for _, item := range entry.Items {
		for _, rep := range item.Representations {
			if strings.HasPrefix(string(rep.Format), "text/") {
				parts = append(parts, string(rep.Data))
			}
		}
	}
	return strings.Join(parts, "\n")
}

// Data 把条目重新组装成 MyGo 的剪贴板数据，保留所有 item 和格式。
func (entry Entry) Data() transfer.Data {
	items := make([]transfer.Item, 0, len(entry.Items))
	for _, item := range entry.Items {
		reps := make([]transfer.Representation, 0, len(item.Representations))
		for _, rep := range item.Representations {
			reps = append(reps, transfer.Bytes(rep.Format, rep.Data))
		}
		if len(reps) > 0 {
			items = append(items, transfer.NewItem(reps...))
		}
	}
	return transfer.New(items...)
}

// Matches 报告条目是否匹配查询：匹配文本正文、文件路径、文件名和格式名，
// 不区分大小写。
func (entry Entry) Matches(query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	for _, info := range entry.Formats {
		if strings.Contains(strings.ToLower(string(info.Format)), query) {
			return true
		}
	}
	for _, file := range entry.Files {
		if containsFold([]byte(file.Name), query) || containsFold([]byte(file.Path), query) {
			return true
		}
	}
	for _, item := range entry.Items {
		for _, rep := range item.Representations {
			if isTextFormat(rep.Format) && containsFold(rep.Data, query) {
				return true
			}
		}
	}
	return false
}

func containsFold(data []byte, query string) bool {
	return bytes.Contains(bytes.ToLower(data), []byte(query))
}

// Filter 按查询过滤条目，保持原有顺序（最新的在前）。
func Filter(entries []Entry, query string) []Entry {
	if strings.TrimSpace(query) == "" {
		return entries
	}
	filtered := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Matches(query) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// SameEntry 比较两个条目的剪贴板内容是否相同，用于忽略应用自己写回剪贴板
// 产生的变化通知。系统重新枚举格式时顺序可能变化，所以按格式多重集比较。
func SameEntry(a, b Entry) bool {
	ra := flattenRepresentations(a)
	rb := flattenRepresentations(b)
	if len(ra) != len(rb) {
		return false
	}
	used := make([]bool, len(rb))
	for _, x := range ra {
		matched := false
		for i, y := range rb {
			if used[i] || x.Format != y.Format || !bytes.Equal(x.Data, y.Data) {
				continue
			}
			used[i] = true
			matched = true
			break
		}
		if !matched {
			return false
		}
	}
	return true
}

func flattenRepresentations(entry Entry) []Representation {
	var reps []Representation
	for _, item := range entry.Items {
		reps = append(reps, item.Representations...)
	}
	return reps
}

const (
	// MaxHistoryEntries 是剪贴板历史保留的最大条目数。
	MaxHistoryEntries = 200
	// MaxHistoryBytes 是剪贴板历史保存的全部格式数据的总字节上限。
	MaxHistoryBytes = 32 << 20
)

// History 在内存中保存近期剪贴板条目；内部按发生顺序追加，Entries 返回时
// 倒序，让最新的条目排在最前面。超出条数或字节上限时丢弃最旧的条目，
// 单条超过字节上限的内容不保存。它不持久化。
type History struct {
	mu         sync.RWMutex
	next       uint64
	entries    []Entry
	totalBytes int64
	maxEntries int
	maxBytes   int64
}

// NewHistory 创建空的内存历史，使用默认容量上限。
func NewHistory() *History {
	return newHistory(MaxHistoryEntries, MaxHistoryBytes)
}

func newHistory(maxEntries int, maxBytes int64) *History {
	return &History{maxEntries: maxEntries, maxBytes: maxBytes}
}

// Add 转换并保存一个剪贴板快照，返回保存后的条目；快照不可读或超过单条
// 容量上限时返回 false。
func (history *History) Add(data transfer.Data, capturedAt time.Time) (Entry, bool) {
	entry, ok := FromData(data, capturedAt)
	if !ok {
		return Entry{}, false
	}
	return history.AddEntry(entry)
}

// AddEntry 把一个已转换的条目记录到历史并分配 ID。调用方可以在后台
// 转换快照，再在主线程调用它。超过容量上限时丢弃最旧的条目；单条内容
// 本身超过字节上限时不保存并返回 false。
func (history *History) AddEntry(entry Entry) (Entry, bool) {
	size := entryBytes(entry)
	if size > history.maxBytes {
		return Entry{}, false
	}
	history.mu.Lock()
	defer history.mu.Unlock()
	history.next++
	entry.ID = fmt.Sprintf("%d", history.next)
	history.entries = append(history.entries, entry)
	history.totalBytes += size
	for len(history.entries) > history.maxEntries || history.totalBytes > history.maxBytes {
		old := history.entries[0]
		history.totalBytes -= entryBytes(old)
		history.entries[0] = Entry{}
		history.entries = history.entries[1:]
	}
	return entry, true
}

// entryBytes 统计条目各格式的数据量及文件列表路径占用的字节数。
func entryBytes(entry Entry) int64 {
	var size int64
	for _, item := range entry.Items {
		for _, rep := range item.Representations {
			size += int64(len(rep.Data))
		}
	}
	for _, file := range entry.Files {
		size += int64(len(file.Path) + len(file.Name))
	}
	return size
}

// Entries 返回全部条目的副本，按时间倒序排列，最新的在最前面。
func (history *History) Entries() []Entry {
	history.mu.RLock()
	defer history.mu.RUnlock()
	entries := make([]Entry, len(history.entries))
	for i := range history.entries {
		entries[len(history.entries)-1-i] = history.entries[i]
	}
	return entries
}

// Delete 按 ID 删除历史条目，返回是否找到并删除。
func (history *History) Delete(id string) bool {
	history.mu.Lock()
	defer history.mu.Unlock()
	for i := range history.entries {
		if history.entries[i].ID == id {
			history.totalBytes -= entryBytes(history.entries[i])
			copy(history.entries[i:], history.entries[i+1:])
			last := len(history.entries) - 1
			history.entries[last] = Entry{}
			history.entries = history.entries[:last]
			return true
		}
	}
	return false
}

// Find 按 ID 查找条目。
func (history *History) Find(id string) (Entry, bool) {
	history.mu.RLock()
	defer history.mu.RUnlock()
	for _, entry := range history.entries {
		if entry.ID == id {
			return entry, true
		}
	}
	return Entry{}, false
}

// ReadCurrent 读取当前系统剪贴板的全部可读格式。完整读取失败时退回到
// 逐格式读取，跳过失败的格式，尽量保留其余内容。
func ReadCurrent() (transfer.Data, error) {
	data, err := mygo.Clipboard.Read()
	if len(data.Formats()) > 0 {
		return data, nil
	}
	formats := mygo.Clipboard.Formats()
	var reps []transfer.Representation
	var lastErr error
	for _, format := range formats {
		bytes, readErr := mygo.Clipboard.ReadFormat(format)
		if readErr != nil {
			lastErr = readErr
			continue
		}
		reps = append(reps, transfer.Bytes(format, bytes))
	}
	if len(reps) > 0 {
		return transfer.New(transfer.NewItem(reps...)), nil
	}
	if err != nil {
		return transfer.Data{}, err
	}
	if lastErr != nil {
		return transfer.Data{}, lastErr
	}
	return data, nil
}
