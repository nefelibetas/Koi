package app

import (
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"koi/internal/icons"
	"koi/internal/launcher"
	"koi/internal/shell"
	"koi/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// bookmarksFile 返回主页书签的 JSON 文件位置。
func bookmarksFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Koi", "bookmarks.json")
}

// refreshActionItems 把内置动作项和固定在主页的书签合并后按 settings.json
// 的 homeOrder 排序发布给内容区。新出现的项追加到末尾；已删除或无效的
// 旧 ID 会被清理。首次没有 homeOrder 时按书签原顺序在前、动作项随后初始化。
func (l *Launcher) refreshActionItems() {
	actions := buildActionItems()
	pinned := l.Bookmarks.All()
	items := make([]launcher.ContentItem, 0, len(pinned)+len(actions))
	for _, bookmark := range pinned {
		entry := launcher.ContentItem{
			Id:   launcher.BookmarkId(bookmark.ID),
			Name: bookmark.Name,
			Size: -1,
		}
		iconKey := bookmark.IconKey
		if iconKey == "" && !isWebAddress(bookmark.Address) {
			// 旧版书签没有保存 IconKey，用解析后的路径同样能读取应用图标。
			iconKey = bookmark.Address
		}
		if iconKey != "" {
			// 固定的应用复用应用图标缓存，加载前用应用占位图标。
			entry.IconKey = iconKey
		} else {
			entry.Icon = icons.Bookmark
		}
		items = append(items, entry)
	}
	items = append(items, actions...)

	byID := make(map[launcher.ItemId]launcher.ContentItem, len(items))
	for _, item := range items {
		byID[item.Id] = item
	}
	ordered := make([]launcher.ContentItem, 0, len(items))
	order := make([]string, 0, len(items))
	seen := make(map[launcher.ItemId]bool, len(items))
	for _, raw := range l.settings.HomeOrder {
		id := launcher.ItemId(raw)
		item, ok := byID[id]
		if !ok || seen[id] {
			continue
		}
		ordered = append(ordered, item)
		order = append(order, raw)
		seen[id] = true
	}
	for _, item := range items {
		if seen[item.Id] {
			continue
		}
		ordered = append(ordered, item)
		order = append(order, string(item.Id))
		seen[item.Id] = true
	}
	l.Actions.Set(ordered)
	if !sameStrings(order, l.settings.HomeOrder) {
		l.settings.HomeOrder = order
		saveSettings(l.settings)
	}
}

// sameStrings 报告两个字符串切片是否逐项相等。
func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// openAddBookmark 在主页显示添加书签表单；打开前先清空查询并回到主页。
func (l *Launcher) openAddBookmark() {
	l.PageState.Set(launcher.PageState{Kind: launcher.PageHome})
	l.clearQuery()
	l.AddingBookmark.Set(true)
}

// cancelAddBookmark 关闭添加书签表单并把焦点还给搜索框。
func (l *Launcher) cancelAddBookmark() {
	l.AddingBookmark.Set(false)
	if l.inputPane != nil {
		l.inputPane.Focus()
	}
}

// addBookmark 校验并保存手动添加的书签，成功后刷新主页动作列表。
func (l *Launcher) addBookmark(name, address string) error {
	name = strings.TrimSpace(name)
	address = strings.TrimSpace(address)
	if name == "" {
		return errors.New(locales.BookmarkNameRequired())
	}
	if address == "" {
		return errors.New(locales.BookmarkAddressRequired())
	}
	if !validBookmarkAddress(address) {
		return errors.New(locales.BookmarkAddressInvalid())
	}
	for _, bookmark := range l.Bookmarks.All() {
		if strings.EqualFold(strings.TrimSpace(bookmark.Address), address) {
			return errors.New(locales.BookmarkDuplicate())
		}
	}
	if _, _, err := l.Bookmarks.Add(name, address, ""); err != nil {
		log.Print("add bookmark: ", err)
		return errors.New(locales.BookmarkSaveFailed())
	}
	l.refreshActionItems()
	l.AddingBookmark.Set(false)
	if l.inputPane != nil {
		l.inputPane.Focus()
	}
	return nil
}

// validBookmarkAddress 接受 http(s) 网址或本地路径。
func validBookmarkAddress(address string) bool {
	if isWebAddress(address) {
		parsed, err := url.Parse(address)
		return err == nil && parsed.Host != ""
	}
	return !strings.Contains(address, "://")
}

// pinApp 把应用固定到主页：地址使用解析后的真实路径，名称使用应用名，
// 并保存应用路径以便主页复用应用图标。
func (l *Launcher) pinApp(item launcher.ContentItem) {
	app, ok := l.Apps.App(item.Id)
	if !ok {
		return
	}
	address := shell.ResolvePath(app.Path)
	if address == "" {
		address = app.Path
	}
	if _, _, err := l.Bookmarks.Add(app.Name, address, app.Path); err != nil {
		log.Print("add bookmark: ", err)
		return
	}
	l.refreshActionItems()
}

