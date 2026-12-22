package files

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// FilterKind 是由搜索语法解析出的过滤条件类型。
type FilterKind string

const (
	// FilterExt 按扩展名过滤，例如 ext:pdf,docx。
	FilterExt FilterKind = "ext"
	// FilterIn 按目录前缀过滤，例如 in:downloads 或 in:D:\work。
	FilterIn FilterKind = "in"
	// FilterSize 按文件大小过滤，例如 size:>100mb 或 size:1kb..10mb。
	FilterSize FilterKind = "size"
	// FilterDate 按修改时间过滤，例如 date:today、date:week 或 date:2026-01-01..2026-02-01。
	FilterDate FilterKind = "date"
	// FilterDir 只保留文件夹（is:dir）。
	FilterDir FilterKind = "dir"
	// FilterFile 只保留文件（is:file）。
	FilterFile FilterKind = "file"
	// FilterExclude 排除名称或路径包含指定词的条目（-node_modules）。
	FilterExclude FilterKind = "exclude"
)

// Filter 是一条搜索过滤条件。Raw 是用户输入的原始语法，用于标记的
// 唯一标识；Value 是归一化后的值，供界面展示与命名。
type Filter struct {
	Kind  FilterKind
	Raw   string
	Value string
	// Days 在 date:Nd 时保存 N，界面据此展示“最近 N 天”。
	Days int

	exts    []string
	path    string
	sizeMin int64
	sizeMax int64
	after   time.Time
	before  time.Time
	needle  []byte
}

// Equal 报告两个条件是否相同；只比较原始语法，重新解析同一语法得到的
// 条件总是一致的。
func (filter Filter) Equal(other Filter) bool {
	return filter.Kind == other.Kind && filter.Raw == other.Raw && filter.Value == other.Value
}

// ParseFilterToken 尝试把输入框里的一个以空格分隔的词解析成过滤条件。
// 未识别的前缀或非法值返回 false，调用方按普通关键词处理。
func ParseFilterToken(token string) (Filter, bool) {
	if token == "" || strings.IndexFunc(token, unicode.IsSpace) >= 0 {
		return Filter{}, false
	}
	if strings.HasPrefix(token, "-") && len(token) > 1 {
		value := token[1:]
		if strings.TrimSpace(value) == "" {
			return Filter{}, false
		}
		return Filter{
			Kind:   FilterExclude,
			Raw:    token,
			Value:  value,
			needle: []byte(fold(value)),
		}, true
	}
	key, value, ok := strings.Cut(token, ":")
	if !ok || key == "" || value == "" {
		return Filter{}, false
	}
	switch strings.ToLower(key) {
	case "ext":
		return parseExtFilter(token, value)
	case "in":
		return parseInFilter(token, value)
	case "size":
		return parseSizeFilter(token, value)
	case "date":
		return parseDateFilter(token, value)
	case "is":
		return parseIsFilter(token, value)
	default:
		return Filter{}, false
	}
}

func parseExtFilter(token, value string) (Filter, bool) {
	parts := strings.Split(value, ",")
	exts := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(part), "."))
		if ext == "" || strings.ContainsAny(ext, `\/:*?"<>|`) ||
			strings.IndexFunc(ext, unicode.IsSpace) >= 0 {
			return Filter{}, false
		}
		if seen[ext] {
			continue
		}
		seen[ext] = true
		exts = append(exts, ext)
	}
	if len(exts) == 0 {
		return Filter{}, false
	}
	return Filter{
		Kind:  FilterExt,
		Raw:   token,
		Value: strings.Join(exts, ","),
		exts:  exts,
	}, true
}

func parseInFilter(token, value string) (Filter, bool) {
	path, ok := resolveFilterPath(value)
	if !ok {
		return Filter{}, false
	}
	return Filter{Kind: FilterIn, Raw: token, Value: value, path: path}, true
}

