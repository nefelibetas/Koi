package files

import (
	"context"
	"errors"
	"iter"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"koi/internal/modules/ntfs"

	"github.com/egoist/mygo/ui"
)

const (
	// PageSize 是文件搜索每次加载的条目数。
	PageSize = 300
	// MaxResults 保留为第一次搜索的默认上限。
	MaxResults = PageSize
	// ErrorAccessDenied 表示读取 MFT 需要管理员权限。
	ErrorAccessDenied = "access_denied"
	// ErrorFailed 表示卷枚举或扫描失败。
	ErrorFailed = "failed"
)

const (
	journalPollInterval = time.Second
	// maxDeltaChanges 超过后触发一次全量重建，避免 USN 覆盖层无限增长。
	maxDeltaChanges = 50_000
)

type scanner interface {
	Volumes() ([]ntfs.Volume, error)
	Scan(ctx context.Context, volumeID string) iter.Seq2[[]ntfs.Entry, error]
	Journal(volumeID string) (ntfs.Journal, error)
	Changes(ctx context.Context, volumeID string, since int64) (ntfs.UsnBatch, error)
}

// volumeState 是单个卷的基础索引和 USN 增量覆盖层。
type volumeState struct {
	id   string
	root string
	base *Index
	// delta 保存 USN 增量后的当前链接；同一记录号可对应多个硬链接条目。
	delta map[uint32][]RawEntry

	// deleted 标记基础索引中已被修改/删除的记录对应的引用。
	deleted    map[Ref]struct{}
	deltaIndex *Index

	journalID     int64
	checkpoint    int64
	journalActive bool
	// excluded 是扫描该卷时因启用忽略规则而排除的条目数。
	excluded int
	// filter 是该卷索引使用的目录排除规则，USN 增量也按它过滤。
	filter FilterOptions
}

// Result 是文件搜索的一条结果。
type Result struct {
	Name   string
	Path   string
	Size   int64
	MTime  time.Time
	IsDir  bool
	Ref    Ref
	Volume string
}

// Catalog 异步扫描 NTFS 卷，并在运行期间用 USN Journal 维护增量。
type Catalog struct {
	// Loading 表示正在枚举卷和读取 MFT。
	Loading *ui.Signal[bool]
	// Error 是 ErrorAccessDenied、ErrorFailed 或空字符串。
	Error *ui.Signal[string]
	// Version 在索引发布、USN 更新或失败后递增，驱动搜索结果重建。
	Version *ui.Signal[int]

	post      func(func())
	scanner   scanner
	volumes   []*volumeState
	watchOnce sync.Once
	mu        sync.RWMutex

	// databasePath 是文件索引缓存的位置；空字符串表示不读写数据库。
	databasePath string
	// dirty 表示当前内存状态还没有写入数据库。
	dirty bool
	// generation 在索引内容或 checkpoint 变化时递增，避免保存期间的新改动
	// 被误标为已落盘。
	generation uint64
	// filter 是当前可选的目录排除规则；改变后需要重新扫描索引。
	filter FilterOptions
}

// NewCatalog 创建文件目录。post 必须把函数投递回主线程。options 是可选
// 的目录排除规则，省略时不启用可选排除规则。
func NewCatalog(post func(func()), options ...FilterOptions) *Catalog {
	if post == nil {
		post = func(fn func()) { fn() }
	}
	var filter FilterOptions
	if len(options) > 0 {
		filter = FilterOptions{IgnorePaths: normalizeIgnorePaths(options[0].IgnorePaths)}
	}
	return &Catalog{
		Loading:      ui.NewSignal(false),
		Error:        ui.NewSignal(""),
		Version:      ui.NewSignal(0),
		post:         post,
		databasePath: defaultDatabasePath(),
		filter:       filter,
	}
}

// ApplyFilterOptions 更新目录排除规则并重新加载索引。规则没变时什么也
// 不做；正在加载时，本次结果会被丢弃，完成后自动按新规则重新加载。
func (catalog *Catalog) ApplyFilterOptions(options FilterOptions) {
	normalized := FilterOptions{IgnorePaths: normalizeIgnorePaths(options.IgnorePaths)}
	catalog.mu.Lock()
	if filterOptionsEqual(catalog.filter, normalized) {
		catalog.mu.Unlock()
		return
	}
	catalog.filter = normalized
	catalog.volumes = nil
	catalog.dirty = true
	catalog.generation++
	catalog.mu.Unlock()
	catalog.Load()
}

// Load 异步枚举所有 NTFS 卷、扫描 MFT 并构建索引；数据库缓存有效时优先
// 使用缓存并用 USN Journal 补差。
func (catalog *Catalog) Load() {
	catalog.load(false)
}

