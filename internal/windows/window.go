// Package windows 枚举当前桌面的顶层窗口，并按标题或进程名匹配、激活。
package windows

import "strings"

// Window 是一个可切换的顶层窗口；列表顺序与系统 Z 顺序一致（最上层在前）。
type Window struct {
	Handle    uintptr
	Title     string
	Process   string
	ProcessID uint32
}

// Match 返回匹配查询的窗口。空查询保持原有 Z 顺序；否则按匹配层级排序：
// 标题或进程名完全相等、前缀匹配、包含匹配，同层级内保持 Z 顺序。
func Match(list []Window, query string) []Window {
	if len(list) == 0 {
		return nil
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return list
	}
	var tiers [3][]Window
	for _, window := range list {
		if tier := matchTier(window, query); tier >= 0 {
			tiers[tier] = append(tiers[tier], window)
		}
	}
	matched := make([]Window, 0, len(tiers[0])+len(tiers[1])+len(tiers[2]))
	for i := range tiers {
		matched = append(matched, tiers[i]...)
	}
	if len(matched) == 0 {
		return nil
	}
	return matched
}

func matchTier(window Window, query string) int {
	title := strings.ToLower(window.Title)
	process := strings.ToLower(window.Process)
	base := strings.TrimSuffix(process, ".exe")
	switch {
	case title == query || process == query || base == query:
		return 0
	case strings.HasPrefix(title, query) ||
		strings.HasPrefix(process, query) ||
		strings.HasPrefix(base, query):
		return 1
	case strings.Contains(title, query) ||
		strings.Contains(process, query):
		return 2
	default:
		return -1
	}
}