func parseSizeFilter(token, value string) (Filter, bool) {
	lower := strings.ToLower(value)
	filter := Filter{Kind: FilterSize, Raw: token, Value: value, sizeMin: -1, sizeMax: -1}
	if left, right, found := strings.Cut(lower, ".."); found {
		min, ok1 := parseSizeValue(left)
		max, ok2 := parseSizeValue(right)
		if !ok1 || !ok2 || min > max {
			return Filter{}, false
		}
		filter.sizeMin, filter.sizeMax = min, max
		return filter, true
	}
	switch {
	case strings.HasPrefix(lower, ">="):
		size, ok := parseSizeValue(lower[2:])
		if !ok {
			return Filter{}, false
		}
		filter.sizeMin = size
	case strings.HasPrefix(lower, "<="):
		size, ok := parseSizeValue(lower[2:])
		if !ok {
			return Filter{}, false
		}
		filter.sizeMax = size
	case strings.HasPrefix(lower, ">"):
		size, ok := parseSizeValue(lower[1:])
		if !ok || size == math.MaxInt64 {
			return Filter{}, false
		}
		filter.sizeMin = size + 1
	case strings.HasPrefix(lower, "<"):
		size, ok := parseSizeValue(lower[1:])
		if !ok || size == 0 {
			return Filter{}, false
		}
		filter.sizeMax = size - 1
	default:
		return Filter{}, false
	}
	return filter, true
}

func parseDateFilter(token, value string) (Filter, bool) {
	lower := strings.ToLower(value)
	now := time.Now()
	location := now.Location()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	filter := Filter{Kind: FilterDate, Raw: token, Value: lower}
	switch lower {
	case "today":
		filter.after = startOfToday
		filter.before = startOfToday.AddDate(0, 0, 1)
		return filter, true
	case "yesterday":
		filter.after = startOfToday.AddDate(0, 0, -1)
		filter.before = startOfToday
		return filter, true
	case "week":
		filter.after = now.Add(-7 * 24 * time.Hour)
		return filter, true
	case "month":
		filter.after = now.Add(-30 * 24 * time.Hour)
		return filter, true
	}
	if days, ok := strings.CutSuffix(lower, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil || n <= 0 {
			return Filter{}, false
		}
		filter.Days = n
		filter.after = now.Add(-time.Duration(n) * 24 * time.Hour)
		return filter, true
	}
	if startText, endText, found := strings.Cut(lower, ".."); found {
		start, err1 := time.ParseInLocation("2006-01-02", startText, location)
		end, err2 := time.ParseInLocation("2006-01-02", endText, location)
		if err1 != nil || err2 != nil || end.Before(start) {
			return Filter{}, false
		}
		filter.after = start
		filter.before = end.AddDate(0, 0, 1)
		return filter, true
	}
	day, err := time.ParseInLocation("2006-01-02", lower, location)
	if err != nil {
		return Filter{}, false
	}
	filter.after = day
	filter.before = day.AddDate(0, 0, 1)
	return filter, true
}

func parseIsFilter(token, value string) (Filter, bool) {
	switch strings.ToLower(value) {
	case "dir":
		return Filter{Kind: FilterDir, Raw: token, Value: "dir"}, true
	case "file":
		return Filter{Kind: FilterFile, Raw: token, Value: "file"}, true
	default:
		return Filter{}, false
	}
}

// parseSizeValue 解析大小值与单位（b/kb/mb/gb/tb，1024 进制）。
// unit 已由调用方转成小写。
func parseSizeValue(value string) (int64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	digits := 0
	for digits < len(value) {
		c := value[digits]
		if (c >= '0' && c <= '9') || c == '.' {
			digits++
			continue
		}
		break
	}
	if digits == 0 {
		return 0, false
	}
	number, err := strconv.ParseFloat(value[:digits], 64)
	if err != nil || number < 0 || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	var multiplier float64
	switch value[digits:] {
	case "", "b":
		multiplier = 1
	case "k", "kb":
		multiplier = 1 << 10
	case "m", "mb":
		multiplier = 1 << 20
	case "g", "gb":
		multiplier = 1 << 30
	case "t", "tb":
		multiplier = 1 << 40
	default:
		return 0, false
	}
	bytes := number * multiplier
	if bytes > math.MaxInt64 {
		return 0, false
	}
	return int64(bytes), true
}

var (
	userHomeOnce sync.Once
	userHomeDir  string
)

// folderAliases 返回常见目录别名对应的绝对路径。目录名使用 Windows
// 文件系统里的真实名称，界面上显示的是本地化名称。
func folderAliases() map[string]string {
	userHomeOnce.Do(func() {
		userHomeDir, _ = os.UserHomeDir()
	})
	if userHomeDir == "" {
		return nil
	}
	join := func(name string) string { return filepath.Join(userHomeDir, name) }
	return map[string]string{
		"desktop": join("Desktop"), "桌面": join("Desktop"),
		"downloads": join("Downloads"), "下载": join("Downloads"),
		"documents": join("Documents"), "文档": join("Documents"),
		"pictures": join("Pictures"), "图片": join("Pictures"),
		"music": join("Music"), "音乐": join("Music"),
		"videos": join("Videos"), "视频": join("Videos"),
	}
}

