package app

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"koi/internal/files"
	"koi/internal/launcher"
)

// usageFile 是使用记录文件的路径，与 settings.json、bookmarks.json 同目录。
func usageFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Koi", "usage.json")
}

// recordUsage 记录一次成功打开，用于应用与文件结果的同匹配质量内排序。
func (l *Launcher) recordUsage(id launcher.ItemId) {
	if l.Usage != nil && id != "" {
		l.Usage.Record(string(id))
	}
}

// recordItemUsage 只为搜索结果类型的条目（应用与文件）记录热度，主页
// 书签和系统动作不参与排序。
func (l *Launcher) recordItemUsage(id launcher.ItemId) {
	raw := string(id)
	if strings.HasPrefix(raw, "app:") || strings.HasPrefix(raw, "file:") {
		l.recordUsage(id)
	}
}

// FlushUsage 把尚未写盘的使用记录立即保存，供退出流程调用。
func (l *Launcher) FlushUsage() {
	if l.Usage != nil {
		l.Usage.Flush()
	}
}

// usageRanks 把使用记录整理成应用分数表和按分数降序的文件热度列表，供
// 搜索排序使用。复用 Launcher 上的临时容器减少每次按键的分配；返回的
// 闭包和切片只在本次搜索调用中有效。
func (l *Launcher) usageRanks(now time.Time) (func(launcher.ItemId) int64, []files.RankedPath) {
	if l.Usage == nil {
		return nil, nil
	}
	if l.usageAppRanks == nil {
		l.usageAppRanks = make(map[launcher.ItemId]int64)
	}
	clear(l.usageAppRanks)
	l.usageFileRanks = l.usageFileRanks[:0]
	l.Usage.Scores(now, func(id string, score int64) {
		switch {
		case strings.HasPrefix(id, "app:"):
			l.usageAppRanks[launcher.ItemId(id)] = score
		case strings.HasPrefix(id, "file:"):
			l.usageFileRanks = append(l.usageFileRanks, files.RankedPath{
				Path:  strings.TrimPrefix(id, "file:"),
				Score: score,
			})
		}
	})
	slices.SortStableFunc(l.usageFileRanks, func(a, b files.RankedPath) int {
		return cmp.Compare(b.Score, a.Score)
	})
	var appRank func(launcher.ItemId) int64
	if len(l.usageAppRanks) > 0 {
		appRank = func(id launcher.ItemId) int64 {
			return l.usageAppRanks[id]
		}
	}
	return appRank, l.usageFileRanks
}
