package pages

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"koi/internal/design"
	"koi/internal/icons"
	"koi/locales"

	"github.com/egoist/mygo/ui"
)

const (
	// filePreviewTextBytes 是文本预览最多读取的字节数。
	filePreviewTextBytes = 16 * 1024
	// filePreviewImageBytes 是可预览图片的文件大小上限，超过时只显示属性。
	filePreviewImageBytes = 24 * 1024 * 1024
)

// filePreviewKind 是选中文档的预览类型。
type filePreviewKind uint8

const (
	filePreviewNone filePreviewKind = iota
	filePreviewText
	filePreviewImage
	filePreviewDirectory
	filePreviewBinary
	filePreviewUnavailable
	filePreviewRemote
	filePreviewMissing
)

// filePreviewState 是对当前选中文件做一次预览检查后的结果；loading 为真
// 时只带有列表行已知的名称、大小和修改时间。
type filePreviewState struct {
	path      string
	name      string
	kind      filePreviewKind
	loading   bool
	size      int64
	mtime     time.Time
	truncated bool
	text      string
	bitmap    *ui.Bitmap
}

// filePreview 保存文件预览的异步状态；generation 用来丢弃切换选中项或
// 隐藏面板后已经过期的加载结果。
type filePreview struct {
	state      *ui.Signal[*filePreviewState]
	generation atomic.Uint64
}

func newFilePreview() *filePreview {
	return &filePreview{state: ui.NewSignal[*filePreviewState](nil)}
}

// filePreviewRequest 是预览监听的输入；字段都可比较，值不变时不重新加载。
type filePreviewRequest struct {
	active bool
	path   string
	name   string
	size   int64
	mtime  time.Time
}

// watchFilePreview 在视图根部监听当前文件结果与窗口可见性：只有显示文件
// 结果、窗口可见且选中了本地文件时才加载预览；切换选中项、切换页面或
// 隐藏面板时取消过期请求并清空预览。
func (contentPane *ContentPane) watchFilePreview() {
	post := ui.Current().Post
	hidden := ui.Current().WindowHidden()
	ui.Watch(
		func() filePreviewRequest {
			if hidden.Get() || !contentPane.showingFileResults() {
				return filePreviewRequest{}
			}
			selected := contentPane.selected.Get()
			for _, item := range contentPane.visibleItems() {
				if item.Id != selected || item.Path == "" {
					continue
				}
				return filePreviewRequest{
					active: true,
					path:   item.Path,
					name:   item.Name,
					size:   item.Size,
					mtime:  item.LatestTime,
				}
			}
			return filePreviewRequest{}
		},
		func(req, _ filePreviewRequest) {
			if !req.active {
				contentPane.filePreview.cancel()
				return
			}
			contentPane.filePreview.load(req.path, req.name, req.size, req.mtime, post)
		},
	)
}

// load 先同步发布加载中的占位状态，再在后台读取文件并投递结果；generation
// 丢弃已经过期的结果。
func (preview *filePreview) load(path, name string, size int64, mtime time.Time, post func(func())) {
	generation := preview.generation.Add(1)
	preview.state.Set(&filePreviewState{
		path:    path,
		name:    name,
		size:    size,
		mtime:   mtime,
		loading: true,
	})
	go func() {
		next := inspectFilePreview(path, name, size, mtime)
		post(func() {
			if preview.generation.Load() != generation {
				return
			}
			preview.state.Set(next)
		})
	}()
}

// cancel 取消尚未完成的加载并释放当前预览内容。
func (preview *filePreview) cancel() {
	preview.generation.Add(1)
	if preview.state.Peek() != nil {
		preview.state.Set(nil)
	}
}

// filePreviewView 建立右侧的文件预览列；内容随预览状态信号变化。
func (contentPane *ContentPane) filePreviewView() {
	ui.Column().Style(design.ClipboardPreview).Children(func() {
		ui.Dynamic(func() {
			state := contentPane.filePreview.state.Get()
			if state == nil {
				return
			}
			renderFilePreview(state)
		})
	})
}

// renderFilePreview 按预览状态建立标题、内容预览与属性区。
func renderFilePreview(state *filePreviewState) {
	ui.Row().Style(design.ClipboardPreviewHeader).Children(func() {
		ui.Icon(filePreviewIcon(state)).Style(design.ClipboardPreviewKindIcon)
		ui.Text(state.name).Style(design.FilePreviewTitle)
		if !state.mtime.IsZero() {
			ui.Text(formatTime(state.mtime)).Style(design.RowMetaText)
		}
	})
	ui.ScrollView().Style(design.ClipboardPreviewScroll).Children(func() {
		ui.Column().Style(design.ClipboardPreviewContent).Children(func() {
			filePreviewVisual(state)
			filePreviewMetadata(state)
		})
	})
}

// filePreviewVisual 按类型展示图片或文本预览；其他类型显示占位说明。
func filePreviewVisual(state *filePreviewState) {
	switch state.kind {
	case filePreviewText:
		ui.Box().Style(design.ClipboardPreviewBox).Children(func() {
			ui.Text(state.text).Style(design.ClipboardPreviewText)
			if state.truncated {
				ui.Text(locales.FilePreviewTruncated()).Style(design.ClipboardPreviewPlaceholder)
			}
		})
	case filePreviewImage:
		if state.bitmap != nil {
			ui.Box().Style(design.ClipboardPreviewImageBox).Children(func() {
				ui.Image(state.bitmap).Fit(ui.Contain).Style(design.ClipboardPreviewImage)
			})
		}
	case filePreviewDirectory:
		// 目录只展示属性，不读取内容。
	default:
		ui.Box().Style(design.ClipboardPreviewBox).Children(func() {
			ui.Text(filePreviewPlaceholder(state)).Style(design.ClipboardPreviewPlaceholder)
		})
	}
}

