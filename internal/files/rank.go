package files

import (
	"bytes"
	"cmp"
	"slices"
	"sort"
	"strings"
)

// RankedPath 是常用文件的路径与热度分数。Path 应来自使用记录（文件路径
// 已按 ASCII 小写归一化），Score 越大越靠前。
type RankedPath struct {
	Path  string
	Score int64
}

// rankedMergeItem 是合并热度排序时的一项：保留匹配层级、分数和在原结果
// 里的顺序，保证同层级内按热度降序、同分保持原有顺序。
type rankedMergeItem struct {
	result Result
	tier   int
	score  int64
	order  int
}

// mergeRankedLocked 把普通搜索结果与热度候选合并。匹配层级（前缀 0、
// 包含 1；空查询视为同一层级）优先，同层级内热度高的在前，没有热度的
// 保持原有顺序。ranked 中的常用文件即使不在普通结果的前 limit 条里，
// 只要路径仍存在并满足查询和过滤条件就会补入。调用方必须持有读锁。
func (catalog *Catalog) mergeRankedLocked(query string, filters []Filter, limit int, normal []Result, normalHasMore bool, ranked []RankedPath) ([]Result, bool) {
	queryFold := []byte(fold(strings.TrimSpace(query)))
	normalSet := make(map[string]struct{}, len(normal))
	normalKeys := make([]string, len(normal))
	for i := range normal {
		key := fold(strings.ReplaceAll(normal[i].Path, "/", `\`))
		normalKeys[i] = key
		normalSet[key] = struct{}{}
	}

	scoreByPath := make(map[string]int64, len(normal))
	extra := make([]rankedMergeItem, 0, min(len(ranked), 32))
	for _, candidate := range ranked {
		if candidate.Score <= 0 {
			continue
		}
		foldedPath := fold(strings.ReplaceAll(strings.TrimSpace(candidate.Path), "/", `\`))
		if foldedPath == "" {
			continue
		}
		if _, ok := normalSet[foldedPath]; ok {
			if candidate.Score > scoreByPath[foldedPath] {
				scoreByPath[foldedPath] = candidate.Score
			}
			continue
		}
		result, tier, ok := catalog.findRankedResultLocked(foldedPath, queryFold, filters)
		if !ok {
			continue
		}
		extra = append(extra, rankedMergeItem{result: result, tier: tier, score: candidate.Score})
	}
	if len(scoreByPath) == 0 && len(extra) == 0 {
		// 没有任何常用项参与本次结果，保持原来的顺序原样返回。
		return normal, normalHasMore
	}

	items := make([]rankedMergeItem, 0, len(normal)+len(extra))
	for i := range normal {
		tier := searchRankTier(normal[i].Name, queryFold)
		if tier < 0 {
			// 正常结果必然匹配查询；万一索引口径不同，按包含层级处理，
			// 至少不会把该结果放到前缀结果前面。
			tier = 1
		}
		items = append(items, rankedMergeItem{
			result: normal[i],
			tier:   tier,
			score:  scoreByPath[normalKeys[i]],
			order:  i,
		})
	}
	for i := range extra {
		extra[i].order = len(normal) + i
		items = append(items, extra[i])
	}
	slices.SortStableFunc(items, func(a, b rankedMergeItem) int {
		if c := cmp.Compare(a.tier, b.tier); c != 0 {
			return c
		}
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		return cmp.Compare(a.order, b.order)
	})
	hasMore := normalHasMore
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
	}
	results := make([]Result, len(items))
	for i := range items {
		results[i] = items[i].result
	}
	return results, hasMore
}

// searchRankTier 返回名称相对查询的匹配层级：前缀 0、包含 1、不匹配 -1。
// 空查询不区分层级，统一按 0 处理。
func searchRankTier(name string, queryFold []byte) int {
	if len(queryFold) == 0 {
		return 0
	}
	folded := []byte(fold(name))
	if bytes.HasPrefix(folded, queryFold) {
		return 0
	}
	if bytes.Contains(folded, queryFold) {
		return 1
	}
	return -1
}

// findRankedResultLocked 按完整路径反查索引中的当前条目。先按文件名在
// 名称池里定位候选，再用直接父目录名预筛，最后核对完整路径，避免为每条
// 使用记录重建所有同名条目的路径。调用方必须持有读锁。
func (catalog *Catalog) findRankedResultLocked(foldedPath string, queryFold []byte, filters []Filter) (Result, int, bool) {
	volume, parts, ok := catalog.matchRankedVolumeLocked(foldedPath)
	if !ok {
		return Result{}, 0, false
	}
	name := parts[len(parts)-1]
	parentName := ""
	if len(parts) > 1 {
		parentName = parts[len(parts)-2]
	}
	check := func(result Result, ok bool) (Result, int, bool) {
		if !ok || fold(strings.ReplaceAll(result.Path, "/", `\`)) != foldedPath {
			return Result{}, 0, false
		}
		tier := searchRankTier(result.Name, queryFold)
		if tier < 0 {
			return Result{}, 0, false
		}
		return result, tier, true
	}
	if volume.base != nil {
		start, end := volume.base.nameRange([]byte(name))
		for k := start; k < end; k++ {
			first, last := volume.base.nameRefs(k)
			for ref := first; ref < last; ref++ {
				if _, deleted := volume.deleted[ref]; deleted {
					continue
				}
				entry, ok := volume.base.EntryAt(ref)
				if !ok || !rankedParentMatches(volume, entry.ParentRecord(), len(parts), parentName) {
					continue
				}
				if result, tier, found := check(volume.filteredBaseResult(ref, filters)); found {
					return result, tier, true
				}
			}
		}
	}
	if volume.deltaIndex != nil {
		start, end := volume.deltaIndex.nameRange([]byte(name))
		for k := start; k < end; k++ {
			first, last := volume.deltaIndex.nameRefs(k)
			for ref := first; ref < last; ref++ {
				entry, ok := volume.deltaIndex.EntryAt(ref)
				if !ok || !rankedParentMatches(volume, entry.ParentRecord(), len(parts), parentName) {
					continue
				}
				if result, tier, found := check(volume.filteredDeltaResult(ref, filters)); found {
					return result, tier, true
				}
			}
		}
	}
	return Result{}, 0, false
}

// rankedParentMatches 用父目录名快速排除同名文件的无关路径：根目录文件
// 的父记录必须是 RootRecord，更深的路径要求父记录是目录且名称与路径里
// 的父目录段一致。
func rankedParentMatches(volume *volumeState, parent uint32, depth int, parentName string) bool {
	if depth == 1 {
		return parent == RootRecord
	}
	if parent == RootRecord {
		return false
	}
	raw, ok := volume.lookupRecord(parent)
	if !ok || raw.Flags&FlagDirectory == 0 {
		return false
	}
	return fold(raw.Name) == parentName
}

// matchRankedVolumeLocked 找出路径所属的卷（根前缀最长者优先），并返回
// 去掉卷根后的路径分段（均已 fold）。
func (catalog *Catalog) matchRankedVolumeLocked(foldedPath string) (*volumeState, []string, bool) {
	var (
		volume *volumeState
		best   int
	)
	for _, candidate := range catalog.volumes {
		if candidate.base == nil {
			continue
		}
		root := fold(strings.ReplaceAll(candidate.root, "/", `\`))
		if !strings.HasSuffix(root, `\`) {
			root += `\`
		}
		if len(root) > best && strings.HasPrefix(foldedPath, root) {
			volume = candidate
			best = len(root)
		}
	}
	if volume == nil {
		return nil, nil, false
	}
	rel := foldedPath[best:]
	if rel == "" {
		return nil, nil, false
	}
	parts := strings.Split(rel, `\`)
	for i := range parts {
		if parts[i] == "" {
			return nil, nil, false
		}
	}
	return volume, parts, true
}

// nameRange 返回名称池里忽略 ASCII 大小写后与 foldedName 完全相等的连续
// 名称区间 [start, end)。
func (index *Index) nameRange(foldedName []byte) (int, int) {
	if index == nil || len(index.names) == 0 || len(foldedName) == 0 {
		return 0, 0
	}
	lower := sort.Search(len(index.names), func(k int) bool {
		return index.compareNameQuery(k, foldedName) >= 0
	})
	end := lower
	for end < len(index.names) && index.compareNameQuery(end, foldedName) == 0 {
		end++
	}
	return lower, end
}

// nameRefs 返回某个名称对应的 Entry 引用区间 [first, last)。
func (index *Index) nameRefs(nameID int) (Ref, Ref) {
	first := index.names[nameID].Start & startMask
	last := uint32(len(index.entries))
	if nameID+1 < len(index.names) {
		last = index.names[nameID+1].Start & startMask
	}
	return Ref(first), Ref(last)
}