// resolveFilterPath 把 in: 的值解析成规范化的路径前缀：别名展开为
// 已知文件夹，其余必须是绝对 Windows 路径。
func resolveFilterPath(value string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(value))
	if key == "" {
		return "", false
	}
	if dir := folderAliases()[key]; dir != "" {
		return normalizeFilterPath(dir), true
	}
	if !isAbsoluteWindowsPath(value) {
		return "", false
	}
	return normalizeFilterPath(value), true
}

func isAbsoluteWindowsPath(value string) bool {
	if len(value) >= 2 && value[1] == ':' {
		letter := value[0]
		if !((letter >= 'a' && letter <= 'z') || (letter >= 'A' && letter <= 'Z')) {
			return false
		}
		return len(value) == 2 || value[2] == '\\' || value[2] == '/'
	}
	return strings.HasPrefix(value, `\\`) || strings.HasPrefix(value, "//")
}

// normalizeFilterPath 统一分隔符与大小写，并保证目录边界：末尾带一个
// 反斜杠，避免 in:D:\work 匹配 D:\workspace。
func normalizeFilterPath(value string) string {
	path := fold(strings.ReplaceAll(value, "/", `\`))
	for len(path) > 3 && strings.HasSuffix(path, `\`) {
		path = path[:len(path)-1]
	}
	if len(path) == 2 && path[1] == ':' {
		path += `\`
	}
	if len(path) > 0 && !strings.HasSuffix(path, `\`) {
		path += `\`
	}
	return path
}

// matchFiltersMeta 先按名称和元数据筛选，再为目标条目取完整路径验证
// in: 与排除路径（见 matchFiltersPath）。
func matchFiltersMeta(filters []Filter, name []byte, size int64, mtime time.Time, isDir bool) bool {
	for i := range filters {
		filter := &filters[i]
		switch filter.Kind {
		case FilterExt:
			if !matchExt(name, filter.exts) {
				return false
			}
		case FilterDir:
			if !isDir {
				return false
			}
		case FilterFile:
			if isDir {
				return false
			}
		case FilterSize:
			if isDir || size < 0 {
				return false
			}
			if filter.sizeMin >= 0 && size < filter.sizeMin {
				return false
			}
			if filter.sizeMax >= 0 && size > filter.sizeMax {
				return false
			}
		case FilterDate:
			if !filter.after.IsZero() && mtime.Before(filter.after) {
				return false
			}
			if !filter.before.IsZero() && !mtime.Before(filter.before) {
				return false
			}
		case FilterExclude:
			if containsFold(name, filter.needle) {
				return false
			}
		}
	}
	return true
}

// matchFiltersPath 验证需要完整路径的条件；调用前 matchFiltersMeta 必须
// 已通过。
func matchFiltersPath(filters []Filter, path string) bool {
	pathBytes := []byte(path)
	for i := range filters {
		filter := &filters[i]
		switch filter.Kind {
		case FilterIn:
			if !hasPathPrefixFold(path, filter.path) {
				return false
			}
		case FilterExclude:
			if containsFold(pathBytes, filter.needle) {
				return false
			}
		}
	}
	return true
}

// matchExt 判断名称是否以任一扩展名结尾（忽略 ASCII 大小写），扩展名
// 本身可以包含点（如 tar.gz）。
func matchExt(name []byte, exts []string) bool {
	for _, ext := range exts {
		if !hasExtFold(name, ext) {
			continue
		}
		return true
	}
	return false
}

func hasExtFold(name []byte, ext string) bool {
	if len(name) <= len(ext) {
		return false
	}
	start := len(name) - len(ext)
	if name[start-1] != '.' {
		return false
	}
	for i := range len(ext) {
		if foldByte(name[start+i]) != ext[i] {
			return false
		}
	}
	return true
}

func hasPathPrefixFold(path, prefix string) bool {
	if prefix == "" || len(path) < len(prefix) {
		return false
	}
	for i := range len(prefix) {
		if foldByte(path[i]) != prefix[i] {
			return false
		}
	}
	return true
}