// Rebuild 丢弃数据库缓存，强制从 MFT 重新扫描所有卷并重建索引。正在
// 加载时忽略本次调用。
func (catalog *Catalog) Rebuild() {
	catalog.load(true)
}

func (catalog *Catalog) load(force bool) {
	if catalog.Loading.Peek() {
		return
	}
	catalog.Loading.Set(true)
	catalog.Error.Set("")
	catalog.mu.RLock()
	options := catalog.filter
	catalog.mu.RUnlock()
	go func() {
		var (
			built []*volumeState
			dirty bool
			err   error
		)
		if force {
			built, err = catalog.rebuildAll(options)
			dirty = err == nil
		} else {
			built, dirty, err = catalog.loadAll(options)
		}
		key := ""
		if err != nil {
			log.Print("load file index: ", err)
			key = ErrorFailed
			if errors.Is(err, ntfs.ErrAccessDenied) {
				key = ErrorAccessDenied
			}
		}
		catalog.post(func() {
			catalog.mu.Lock()
			stale := !filterOptionsEqual(catalog.filter, options)
			if err == nil && !stale {
				catalog.volumes = built
				catalog.dirty = dirty
				catalog.generation++
			}
			catalog.mu.Unlock()
			if stale {
				catalog.Loading.Set(false)
				catalog.Load()
				return
			}
			if err == nil {
				catalog.Version.Set(catalog.Version.Peek() + 1)
				catalog.watchOnce.Do(func() { go catalog.watch() })
			}
			catalog.Error.Set(key)
			// 收尾放在后台：重建结果落盘、等待 Go 运行时把全量扫描和旧索引
			// 占用的堆内存归还给系统之后再清除 Loading。这样指示器结束时
			// 内存已经基本回落，不会出现“占用很高但没有正在索引”的状态。
			catalog.finishLoad(dirty && err == nil, options)
		})
	}()
}

// finishLoad 是 load 的后台收尾：手动重建时先写数据库，再显式 GC 并把
// 空闲堆还给操作系统，最后回到主线程清除 Loading。若期间过滤规则变化，
// 清除 Loading 后重新加载。
func (catalog *Catalog) finishLoad(save bool, options FilterOptions) {
	go func() {
		if save {
			if saveErr := catalog.Save(); saveErr != nil {
				log.Printf("save rebuilt file index: %v", saveErr)
			}
		}
		runtime.GC()
		debug.FreeOSMemory()
		catalog.post(func() {
			catalog.mu.RLock()
			stale := !filterOptionsEqual(catalog.filter, options)
			catalog.mu.RUnlock()
			catalog.Loading.Set(false)
			if stale {
				catalog.Load()
			}
		})
	}()
}

func (catalog *Catalog) ensureScanner() (scanner, error) {
	catalog.mu.Lock()
	defer catalog.mu.Unlock()
	if catalog.scanner != nil {
		return catalog.scanner, nil
	}
	source, err := ntfs.NewScanner()
	if err != nil {
		return nil, err
	}
	catalog.scanner = source
	return source, nil
}

func (catalog *Catalog) scanAll() ([]*volumeState, error) {
	source, err := catalog.ensureScanner()
	if err != nil {
		return nil, err
	}
	volumes, err := source.Volumes()
	if err != nil {
		return nil, err
	}
	catalog.mu.RLock()
	options := catalog.filter
	catalog.mu.RUnlock()
	built := make([]*volumeState, 0, len(volumes))
	for _, volume := range volumes {
		if volume.MountPoint == "" {
			continue
		}
		state, err := scanVolumeState(source, volume, options)
		if err != nil {
			return nil, err
		}
		built = append(built, state)
	}
	return built, nil
}

// rebuildAll 忽略数据库缓存，对所有卷做一次全量 MFT 扫描。
func (catalog *Catalog) rebuildAll(options FilterOptions) ([]*volumeState, error) {
	source, err := catalog.ensureScanner()
	if err != nil {
		return nil, err
	}
	volumes, err := source.Volumes()
	if err != nil {
		return nil, err
	}
	built := make([]*volumeState, 0, len(volumes))
	for _, volume := range volumes {
		if volume.MountPoint == "" {
			continue
		}
		state, err := scanVolumeState(source, volume, options)
		if err != nil {
			return nil, err
		}
		built = append(built, state)
	}
	return built, nil
}