// filePreviewMetadata 展示文件类型、大小、修改时间和完整位置。
func filePreviewMetadata(state *filePreviewState) {
	ui.Column().Style(design.ClipboardPreviewContent).Children(func() {
		ui.Text(locales.FilePreviewProperties()).Style(design.ClipboardSectionLabel)
		clipboardMetaRow(locales.FilePreviewType(), filePreviewTypeLabel(state))
		if !state.isDirectory() {
			value := "—"
			if state.size >= 0 {
				value = formatSize(state.size)
			}
			clipboardMetaRow(locales.ClipboardSize(), value)
		}
		if !state.mtime.IsZero() {
			clipboardMetaRow(locales.FilePreviewModified(), formatTime(state.mtime))
		}
		clipboardMetaRow(locales.FilePreviewLocation(), state.path)
	})
}

func (state *filePreviewState) isDirectory() bool {
	return state.kind == filePreviewDirectory
}

func filePreviewPlaceholder(state *filePreviewState) string {
	switch state.kind {
	case filePreviewMissing:
		return locales.ClipboardFileMissing()
	case filePreviewBinary:
		return locales.FilePreviewBinary()
	case filePreviewRemote:
		return locales.FilePreviewRemote()
	case filePreviewUnavailable:
		return locales.FilePreviewUnavailable()
	default:
		if state.loading {
			return locales.FilePreviewLoading()
		}
		return locales.FilePreviewUnavailable()
	}
}

func filePreviewIcon(state *filePreviewState) *ui.SVG {
	if state.isDirectory() {
		return icons.Folder
	}
	if state.kind == filePreviewImage || isPreviewImagePath(state.path) {
		return icons.Image
	}
	return icons.Files
}

func filePreviewTypeLabel(state *filePreviewState) string {
	if state.isDirectory() {
		return locales.FilePreviewTypeFolder()
	}
	ext := strings.TrimPrefix(filepath.Ext(state.path), ".")
	if ext == "" {
		return locales.FilePreviewTypeGeneric()
	}
	return locales.FilePreviewTypeValue(strings.ToUpper(ext))
}

// inspectFilePreview 读取文件属性并按需读取文本开头或解码图片。它只在
// 后台 goroutine 里调用，不读写界面信号；网络路径和超大文件只返回属性。
func inspectFilePreview(path, name string, fallbackSize int64, fallbackMTime time.Time) *filePreviewState {
	state := &filePreviewState{
		path:  path,
		name:  name,
		size:  fallbackSize,
		mtime: fallbackMTime,
	}
	if isNetworkPreviewPath(path) {
		state.kind = filePreviewRemote
		return state
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			state.kind = filePreviewMissing
		} else {
			state.kind = filePreviewUnavailable
		}
		return state
	}
	state.size = info.Size()
	state.mtime = info.ModTime()
	if info.IsDir() {
		state.kind = filePreviewDirectory
		return state
	}
	if isPreviewImagePath(path) {
		if state.size > filePreviewImageBytes {
			state.kind = filePreviewUnavailable
			return state
		}
		data, err := os.ReadFile(path)
		if err != nil {
			state.kind = filePreviewUnavailable
			return state
		}
		bitmap, err := ui.DecodeBitmapScaled(data, design.ClipboardPreviewSide)
		if err != nil {
			state.kind = filePreviewUnavailable
			return state
		}
		state.kind = filePreviewImage
		state.bitmap = bitmap
		return state
	}
	file, err := os.Open(path)
	if err != nil {
		state.kind = filePreviewUnavailable
		return state
	}
	defer file.Close()
	sample, err := io.ReadAll(io.LimitReader(file, filePreviewTextBytes))
	if err != nil {
		state.kind = filePreviewUnavailable
		return state
	}
	state.truncated = info.Size() > int64(len(sample))
	sample = bytes.TrimPrefix(sample, []byte{0xEF, 0xBB, 0xBF})
	if looksBinary(sample) {
		state.kind = filePreviewBinary
		return state
	}
	if !utf8.Valid(sample) {
		sample = trimIncompleteUTF8(sample)
		if !utf8.Valid(sample) {
			state.kind = filePreviewBinary
			return state
		}
	}
	state.kind = filePreviewText
	state.text = string(sample)
	return state
}

// isPreviewImagePath 只把 MyGo 能解码的图片格式当作图片预览；其他格式
// 按普通文件处理。
func isPreviewImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	default:
		return false
	}
}

// isNetworkPreviewPath 报告路径是否是网络路径；本地扩展路径 `\\?\` 不算。
func isNetworkPreviewPath(path string) bool {
	if strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `//?/`) {
		return false
	}
	return strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//")
}

// looksBinary 通过 NUL 字节和控制字符比例判断二进制内容。
func looksBinary(sample []byte) bool {
	if len(sample) == 0 {
		return false
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	control := 0
	for _, b := range sample {
		switch {
		case b == 0x7f:
			control++
		case b < 0x20 && b != '\n' && b != '\r' && b != '\t' && b != '\f' && b != '\b':
			control++
		}
	}
	return control*10 > len(sample)
}

// trimIncompleteUTF8 去掉样本末尾被截断的不完整 UTF-8 字符（最多 3 字节），
// 避免读取上限刚好切在多字节字符中间时把文本误判为二进制。
func trimIncompleteUTF8(sample []byte) []byte {
	for cut := 1; cut <= utf8.UTFMax && cut < len(sample); cut++ {
		if utf8.Valid(sample[:len(sample)-cut]) {
			return sample[:len(sample)-cut]
		}
	}
	return sample
}
