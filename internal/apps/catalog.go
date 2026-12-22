// Package apps 读取已安装应用，按拼音、首字母和名称匹配，并缓存应用图标。
package apps

import (
	"cmp"
	"log"
	"math"
	"slices"
	"strings"
	"time"

	"koi/internal/design"
	"koi/internal/launcher"
	"koi/internal/search"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// RefreshInterval 是显示面板时重新读取应用列表的间隔。
	RefreshInterval = 30 * time.Second
	// pollInterval 是运行期间的轮询间隔；MyGo 没有安装/卸载事件。
	pollInterval = 5 * time.Minute
	// iconDelay 让图标等输入停下来再画，避免第一次搜索时和输入抢主线程。
	iconDelay = 100 * time.Millisecond
	// iconGap 是相邻两个图标开始绘制的间隔。FileIcon 内部要回主线程，
	// 一次画一批会把连续几帧卡住，所以逐个铺开。
	iconGap = 50 * time.Millisecond
	// pendingIcons 限制等待绘制的图标数量；快速滚动时只保留最近的一批。
	pendingIcons = 48
	// maxIconCache 限制按路径缓存的图标信号数量；文件搜索结果可能涉及
	// 大量路径，超出后淘汰最久未使用的已完成图标。
	maxIconCache = 256
)

// iconSlots 限制同时绘制图标的数量。FileIcon 内部仍要回主线程，
// 一次加载太多图标会卡住界面。
var iconSlots = make(chan struct{}, 1)

// Catalog 是已安装应用的缓存：应用列表、搜索索引、加载状态和图标信号。
type Catalog struct {
	// Apps 是已安装应用，启动时异步加载，之后定时刷新。
	Apps *ui.Signal[[]mygo.InstalledApp]
	// Version 在每次刷新后递增，驱动搜索结果重建。
	Version *ui.Signal[int]
	// Loading 表示应用列表正在读取。
	Loading *ui.Signal[bool]

	// post 把 goroutine 的结果投递回主线程；通常接到 Window.Update。
	post func(func())
	// scale 返回当前显示器缩放，用于计算图标像素尺寸。
	scale func() float64
	// iconFile 读取应用图标；测试可以替换它，正常路径是 Shell.FileIcon。
	iconFile func(string, int) ([]byte, error)

	lastLoad  time.Time
	index     *search.Index[launcher.ItemId]
	appsByID  map[launcher.ItemId]mygo.InstalledApp
	icons     map[string]*ui.Signal[ui.ImageSource]
	iconOrder []string
	pending   map[string]*ui.Signal[ui.ImageSource]
	iconTimer *time.Timer
	loading   map[string]bool
	done      map[string]bool
}

// New 创建应用目录。post 必须把函数交回主线程执行；scale 返回当前显示
// 器的缩放因子。
func New(post func(func()), scale func() float64) *Catalog {
	if post == nil {
		post = func(fn func()) { fn() }
	}
	if scale == nil {
		scale = func() float64 { return 1 }
	}
	return &Catalog{
		Apps:     ui.NewSignalFunc([]mygo.InstalledApp(nil), slices.Equal),
		Version:  ui.NewSignal(0),
		Loading:  ui.NewSignal(false),
		post:     post,
		scale:    scale,
		iconFile: mygo.Shell.FileIcon,
		appsByID: map[launcher.ItemId]mygo.InstalledApp{},
		icons:    map[string]*ui.Signal[ui.ImageSource]{},
		pending:  map[string]*ui.Signal[ui.ImageSource]{},
		loading:  map[string]bool{},
		done:     map[string]bool{},
	}
}

// Load 异步读取已安装应用并构建拼音索引。读磁盘和建索引都在 goroutine，
// 结果投递给 post 后再替换索引和信号，避免在主线程之外改状态。
func (c *Catalog) Load() {
	if c.Loading.Peek() {
		return
	}
	c.Loading.Set(true)
	c.lastLoad = time.Now()
	go func() {
		found, err := mygo.Shell.InstalledApps()
		if err != nil {
			log.Print("list apps: ", err)
		}
		var index *search.Index[launcher.ItemId]
		var byID map[launcher.ItemId]mygo.InstalledApp
		if err == nil {
			// 拼音索引在后台构建；只有结果回到主线程后才替换旧索引。
			index, byID = buildIndex(found)
		}
		c.post(func() {
			if err == nil {
				c.index = index
				c.appsByID = byID
				c.Apps.Set(found)
				c.Version.Set(c.Version.Peek() + 1)
			}
			c.Loading.Set(false)
		})
	}()
}

// RefreshIfStale 在显示面板时按间隔刷新应用列表。
func (c *Catalog) RefreshIfStale() {
	if time.Since(c.lastLoad) > RefreshInterval {
		c.Load()
	}
}

// Poll 定时刷新应用列表，让新安装或卸载的应用在运行期间也能更新。
func (c *Catalog) Poll() {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for range ticker.C {
		c.post(c.Load)
	}
}