// scanVolumeState 对单个卷做一次全量 MFT 扫描，并在扫描前记录 USN checkpoint。
func scanVolumeState(source scanner, volume ntfs.Volume, options FilterOptions) (*volumeState, error) {
	// 在扫描 MFT 前记录 checkpoint，扫描期间发生的变更由 USN 回放补上。
	journal, journalErr := source.Journal(volume.ID)
	journalActive := journalErr == nil
	if journalErr != nil && !errors.Is(journalErr, ntfs.ErrJournalNotActive) {
		log.Printf("file journal %s: %v", volume.ID, journalErr)
	}
	raw, err := scanVolume(source, volume.ID)
	if err != nil {
		return nil, err
	}
	raw, excluded := FilterExcludedCount(raw, options)
	state := &volumeState{
		id:            volume.ID,
		root:          volume.MountPoint,
		base:          Build(raw),
		journalActive: journalActive,
		excluded:      excluded,
		filter:        options,
	}
	if journalActive {
		state.journalID = journal.JournalID
		state.checkpoint = journal.NextUSN
	}
	return state, nil
}

// loadAll 优先读取数据库缓存并用 USN 补上退出后的变化；缓存不存在、
// 损坏或无法补差时回退到全量扫描。返回值 dirty 表示内存状态还没有
// 写入数据库。
func (catalog *Catalog) loadAll(options FilterOptions) ([]*volumeState, bool, error) {
	source, err := catalog.ensureScanner()
	if err != nil {
		return nil, false, err
	}
	volumes, err := source.Volumes()
	if err != nil {
		return nil, false, err
	}
	saved := make(map[string]*volumeState)
	if catalog.databasePath != "" && databaseExists(catalog.databasePath) {
		states, err := readDatabase(catalog.databasePath, options)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errFilterMismatch) {
				log.Printf("read file database %s: %v", catalog.databasePath, err)
			}
		} else {
			for _, state := range states {
				saved[state.id] = state
			}
		}
	}
	built := make([]*volumeState, 0, len(volumes))
	dirty := false
	for _, volume := range volumes {
		if volume.MountPoint == "" {
			continue
		}
		if state := saved[volume.ID]; state != nil {
			state.root = volume.MountPoint
			if updated, ok := catchUpVolume(source, volume, state); ok {
				if updated {
					dirty = true
				}
				built = append(built, state)
				continue
			}
		}
		state, err := scanVolumeState(source, volume, options)
		if err != nil {
			return nil, false, err
		}
		dirty = true
		built = append(built, state)
	}
	return built, dirty, nil
}

// catchUpVolume 用 USN Journal 把数据库中的卷状态推进到当前时刻。
// 返回第二个值 false 表示缓存已不可靠，需要对这一卷重新全量扫描。
func catchUpVolume(source scanner, volume ntfs.Volume, state *volumeState) (bool, bool) {
	if !state.journalActive {
		return false, false
	}
	journal, err := source.Journal(volume.ID)
	if err != nil || journal.JournalID != state.journalID {
		return false, false
	}
	if state.checkpoint < journal.FirstUSN || state.checkpoint > journal.NextUSN {
		return false, false
	}
	if state.checkpoint == journal.NextUSN {
		return false, true
	}
	batch, err := source.Changes(context.Background(), volume.ID, state.checkpoint)
	if err != nil {
		return false, false
	}
	if batch.Wrapped || batch.JournalID != state.journalID ||
		batch.NextUSN < journal.NextUSN || len(batch.Changes) > maxDeltaChanges {
		return false, false
	}
	changed := state.applyChanges(batch.Changes)
	advanced := batch.NextUSN > state.checkpoint
	if advanced {
		state.checkpoint = batch.NextUSN
	}
	return changed || advanced, true
}

func scanVolume(source scanner, volumeID string) ([]RawEntry, error) {
	var raw []RawEntry
	for batch, err := range source.Scan(context.Background(), volumeID) {
		if err != nil {
			return nil, err
		}
		for _, entry := range batch {
			raw = append(raw, RawEntry{
				Name:   entry.Name,
				Parent: entry.Parent,
				Record: entry.Record,
				Size:   entry.Size,
				MTime:  entry.MTime,
				Flags:  entry.Flags,
			})
		}
	}
	return raw, nil
}

// Save 把当前内存索引写入数据库。内容未变化或没有可保存的卷时直接返回。
// 写盘完成后才清除 dirty 标记，期间发生的新变更不会被误认为已保存。
func (catalog *Catalog) Save() error {
	catalog.mu.Lock()
	path := catalog.databasePath
	if path == "" || !catalog.dirty || len(catalog.volumes) == 0 {
		catalog.mu.Unlock()
		return nil
	}
	generation := catalog.generation
	options := catalog.filter
	volumes := snapshotVolumes(catalog.volumes)
	catalog.mu.Unlock()

	if err := writeDatabase(path, options, volumes); err != nil {
		return err
	}

	catalog.mu.Lock()
	if catalog.generation == generation {
		catalog.dirty = false
	}
	catalog.mu.Unlock()
	return nil
}