// moveBookmark 按整个主页顺序（书签与动作项混排）上下移动一格，并保存
// homeOrder；与拖放排序保持一致。
func (l *Launcher) moveBookmark(item launcher.ContentItem, delta int) {
	items := l.Actions.Peek()
	index := -1
	for i := range items {
		if items[i].Id == item.Id {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	next := index + delta
	if next < 0 || next >= len(items) {
		return
	}
	reordered := append([]launcher.ContentItem(nil), items...)
	reordered[index], reordered[next] = reordered[next], reordered[index]
	l.Actions.Set(reordered)
	l.saveHomeOrder(reordered)
}

// deleteBookmark 删除主页固定书签并刷新动作列表。
func (l *Launcher) deleteBookmark(item launcher.ContentItem) {
	id := strings.TrimPrefix(string(item.Id), "bookmark:")
	removed, err := l.Bookmarks.Remove(id)
	if err != nil {
		log.Print("delete bookmark: ", err)
		return
	}
	if removed {
		l.refreshActionItems()
	}
}

// handleContextAction 执行搜索结果右键菜单中的操作，并按要求在每次操作后
// 回到主页并清空查询。
func (l *Launcher) handleContextAction(action launcher.ContextAction, item launcher.ContentItem) {
	switch action {
	case launcher.ContextRun, launcher.ContextCopy:
		l.activateItem(item)
	case launcher.ContextDelete:
		if strings.HasPrefix(string(item.Id), "bookmark:") {
			l.deleteBookmark(item)
		} else {
			l.deleteClipboardItem(item)
		}
	case launcher.ContextMoveUp:
		l.moveBookmark(item, -1)
	case launcher.ContextMoveDown:
		l.moveBookmark(item, 1)
	case launcher.ContextRunAsAdmin:
		l.runAsAdmin(item)
	case launcher.ContextCopyPath:
		l.copyItemPath(item)
	case launcher.ContextOpenLocation:
		l.openItemLocation(item)
	case launcher.ContextPinHome:
		l.pinApp(item)
		// 固定后回到主页但保持面板打开，方便继续操作。
		l.returnToRoot()
	case launcher.ContextOpenWith:
		path := l.itemPath(item)
		if path == "" {
			return
		}
		l.resetToRoot()
		if err := shell.OpenWith(path); err != nil {
			log.Print("open with: ", err)
			return
		}
		l.recordItemUsage(item.Id)
	case launcher.ContextProperties:
		path := l.itemPath(item)
		if path == "" {
			return
		}
		l.resetToRoot()
		if err := shell.ShowProperties(path); err != nil {
			log.Print("show properties: ", err)
		}
	}
}

// itemPath 返回条目的文件系统路径；应用快捷方式解析到目标路径。
func (l *Launcher) itemPath(item launcher.ContentItem) string {
	if strings.HasPrefix(string(item.Id), "app:") {
		if app, ok := l.Apps.App(item.Id); ok {
			if path := shell.ResolvePath(app.Path); path != "" {
				return path
			}
			return app.Path
		}
	}
	if item.Path != "" {
		return item.Path
	}
	return strings.TrimPrefix(string(item.Id), "file:")
}

// canRunAsAdmin 报告条目是否支持以管理员身份运行：应用搜索结果，以及
// 主页固定应用中指向本地文件或 Applications 文件夹项的书签。网址和
// 目录书签不支持。
func (l *Launcher) canRunAsAdmin(item launcher.ContentItem) bool {
	return l.adminTarget(item) != ""
}

// adminTarget 返回条目以管理员身份运行的目标路径；不支持时返回空字符串。
func (l *Launcher) adminTarget(item launcher.ContentItem) string {
	id := string(item.Id)
	if strings.HasPrefix(id, "app:") {
		// 应用使用 Start 菜单入口，保留快捷方式参数。
		if app, ok := l.Apps.App(item.Id); ok && app.Path != "" {
			return app.Path
		}
		return l.itemPath(item)
	}
	if strings.HasPrefix(id, "bookmark:") {
		bookmark, ok := l.Bookmarks.Find(strings.TrimPrefix(id, "bookmark:"))
		if !ok {
			return ""
		}
		return bookmarkAdminTarget(bookmark.Address)
	}
	return ""
}

// bookmarkAdminTarget 返回书签可用于“以管理员身份运行”的文件路径。网址、
// 不存在的路径和目录不支持；固定应用的 Applications 文件夹项仍是可启动目标。
func bookmarkAdminTarget(address string) string {
	address = strings.TrimSpace(address)
	if address == "" || isWebAddress(address) {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(address), "shell:appsfolder\\") {
		return address
	}
	info, err := os.Stat(address)
	if err != nil || info.IsDir() {
		return ""
	}
	return address
}

func (l *Launcher) runAsAdmin(item launcher.ContentItem) {
	path := l.adminTarget(item)
	if path == "" {
		return
	}
	l.resetToRoot()
	if err := shell.RunAsAdmin(path); err != nil {
		log.Print("run as administrator: ", err)
		return
	}
	l.recordItemUsage(item.Id)
}

func (l *Launcher) copyItemPath(item launcher.ContentItem) {
	path := l.itemPath(item)
	if path == "" {
		return
	}
	l.resetToRoot()
	if err := writeClipboardText(path); err != nil {
		log.Print("copy path: ", err)
	}
}

func (l *Launcher) openItemLocation(item launcher.ContentItem) {
	path := l.itemPath(item)
	l.resetToRoot()
	if path == "" || strings.HasPrefix(strings.ToLower(path), "shell:") {
		return
	}
	parent := filepath.Dir(filepath.Clean(path))
	if parent == "" || parent == path {
		return
	}
	if err := shell.Open(parent); err != nil {
		log.Print("open location: ", err)
	}
}

func (l *Launcher) deleteClipboardItem(item launcher.ContentItem) {
	id := strings.TrimPrefix(string(item.Id), "clipboard:")
	if l.Clipboard.Delete(id) {
		l.ClipboardEntries.Set(l.Clipboard.Entries())
		l.notifyClipboardChanged()
	}
}

// writeClipboardText 把一段纯文本写入系统剪贴板。
func writeClipboardText(text string) error {
	data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(text))))
	return mygo.Clipboard.Write(data)
}

func isWebAddress(address string) bool {
	lower := strings.ToLower(strings.TrimSpace(address))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}