// buildIndex 为一批应用建立拼音索引和 ID 查找表；由 Load 的 goroutine
// 调用，返回值在主线程发布后只读。
func buildIndex(found []mygo.InstalledApp) (*search.Index[launcher.ItemId], map[launcher.ItemId]mygo.InstalledApp) {
	docs := make([]search.Document[launcher.ItemId], 0, len(found))
	byID := make(map[launcher.ItemId]mygo.InstalledApp, len(found))
	for _, app := range found {
		key := launcher.AppId(app)
		byID[key] = app
		docs = append(docs, search.Document[launcher.ItemId]{
			Key: key,
			Fields: []search.Field{{
				Text:   app.Name,
				Pinyin: true,
			}},
		})
	}
	return search.New(docs), byID
}

// Search 返回应用结果：Query 为空时按系统顺序返回全部应用，非空时按
// 拼音、首字母、原文和拉丁词首匹配，并附带名称里的高亮范围。是否使用
// 应用结果由调用方的页面状态决定。
func (c *Catalog) Search(query string) []launcher.ContentItem {
	return c.SearchRanked(query, nil)
}

// SearchRanked 与 Search 相同，但在相同匹配层级（Match.Score 相等）内把
// frecency 分数高的应用排在前面；不同匹配层级之间顺序不变。frecency 为
// nil 时与 Search 一致。
func (c *Catalog) SearchRanked(query string, frecency func(launcher.ItemId) int64) []launcher.ContentItem {
	query = strings.TrimSpace(query)
	if c.index == nil {
		c.clearPendingIcons()
		return nil
	}
	if query == "" {
		apps := c.Apps.Peek()
		items := make([]launcher.ContentItem, 0, len(apps))
		for _, app := range apps {
			items = append(items, launcher.ContentItem{
				Id:      launcher.AppId(app),
				Name:    app.Name,
				Size:    -1,
				IconKey: app.Path,
			})
		}
		c.prunePending(items)
		return items
	}
	matches := c.index.Search(query)
	if len(matches) == 0 {
		c.clearPendingIcons()
		return nil
	}
	if frecency != nil {
		// matches 已按 Score 升序稳定排序，只在分数相同的连续区间内按热度
		// 重排，避免常用项压过更精确的匹配。
		for start := 0; start < len(matches); {
			end := start + 1
			for end < len(matches) && matches[end].Score == matches[start].Score {
				end++
			}
			if end-start > 1 {
				slices.SortStableFunc(matches[start:end], func(a, b search.Match[launcher.ItemId]) int {
					return cmp.Compare(frecency(b.Key), frecency(a.Key))
				})
			}
			start = end
		}
	}
	items := make([]launcher.ContentItem, 0, len(matches))
	for _, match := range matches {
		app, ok := c.appsByID[match.Key]
		if !ok {
			continue
		}
		items = append(items, launcher.ContentItem{
			Id:         match.Key,
			Name:       app.Name,
			Highlights: convertRanges(match.Ranges),
			Size:       -1,
			IconKey:    app.Path,
		})
	}
	// 只保留仍在新结果里的待画图标：旧查询的行已经不会显示，保留的行
	// 即使没有重建也继续加载。
	c.prunePending(items)
	return items
}

// convertRanges 把搜索层的命中范围转成界面条目使用的类型。
func convertRanges(ranges []search.Range) []launcher.HighlightRange {
	if len(ranges) == 0 {
		return nil
	}
	highlights := make([]launcher.HighlightRange, 0, len(ranges))
	for _, matchRange := range ranges {
		highlights = append(highlights, launcher.HighlightRange{Start: matchRange.Start, End: matchRange.End})
	}
	return highlights
}

// App 返回条目 ID 对应的应用。
func (c *Catalog) App(id launcher.ItemId) (mygo.InstalledApp, bool) {
	if app, ok := c.appsByID[id]; ok {
		return app, true
	}
	for _, app := range c.Apps.Peek() {
		if launcher.AppId(app) == id {
			return app, true
		}
	}
	return mygo.InstalledApp{}, false
}

// Icon 返回路径对应的图标信号并开始加载。它在行第一次显示时调用，所以
// 只为可见行创建信号；同一路径的信号会复用。
func (c *Catalog) Icon(path string) *ui.Signal[ui.ImageSource] {
	if path == "" {
		return nil
	}
	sig, ok := c.icons[path]
	if ok {
		c.touchIcon(path)
	} else {
		c.evictIcons()
		sig = ui.NewSignal[ui.ImageSource](nil)
		c.icons[path] = sig
		c.iconOrder = append(c.iconOrder, path)
	}
	if c.done[path] || c.loading[path] {
		return sig
	}
	// 输入期间只登记，停下来后再真正绘制，避免一个个 FileIcon 调用
	// 在用户打字时回主线程。等待太多时丢掉任意一个；滚动回来会重新登记。
	if _, ok := c.pending[path]; !ok && len(c.pending) >= pendingIcons {
		for old := range c.pending {
			delete(c.pending, old)
			break
		}
	}
	c.pending[path] = sig
	if c.iconTimer != nil {
		c.iconTimer.Stop()
	}
	c.iconTimer = time.AfterFunc(iconDelay, func() { c.post(c.flushIcons) })
	return sig
}