// Search 按文件名前缀优先、包含其次的顺序返回最多 MaxResults 条结果。
func (catalog *Catalog) Search(query string) []Result {
	results, _ := catalog.SearchLimit(query, MaxResults)
	return results
}

// SearchLimit 返回最多 limit 条结果，并报告是否还有更多匹配。
// 每次调用都按当前 limit 重新扫描；页面通过提高 limit 追加。
func (catalog *Catalog) SearchLimit(query string, limit int) ([]Result, bool) {
	return catalog.SearchLimitRanked(query, limit, nil)
}

// SearchLimitRanked 与 SearchLimit 相同，但会在同一匹配层级内（前缀匹配
// 优先于包含匹配）把 ranked 中列出的常用文件按分数前置；ranked 中的路径
// 不在当前结果里时也会补入，顺序按分数降序，应预先排序。
func (catalog *Catalog) SearchLimitRanked(query string, limit int, ranked []RankedPath) ([]Result, bool) {
	query = strings.TrimSpace(query)
	if query == "" || limit <= 0 {
		return nil, false
	}
	catalog.mu.RLock()
	defer catalog.mu.RUnlock()
	if len(catalog.volumes) == 0 {
		return nil, false
	}
	results, hasMore := catalog.searchLimitLocked(query, limit)
	if len(ranked) == 0 {
		return results, hasMore
	}
	return catalog.mergeRankedLocked(query, nil, limit, results, hasMore, ranked)
}

// searchLimitLocked 是调用方已持有读锁时的 SearchLimit 实现。
func (catalog *Catalog) searchLimitLocked(query string, limit int) ([]Result, bool) {
	results := make([]Result, 0, min(limit, 64))
	hasMore := false
	for index, volume := range catalog.volumes {
		remaining := limit - len(results)
		if remaining <= 0 {
			break
		}
		hits, more := volume.search(query, remaining+1)
		if more || len(hits) > remaining {
			hasMore = true
		}
		if len(hits) > remaining {
			hits = hits[:remaining]
		}
		results = append(results, hits...)
		if len(results) >= limit {
			if !hasMore {
				for _, rest := range catalog.volumes[index+1:] {
					if hits, more := rest.search(query, 1); more || len(hits) > 0 {
						hasMore = true
						break
					}
				}
			}
			break
		}
	}
	return results, hasMore
}

// SearchFiltered 返回最多 limit 条满足全部过滤条件的文件结果，并报告是否
// 还有更多匹配。query 为空时按名称顺序浏览满足条件的条目；filters 为空
// 时退化为原来的 SearchLimit。
func (catalog *Catalog) SearchFiltered(query string, filters []Filter, limit int) ([]Result, bool) {
	return catalog.SearchFilteredRanked(query, filters, limit, nil)
}

// SearchFilteredRanked 与 SearchFiltered 相同，并在同一匹配层级内按 ranked
// 热度前置常用文件；filters 为空时退化为 SearchLimitRanked。
func (catalog *Catalog) SearchFilteredRanked(query string, filters []Filter, limit int, ranked []RankedPath) ([]Result, bool) {
	if len(filters) == 0 {
		return catalog.SearchLimitRanked(query, limit, ranked)
	}
	query = strings.TrimSpace(query)
	if limit <= 0 {
		return nil, false
	}
	catalog.mu.RLock()
	defer catalog.mu.RUnlock()
	if len(catalog.volumes) == 0 {
		return nil, false
	}
	results, hasMore := catalog.searchFilteredLocked(query, filters, limit)
	if len(ranked) == 0 {
		return results, hasMore
	}
	return catalog.mergeRankedLocked(query, filters, limit, results, hasMore, ranked)
}

// searchFilteredLocked 是调用方已持有读锁时的 SearchFiltered 实现。
func (catalog *Catalog) searchFilteredLocked(query string, filters []Filter, limit int) ([]Result, bool) {
	results := make([]Result, 0, min(limit, 64))
	hasMore := false
	for index, volume := range catalog.volumes {
		remaining := limit - len(results)
		if remaining <= 0 {
			break
		}
		hits, more := volume.searchFiltered(query, filters, remaining)
		if more {
			hasMore = true
		}
		if len(hits) > remaining {
			hits = hits[:remaining]
		}
		results = append(results, hits...)
		if len(results) >= limit {
			if !hasMore {
				for _, rest := range catalog.volumes[index+1:] {
					if hits, more := rest.searchFiltered(query, filters, 1); more || len(hits) > 0 {
						hasMore = true
						break
					}
				}
			}
			break
		}
	}
	return results, hasMore
}

// VolumeStats 是单个卷的索引状态。
type VolumeStats struct {
	ID            string
	Root          string
	Entries       int
	DeltaEntries  int
	JournalActive bool
	Checkpoint    int64
	Excluded      int
}

