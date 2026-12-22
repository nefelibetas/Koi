package files

import (
	"hash/fnv"
	"io"
	"sort"
	"strings"
)

// FlagDirectory 是 RawEntry.Flags 和 Entry.EntryFlags 中的目录标志，
// 与 native ntfs.Entry.Flags bit 0 保持一致。
const FlagDirectory uint16 = 1

// IgnoreRule 是一条可选的目录忽略规则：Path 是目录名（匹配时忽略大小写，
// 任意层级生效），Enabled 表示用户是否勾选启用。
type IgnoreRule struct {
	Path    string `json:"path"`
	Enabled bool   `json:"enabled"`
}

// ntfsSystemIgnorePaths 是 NTFS 元数据与 Windows 更新残留目录，作为可选
// 忽略项内置在设置页中，默认不启用，由用户自行勾选。
var ntfsSystemIgnorePaths = []string{
	"$Extend",
	"$Recycle.Bin",
	"$WinREAgent",
	"$Windows.~BT",
	"$Windows.~WS",
}

// defaultIgnorePaths 是内置的可选忽略目录清单，顺序固定，设置页按此顺序
// 展示；默认全部不启用。
var defaultIgnorePaths = append([]string{
	"Windows",
	"Program Files",
	"Program Files (x86)",
	"ProgramData",
	"AppData",
	"System Volume Information",
	"Recovery",
	"PerfLogs",
	"MSOCache",
	"Config.Msi",
	"Documents and Settings",
	".git",
	".venv",
	"venv",
	"__pycache__",
	"node_modules",
	"target",
	"OneDriveTemp",
}, ntfsSystemIgnorePaths...)

// IgnoreRulesVersion 是内置忽略规则清单的版本；新增内置项时递增，旧设置
// 加载时把缺少的新增项并入一次。
const IgnoreRulesVersion = 1

// DefaultIgnoreRules 返回内置的可选忽略目录清单，每项默认未启用。
func DefaultIgnoreRules() []IgnoreRule {
	rules := make([]IgnoreRule, len(defaultIgnorePaths))
	for i, path := range defaultIgnorePaths {
		rules[i] = IgnoreRule{Path: path}
	}
	return rules
}

// MergeDefaultIgnoreRules 把旧版本设置里缺少的新增内置忽略项并入规则列表；
// 已有同名项（含用户手动添加的）和旧版本已有的条目保持不变。
func MergeDefaultIgnoreRules(rules []IgnoreRule, version int) []IgnoreRule {
	if version >= IgnoreRulesVersion {
		return rules
	}
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		key := strings.ToLower(strings.TrimSpace(rule.Path))
		if key != "" {
			seen[key] = struct{}{}
		}
	}
	merged := append([]IgnoreRule(nil), rules...)
	for _, path := range ntfsSystemIgnorePaths {
		if _, exists := seen[strings.ToLower(path)]; exists {
			continue
		}
		merged = append(merged, IgnoreRule{Path: path})
	}
	return merged
}

// FilterOptions 是实际生效的可选目录忽略规则集合。IgnorePaths 是启用的
// 目录名（忽略大小写，任意层级匹配）；零值表示不启用任何可选规则。
type FilterOptions struct {
	IgnorePaths []string
}

// FilterOptionsFromRules 把设置页的规则列表转换成实际过滤选项，只收集
// 已启用的目录名并做去重、小写归一和排序。
func FilterOptionsFromRules(rules []IgnoreRule) FilterOptions {
	paths := make([]string, 0, len(rules))
	for _, rule := range rules {
		if rule.Enabled {
			paths = append(paths, rule.Path)
		}
	}
	return FilterOptions{IgnorePaths: normalizeIgnorePaths(paths)}
}

func normalizeIgnorePaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		lower := strings.ToLower(strings.TrimSpace(path))
		if lower == "" {
			continue
		}
		if _, ok := seen[lower]; ok {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, lower)
	}
	sort.Strings(out)
	return out
}

func filterOptionsEqual(a, b FilterOptions) bool {
	na := normalizeIgnorePaths(a.IgnorePaths)
	nb := normalizeIgnorePaths(b.IgnorePaths)
	if len(na) != len(nb) {
		return false
	}
	for i := range na {
		if na[i] != nb[i] {
			return false
		}
	}
	return true
}

// signature 返回过滤规则集合的稳定摘要，用于数据库兼容性检查。
func (options FilterOptions) signature() uint64 {
	h := fnv.New64a()
	for _, path := range normalizeIgnorePaths(options.IgnorePaths) {
		_, _ = io.WriteString(h, path)
		_, _ = io.WriteString(h, "\x00")
	}
	return h.Sum64()
}

// excludedDirName 报告目录名按当前选项是否应被排除（忽略大小写）。
func (options FilterOptions) excludedDirName(name string) bool {
	for _, path := range options.IgnorePaths {
		if strings.EqualFold(strings.TrimSpace(path), name) {
			return true
		}
	}
	return false
}

// FilterExcluded 删除被排除目录及其全部后代条目。
// 目录关系通过 MFT 记录号连接；父目录不在列表中的条目按顶层处理。
func FilterExcluded(raw []RawEntry, options FilterOptions) []RawEntry {
	filtered, _ := FilterExcludedCount(raw, options)
	return filtered
}

// FilterExcludedCount 删除被排除目录及其全部后代条目，并返回被排除的
// 条目数量，供设置页诊断展示忽略规则命中情况。
func FilterExcludedCount(raw []RawEntry, options FilterOptions) ([]RawEntry, int) {
	if len(raw) == 0 {
		return raw, 0
	}
	dirIndex := make(map[uint32]int, len(raw)/8)
	for i := range raw {
		if raw[i].Flags&FlagDirectory != 0 {
			dirIndex[raw[i].Record] = i
		}
	}
	memo := make(map[uint32]bool, len(dirIndex))
	visiting := make(map[uint32]bool, 32)
	var excludedDir func(record uint32) bool
	excludedDir = func(record uint32) bool {
		if record == RootRecord {
			return false
		}
		if excluded, ok := memo[record]; ok {
			return excluded
		}
		if visiting[record] {
			return false
		}
		idx, ok := dirIndex[record]
		if !ok {
			return false
		}
		visiting[record] = true
		excluded := options.excludedDirName(raw[idx].Name) || excludedDir(raw[idx].Parent)
		delete(visiting, record)
		memo[record] = excluded
		return excluded
	}

	filtered := make([]RawEntry, 0, len(raw))
	for i := range raw {
		entry := raw[i]
		if entry.Flags&FlagDirectory != 0 {
			if excludedDir(entry.Record) {
				continue
			}
		} else if excludedDir(entry.Parent) {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered, len(raw) - len(filtered)
}
