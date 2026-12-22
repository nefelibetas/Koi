package files

import (
	"sort"
	"strings"
)

// RootRecord 是 NTFS 根目录的 MFT 记录号。
const RootRecord uint32 = 5

// SearchLimit 返回最多 limit 个匹配引用，顺序与前缀优先、名称排序一致。
// 找到足够结果后停止扫描；limit <= 0 返回 nil。
func (index *Index) SearchLimit(query string, limit int) []Ref {
	if index == nil || len(index.entries) == 0 || limit <= 0 {
		return nil
	}
	q := []byte(fold(strings.TrimSpace(query)))
	if len(q) == 0 {
		return nil
	}
	lower := sort.Search(len(index.names), func(k int) bool {
		return index.compareNameQuery(k, q) >= 0
	})
	refs := make([]Ref, 0, min(limit, 64))
	prefixEnd := lower
	for prefixEnd < len(index.names) && index.hasPrefix(prefixEnd, q) {
		refs = index.appendEntries(refs, prefixEnd)
		prefixEnd++
		if len(refs) >= limit {
			return refs[:limit]
		}
	}
	for k := 0; k < len(index.names) && len(refs) < limit; k++ {
		if k >= lower && k < prefixEnd {
			continue
		}
		if index.contains(k, q) {
			refs = index.appendEntries(refs, k)
		}
	}
	if len(refs) > limit {
		refs = refs[:limit]
	}
	return refs
}

// SearchEach 按名称前缀优先、包含其次的顺序对每个匹配引用调用 fn；
// fn 返回 false 时停止。query 为空时按索引里的名称顺序遍历全部条目。
func (index *Index) SearchEach(query string, fn func(Ref) bool) {
	if index == nil || len(index.entries) == 0 || fn == nil {
		return
	}
	q := []byte(fold(strings.TrimSpace(query)))
	if len(q) == 0 {
		for ref := range len(index.entries) {
			if !fn(Ref(ref)) {
				return
			}
		}
		return
	}
	lower := sort.Search(len(index.names), func(k int) bool {
		return index.compareNameQuery(k, q) >= 0
	})
	prefixEnd := lower
	for prefixEnd < len(index.names) && index.hasPrefix(prefixEnd, q) {
		prefixEnd++
	}
	for k := lower; k < prefixEnd; k++ {
		if !index.eachEntry(k, fn) {
			return
		}
	}
	for k := 0; k < len(index.names); k++ {
		if k >= lower && k < prefixEnd {
			continue
		}
		if index.contains(k, q) {
			if !index.eachEntry(k, fn) {
				return
			}
		}
	}
}

// eachEntry 按名称分组顺序对 nameID 下的全部引用调用 fn；fn 返回 false 时停止。
func (index *Index) eachEntry(nameID int, fn func(Ref) bool) bool {
	start := index.names[nameID].Start & startMask
	end := uint32(len(index.entries))
	if nameID+1 < len(index.names) {
		end = index.names[nameID+1].Start & startMask
	}
	for i := start; i < end; i++ {
		if !fn(Ref(i)) {
			return false
		}
	}
	return true
}

// PathOf 返回引用对应的完整路径。root 是卷挂载点，例如 `C:\`。
// 父目录缺失或链过深时返回 false。
func (index *Index) PathOf(ref Ref, root string) (string, bool) {
	if index == nil {
		return "", false
	}
	entry, ok := index.EntryAt(ref)
	if !ok {
		return "", false
	}
	parts := make([]string, 0, 8)
	current := entry
	for depth := 0; depth < 256; depth++ {
		name := index.NameBytes(current.NameID)
		if len(name) == 0 {
			return "", false
		}
		parts = append(parts, string(name))
		parent := current.ParentRecord()
		if parent == RootRecord {
			var builder strings.Builder
			prefix := strings.TrimRight(root, `\/`)
			builder.Grow(len(prefix) + len(parts)*8)
			if prefix != "" {
				builder.WriteString(prefix)
			}
			for i := len(parts) - 1; i >= 0; i-- {
				builder.WriteByte('\\')
				builder.WriteString(parts[i])
			}
			return builder.String(), true
		}
		parentRef, ok := index.SlotForRecord(parent)
		if !ok {
			return "", false
		}
		parentEntry, ok := index.EntryAt(parentRef)
		if !ok {
			return "", false
		}
		current = parentEntry
	}
	return "", false
}