// CatalogStats 是文件索引的只读状态快照，供设置页诊断展示。
type CatalogStats struct {
	Entries      int
	Excluded     int
	Volumes      []VolumeStats
	IgnorePaths  []string
	DatabasePath string
	DatabaseSize int64
	LastSaved    time.Time
	WorkingSet   uint64
	PrivateBytes uint64
	Loading      bool
	Error        string
}

// Stats 返回当前索引状态快照。应在主线程调用（读取 Loading 与 Error
// 信号）；数据库大小和内存占用是采样瞬间的值。
func (catalog *Catalog) Stats() CatalogStats {
	catalog.mu.RLock()
	stats := CatalogStats{
		IgnorePaths:  append([]string(nil), catalog.filter.IgnorePaths...),
		DatabasePath: catalog.databasePath,
	}
	for _, volume := range catalog.volumes {
		if volume.base == nil {
			continue
		}
		delta := volume.deltaEntryCount()
		entries := volume.base.EntryCount() - len(volume.deleted) + delta
		if entries < 0 {
			entries = 0
		}
		stats.Entries += entries
		stats.Excluded += volume.excluded
		stats.Volumes = append(stats.Volumes, VolumeStats{
			ID:            volume.id,
			Root:          volume.root,
			Entries:       entries,
			DeltaEntries:  delta,
			JournalActive: volume.journalActive,
			Checkpoint:    volume.checkpoint,
			Excluded:      volume.excluded,
		})
	}
	catalog.mu.RUnlock()
	stats.Loading = catalog.Loading.Peek()
	stats.Error = catalog.Error.Peek()
	if info, err := os.Stat(stats.DatabasePath); err == nil {
		stats.DatabaseSize = info.Size()
		stats.LastSaved = info.ModTime()
	}
	if memory, err := readProcessMemory(); err == nil {
		stats.WorkingSet = memory.WorkingSet
		stats.PrivateBytes = memory.PrivateBytes
	}
	return stats
}

func (catalog *Catalog) watch() {
	ticker := time.NewTicker(journalPollInterval)
	defer ticker.Stop()
	for range ticker.C {
		catalog.pollChanges()
	}
}

// pollChanges 读取各卷 USN 增量并应用到内存索引。
func (catalog *Catalog) pollChanges() {
	type snapshot struct {
		id         string
		journalID  int64
		checkpoint int64
	}
	catalog.mu.RLock()
	source := catalog.scanner
	snapshots := make([]snapshot, 0, len(catalog.volumes))
	for _, volume := range catalog.volumes {
		if volume.journalActive {
			snapshots = append(snapshots, snapshot{
				id:         volume.id,
				journalID:  volume.journalID,
				checkpoint: volume.checkpoint,
			})
		}
	}
	catalog.mu.RUnlock()
	if source == nil || len(snapshots) == 0 {
		return
	}
	for _, snap := range snapshots {
		batch, err := source.Changes(context.Background(), snap.id, snap.checkpoint)
		if err != nil {
			if errors.Is(err, ntfs.ErrJournalNotActive) {
				catalog.mu.Lock()
				if volume := catalog.volumeLocked(snap.id); volume != nil {
					volume.journalActive = false
				}
				catalog.mu.Unlock()
			} else {
				log.Printf("poll file journal %s: %v", snap.id, err)
			}
			continue
		}
		if batch.Wrapped || batch.JournalID != snap.journalID {
			log.Printf("file journal reset on %s: wrapped=%v changed=%v", snap.id, batch.Wrapped, batch.JournalID != snap.journalID)
			catalog.post(catalog.Load)
			continue
		}
		catalog.mu.Lock()
		volume := catalog.volumeLocked(snap.id)
		if volume == nil {
			catalog.mu.Unlock()
			continue
		}
		changed := volume.applyChanges(batch.Changes)
		advanced := batch.NextUSN > volume.checkpoint
		if advanced {
			volume.checkpoint = batch.NextUSN
		}
		if changed || advanced {
			catalog.dirty = true
			catalog.generation++
		}
		needsReload := volume.deltaEntryCount() > maxDeltaChanges
		catalog.mu.Unlock()
		if needsReload {
			log.Printf("file index delta too large on %s; rebuilding", snap.id)
			catalog.post(catalog.Load)
			return
		}
		if changed {
			catalog.post(func() {
				catalog.Version.Set(catalog.Version.Peek() + 1)
			})
		}
	}
}

func (catalog *Catalog) volumeLocked(id string) *volumeState {
	for _, volume := range catalog.volumes {
		if volume.id == id {
			return volume
		}
	}
	return nil
}