// touchIcon 把最近使用的路径移到 LRU 末尾。
func (c *Catalog) touchIcon(path string) {
	for i, item := range c.iconOrder {
		if item != path {
			continue
		}
		copy(c.iconOrder[i:], c.iconOrder[i+1:])
		c.iconOrder[len(c.iconOrder)-1] = path
		return
	}
}

// evictIcons 在添加新路径前淘汰最久未使用的已完成图标；正在等待或绘制
// 的图标跳过，等完成后可在后续调用中淘汰。
func (c *Catalog) evictIcons() {
	for len(c.icons) >= maxIconCache {
		oldest := -1
		for i, path := range c.iconOrder {
			if c.loading[path] || c.pending[path] != nil {
				continue
			}
			oldest = i
			break
		}
		if oldest < 0 {
			return
		}
		path := c.iconOrder[oldest]
		copy(c.iconOrder[oldest:], c.iconOrder[oldest+1:])
		c.iconOrder = c.iconOrder[:len(c.iconOrder)-1]
		delete(c.icons, path)
		delete(c.done, path)
	}
}

// prunePending 丢掉不在当前结果里的待画图标。
func (c *Catalog) prunePending(items []launcher.ContentItem) {
	if len(c.pending) == 0 {
		return
	}
	keep := make(map[string]bool, len(items))
	for _, item := range items {
		if item.IconKey != "" {
			keep[item.IconKey] = true
		}
	}
	for path := range c.pending {
		if !keep[path] {
			delete(c.pending, path)
		}
	}
	if len(c.pending) == 0 && c.iconTimer != nil {
		c.iconTimer.Stop()
		c.iconTimer = nil
	}
}

// ClearPendingIcons 取消尚未开始的图标加载；已加载的缓存不受影响。
func (c *Catalog) ClearPendingIcons() {
	c.clearPendingIcons()
}

// clearPendingIcons 取消上一批等待绘制的图标。
func (c *Catalog) clearPendingIcons() {
	if c.iconTimer != nil {
		c.iconTimer.Stop()
		c.iconTimer = nil
	}
	if len(c.pending) > 0 {
		c.pending = map[string]*ui.Signal[ui.ImageSource]{}
	}
}

// flushIcons 在主线程开始绘制停顿期间登记的图标。每次只启动一个，并在
// iconGap 后处理下一个，避免一次搜索换结果时连续调用 FileIcon 卡住界面。
func (c *Catalog) flushIcons() {
	c.iconTimer = nil
	if len(c.loading) > 0 {
		c.scheduleIconFlush(iconGap)
		return
	}
	var (
		path string
		sig  *ui.Signal[ui.ImageSource]
	)
	for path, sig = range c.pending {
		break
	}
	if sig == nil {
		return
	}
	delete(c.pending, path)
	c.loadIcon(sig, path)
	if len(c.pending) > 0 {
		c.scheduleIconFlush(iconGap)
	}
}

// scheduleIconFlush 推迟下一次图标绘制；已有计时器时重新计时。
func (c *Catalog) scheduleIconFlush(delay time.Duration) {
	if c.iconTimer != nil {
		c.iconTimer.Stop()
	}
	c.iconTimer = time.AfterFunc(delay, func() { c.post(c.flushIcons) })
}

// loadIcon 异步绘制一个图标并写回它的信号。虚拟列表只构建可见行，所以
// 只有真正显示的应用会走到这里；结果按路径缓存，滚动回来不再重画。
func (c *Catalog) loadIcon(sig *ui.Signal[ui.ImageSource], path string) {
	if sig == nil || path == "" || c.loading[path] || c.done[path] {
		return
	}
	c.loading[path] = true
	size := c.iconPixels()
	go func() {
		iconSlots <- struct{}{}
		defer func() { <-iconSlots }()
		load := c.iconFile
		if load == nil {
			load = mygo.Shell.FileIcon
		}
		png, err := load(path, size)
		var src ui.ImageSource
		if err == nil {
			src, err = ui.DecodeImage(png)
		}
		if err != nil {
			log.Printf("app icon %q: %v", path, err)
		}
		c.post(func() {
			sig.Set(src)
			delete(c.loading, path)
			c.done[path] = true
		})
	}()
}

// iconPixels 把设计尺寸换算成当前显示器的像素尺寸。
func (c *Catalog) iconPixels() int {
	scale := c.scale()
	if scale <= 0 {
		scale = 1
	}
	return max(1, int(math.Round(float64(design.IconRow)*scale)))
}