func (volume *volumeState) search(query string, limit int) ([]Result, bool) {
	if volume == nil || volume.base == nil || limit <= 0 {
		return nil, false
	}
	results := make([]Result, 0, min(limit, 64))
	hasMore := false
	// 先取基础索引，多取一些抵消 tombstone 的影响。
	baseLimit := limit + 1 + len(volume.deleted)
	refs := volume.base.SearchLimit(query, baseLimit)
	if len(refs) >= baseLimit {
		hasMore = true
	}
	for _, ref := range refs {
		if _, deleted := volume.deleted[ref]; deleted {
			continue
		}
		if len(results) >= limit+1 {
			hasMore = true
			break
		}
		result, ok := volume.resultFromBase(ref)
		if ok {
			results = append(results, result)
		}
	}
	if len(results) <= limit && volume.deltaIndex != nil {
		deltaRefs := volume.deltaIndex.SearchLimit(query, limit+1)
		for _, ref := range deltaRefs {
			if len(results) >= limit+1 {
				hasMore = true
				break
			}
			result, ok := volume.resultFromDelta(ref)
			if ok {
				results = append(results, result)
			}
		}
	}
	if len(results) > limit {
		hasMore = true
		results = results[:limit]
	}
	return results, hasMore
}

// searchFiltered 返回最多 limit 条满足过滤条件的结果，并报告是否还有更多。
// 过滤在收集过程中生效，不会先按 limit 截断再筛选；query 为空时按名称
// 顺序浏览全部条目。
func (volume *volumeState) searchFiltered(query string, filters []Filter, limit int) ([]Result, bool) {
	if volume == nil || volume.base == nil || limit <= 0 || len(filters) == 0 {
		return nil, false
	}
	results := make([]Result, 0, min(limit, 64))
	hasMore := false
	// kept 返回 false 表示已达到上限并发现更多匹配，调用方应停止遍历。
	kept := func(result Result) bool {
		if len(results) >= limit {
			hasMore = true
			return false
		}
		results = append(results, result)
		return true
	}
	if query == "" {
		for ref := range volume.base.EntryCount() {
			if result, ok := volume.filteredBaseResult(Ref(ref), filters); ok {
				if !kept(result) {
					break
				}
			}
		}
	} else {
		volume.base.SearchEach(query, func(ref Ref) bool {
			if result, ok := volume.filteredBaseResult(ref, filters); ok {
				return kept(result)
			}
			return true
		})
	}
	if volume.deltaIndex != nil {
		if query == "" {
			for ref := range volume.deltaIndex.EntryCount() {
				if result, ok := volume.filteredDeltaResult(Ref(ref), filters); ok {
					if !kept(result) {
						break
					}
				}
			}
		} else {
			volume.deltaIndex.SearchEach(query, func(ref Ref) bool {
				if result, ok := volume.filteredDeltaResult(ref, filters); ok {
					return kept(result)
				}
				return true
			})
		}
	}
	return results, hasMore
}

// filteredBaseResult 构造基础索引中的一个结果并应用过滤条件；先按名称
// 和元数据筛选，通过后再解析完整路径，避免为不匹配的条目构造路径。
func (volume *volumeState) filteredBaseResult(ref Ref, filters []Filter) (Result, bool) {
	if _, deleted := volume.deleted[ref]; deleted {
		return Result{}, false
	}
	entry, ok := volume.base.EntryAt(ref)
	if !ok {
		return Result{}, false
	}
	name := string(volume.base.NameBytes(entry.NameID))
	if name == "" {
		return Result{}, false
	}
	base, ok := volume.base.BaseAt(ref)
	if !ok {
		return Result{}, false
	}
	isDir := entry.EntryFlags()&FlagDirectory != 0
	size := int64(base.Size)
	if isDir {
		size = -1
	}
	mtime := time.Unix(int64(base.MTime), 0)
	if !matchFiltersMeta(filters, []byte(name), size, mtime, isDir) {
		return Result{}, false
	}
	path, ok := volume.pathOf(name, entry.ParentRecord())
	if !ok || !matchFiltersPath(filters, path) {
		return Result{}, false
	}
	return Result{
		Name:   name,
		Path:   path,
		Size:   size,
		MTime:  mtime,
		IsDir:  isDir,
		Ref:    ref,
		Volume: volume.id,
	}, true
}

// filteredDeltaResult 构造增量索引中的一个结果并应用过滤条件。
func (volume *volumeState) filteredDeltaResult(ref Ref, filters []Filter) (Result, bool) {
	entry, ok := volume.deltaIndex.EntryAt(ref)
	if !ok {
		return Result{}, false
	}
	name := string(volume.deltaIndex.NameBytes(entry.NameID))
	if name == "" {
		return Result{}, false
	}
	base, ok := volume.deltaIndex.BaseAt(ref)
	if !ok {
		return Result{}, false
	}
	isDir := entry.EntryFlags()&FlagDirectory != 0
	size := int64(base.Size)
	if isDir {
		size = -1
	}
	mtime := time.Unix(int64(base.MTime), 0)
	if !matchFiltersMeta(filters, []byte(name), size, mtime, isDir) {
		return Result{}, false
	}
	path, ok := volume.pathOf(name, entry.ParentRecord())
	if !ok || !matchFiltersPath(filters, path) {
		return Result{}, false
	}
	return Result{
		Name:   name,
		Path:   path,
		Size:   size,
		MTime:  mtime,
		IsDir:  isDir,
		Ref:    ref,
		Volume: volume.id,
	}, true
}

func (volume *volumeState) resultFromBase(ref Ref) (Result, bool) {
	entry, ok := volume.base.EntryAt(ref)
	if !ok {
		return Result{}, false
	}
	name := string(volume.base.NameBytes(entry.NameID))
	if name == "" {
		return Result{}, false
	}
	path, ok := volume.pathOf(name, entry.ParentRecord())
	if !ok {
		return Result{}, false
	}
	base, ok := volume.base.BaseAt(ref)
	if !ok {
		return Result{}, false
	}
	return volume.result(name, path, base, entry.EntryFlags(), ref), true
}

func (volume *volumeState) resultFromDelta(ref Ref) (Result, bool) {
	entry, ok := volume.deltaIndex.EntryAt(ref)
	if !ok {
		return Result{}, false
	}
	name := string(volume.deltaIndex.NameBytes(entry.NameID))
	if name == "" {
		return Result{}, false
	}
	path, ok := volume.pathOf(name, entry.ParentRecord())
	if !ok {
		return Result{}, false
	}
	base, ok := volume.deltaIndex.BaseAt(ref)
	if !ok {
		return Result{}, false
	}
	return volume.result(name, path, base, entry.EntryFlags(), ref), true
}

func (volume *volumeState) result(name, path string, base BaseRecord, flags uint16, ref Ref) Result {
	isDir := flags&FlagDirectory != 0
	size := int64(base.Size)
	if isDir {
		size = -1
	}
	return Result{
		Name:   name,
		Path:   path,
		Size:   size,
		MTime:  time.Unix(int64(base.MTime), 0),
		IsDir:  isDir,
		Ref:    ref,
		Volume: volume.id,
	}
}

func (volume *volumeState) pathOf(name string, parent uint32) (string, bool) {
	parts := []string{name}
	for depth := 0; depth < 256; depth++ {
		if parent == RootRecord {
			var builder strings.Builder
			prefix := strings.TrimRight(volume.root, `\/`)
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
		parentRaw, ok := volume.lookupRecord(parent)
		if !ok || parentRaw.Name == "" {
			return "", false
		}
		parts = append(parts, parentRaw.Name)
		parent = parentRaw.Parent
	}
	return "", false
}

// lookupRecord 返回记录号当前的名字和父记录；delta 优先于基础索引。
// 它只用于父目录链，目录不会拥有多个硬链接名称。
func (volume *volumeState) lookupRecord(record uint32) (RawEntry, bool) {
	if entries := volume.delta[record]; len(entries) > 0 {
		return entries[0], true
	}
	ref, ok := volume.base.SlotForRecord(record)
	if !ok {
		return RawEntry{}, false
	}
	if _, deleted := volume.deleted[ref]; deleted {
		return RawEntry{}, false
	}
	entry, ok := volume.base.EntryAt(ref)
	if !ok {
		return RawEntry{}, false
	}
	base, ok := volume.base.BaseAt(ref)
	if !ok {
		return RawEntry{}, false
	}
	name := string(volume.base.NameBytes(entry.NameID))
	return RawEntry{
		Name:   name,
		Parent: entry.ParentRecord(),
		Record: record,
		Size:   base.Size,
		MTime:  base.MTime,
		Flags:  entry.EntryFlags(),
	}, true
}

func (volume *volumeState) applyChanges(changes []ntfs.Change) bool {
	if len(changes) == 0 {
		return false
	}
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].USN < changes[j].USN })
	changed := false
	for _, change := range changes {
		switch {
		case change.Reason&(ntfs.ReasonFileDelete|ntfs.ReasonRenameOldName) != 0:
			changed = volume.removeLink(change.Record, change.Parent, change.Name) || changed
		case change.Reason&ntfs.ReasonClose != 0 && change.Reason&^ntfs.ReasonClose == 0:
			continue
		default:
			raw := RawEntry{
				Name:   change.Name,
				Parent: change.Parent,
				Record: change.Record,
				Size:   change.Size,
				MTime:  change.MTime,
				Flags:  change.Flags,
			}
			if raw.Name == "" {
				continue
			}
			if volume.isExcluded(raw) {
				changed = volume.removeLink(raw.Record, raw.Parent, raw.Name) || changed
				continue
			}
			changed = volume.putRecord(raw) || changed
		}
	}
	if changed {
		volume.rebuildDelta()
	}
	return changed
}

func (volume *volumeState) isExcluded(raw RawEntry) bool {
	if raw.Flags&FlagDirectory != 0 && volume.filter.excludedDirName(raw.Name) {
		return true
	}
	parent := raw.Parent
	for depth := 0; depth < 256 && parent != RootRecord; depth++ {
		rawParent, ok := volume.lookupRecord(parent)
		if !ok {
			return false
		}
		if rawParent.Flags&FlagDirectory != 0 && volume.filter.excludedDirName(rawParent.Name) {
			return true
		}
		parent = rawParent.Parent
	}
	return false
}

func (volume *volumeState) putRecord(raw RawEntry) bool {
	type linkKey struct {
		parent uint32
		name   string
	}
	links := make(map[linkKey]RawEntry)
	// 基础索引中的同一记录号可能有多个硬链接，全部迁移到 delta 并更新
	// 元数据，避免只保留当前事件对应的那个名称。
	for _, ref := range volume.base.SlotsForRecord(raw.Record) {
		if _, deleted := volume.deleted[ref]; deleted {
			continue
		}
		link, ok := volume.baseLink(ref, raw.Record)
		if !ok {
			continue
		}
		link.Size = raw.Size
		link.MTime = raw.MTime
		links[linkKey{parent: link.Parent, name: link.Name}] = link
		if volume.deleted == nil {
			volume.deleted = make(map[Ref]struct{})
		}
		volume.deleted[ref] = struct{}{}
	}
	for _, link := range volume.delta[raw.Record] {
		link.Size = raw.Size
		link.MTime = raw.MTime
		links[linkKey{parent: link.Parent, name: link.Name}] = link
	}
	links[linkKey{parent: raw.Parent, name: raw.Name}] = raw
	list := make([]RawEntry, 0, len(links))
	for _, link := range links {
		list = append(list, link)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Parent != list[j].Parent {
			return list[i].Parent < list[j].Parent
		}
		return list[i].Name < list[j].Name
	})
	if volume.delta == nil {
		volume.delta = make(map[uint32][]RawEntry)
	}
	volume.delta[raw.Record] = list
	return true
}

// removeLink 移除记录号的一个目录链接；同一文件的其它硬链接保持不变。
func (volume *volumeState) removeLink(record, parent uint32, name string) bool {
	changed := false
	if entries := volume.delta[record]; len(entries) > 0 {
		kept := entries[:0]
		for _, entry := range entries {
			if entry.Parent == parent && entry.Name == name {
				changed = true
				continue
			}
			kept = append(kept, entry)
		}
		for i := len(kept); i < len(entries); i++ {
			entries[i] = RawEntry{}
		}
		if len(kept) == 0 {
			delete(volume.delta, record)
		} else {
			volume.delta[record] = kept
		}
	}
	for _, ref := range volume.base.SlotsForRecord(record) {
		if _, deleted := volume.deleted[ref]; deleted {
			continue
		}
		link, ok := volume.baseLink(ref, record)
		if !ok || link.Parent != parent || link.Name != name {
			continue
		}
		if volume.deleted == nil {
			volume.deleted = make(map[Ref]struct{})
		}
		volume.deleted[ref] = struct{}{}
		changed = true
	}
	return changed
}

// baseLink 把基础索引中的一个槽位还原成 RawEntry。
func (volume *volumeState) baseLink(ref Ref, record uint32) (RawEntry, bool) {
	entry, ok := volume.base.EntryAt(ref)
	if !ok {
		return RawEntry{}, false
	}
	base, ok := volume.base.BaseAt(ref)
	if !ok {
		return RawEntry{}, false
	}
	return RawEntry{
		Name:   string(volume.base.NameBytes(entry.NameID)),
		Parent: entry.ParentRecord(),
		Record: record,
		Size:   base.Size,
		MTime:  base.MTime,
		Flags:  entry.EntryFlags(),
	}, true
}

func (volume *volumeState) deltaEntryCount() int {
	total := 0
	for _, entries := range volume.delta {
		total += len(entries)
	}
	return total
}

func (volume *volumeState) rebuildDelta() {
	count := volume.deltaEntryCount()
	if count == 0 {
		volume.deltaIndex = nil
		return
	}
	raw := make([]RawEntry, 0, count)
	for _, entries := range volume.delta {
		raw = append(raw, entries...)
	}
	volume.deltaIndex = Build(raw)
}
