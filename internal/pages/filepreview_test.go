package pages

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"koi/internal/launcher"

	"github.com/egoist/mygo/ui"
)

func writePreviewFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInspectFilePreviewKinds(t *testing.T) {
	textPath := writePreviewFile(t, "note.txt", []byte("\xef\xbb\xbfhello\nworld"))
	state := inspectFilePreview(textPath, "note.txt", 0, time.Time{})
	if state.kind != filePreviewText || state.text != "hello\nworld" || state.truncated || state.loading {
		t.Fatalf("text state = %+v", state)
	}
	if state.size != int64(len("\xef\xbb\xbfhello\nworld")) || state.mtime.IsZero() {
		t.Fatalf("text metadata = size %d mtime %v", state.size, state.mtime)
	}

	binaryPath := writePreviewFile(t, "data.bin", []byte{0x01, 0x00, 0x02, 0x03})
	if state := inspectFilePreview(binaryPath, "data.bin", 0, time.Time{}); state.kind != filePreviewBinary {
		t.Fatalf("binary kind = %v", state.kind)
	}

	dir := t.TempDir()
	if state := inspectFilePreview(dir, "folder", -1, time.Time{}); state.kind != filePreviewDirectory || !state.isDirectory() {
		t.Fatalf("dir state = %+v", state)
	}

	missing := filepath.Join(t.TempDir(), "gone.txt")
	if state := inspectFilePreview(missing, "gone.txt", 10, time.Time{}); state.kind != filePreviewMissing {
		t.Fatalf("missing kind = %v", state.kind)
	}

	remote := inspectFilePreview(`\\server\share\file.txt`, "file.txt", 10, time.Time{})
	if remote.kind != filePreviewRemote {
		t.Fatalf("remote kind = %v", remote.kind)
	}

	// 无效的图片扩展名按图片尝试解码，失败时不做文本回退。
	brokenImage := writePreviewFile(t, "broken.png", []byte("not a png"))
	if state := inspectFilePreview(brokenImage, "broken.png", 0, time.Time{}); state.kind != filePreviewUnavailable {
		t.Fatalf("broken image kind = %v", state.kind)
	}
}

func TestInspectFilePreviewImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	path := writePreviewFile(t, "pixel.PNG", buffer.Bytes())
	state := inspectFilePreview(path, "pixel.PNG", 0, time.Time{})
	if state.kind != filePreviewImage || state.bitmap == nil {
		t.Fatalf("image state = kind %v bitmap %v", state.kind, state.bitmap)
	}
}

func TestInspectFilePreviewTruncatedUTF8(t *testing.T) {
	// 让第 filePreviewTextBytes 字节落在多字节字符中间。
	content := strings.Repeat("a", filePreviewTextBytes-1) + "中尾"
	path := writePreviewFile(t, "wide.txt", []byte(content))
	state := inspectFilePreview(path, "wide.txt", 0, time.Time{})
	if state.kind != filePreviewText {
		t.Fatalf("kind = %v, want text", state.kind)
	}
	if !state.truncated {
		t.Fatal("truncated should be true")
	}
	if !utf8.ValidString(state.text) {
		t.Fatal("preview text is not valid UTF-8")
	}
	if state.text != strings.Repeat("a", filePreviewTextBytes-1) {
		t.Fatalf("text length = %d", len(state.text))
	}
}

func TestFilePreviewLoadDiscardsStaleResults(t *testing.T) {
	first := writePreviewFile(t, "first.txt", []byte("first content"))
	second := writePreviewFile(t, "second.txt", []byte("second content"))
	preview := newFilePreview()
	posts := make(chan func(), 4)
	post := func(fn func()) { posts <- fn }

	preview.load(first, "first.txt", 0, time.Time{}, post)
	preview.load(second, "second.txt", 0, time.Time{}, post)
	for range 2 {
		select {
		case fn := <-posts:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for preview load")
		}
	}
	state := preview.state.Peek()
	if state == nil || state.path != second || state.kind != filePreviewText || state.text != "second content" {
		t.Fatalf("final state = %+v", state)
	}

	// 取消后过期结果不能覆盖已清空的状态。
	preview.load(first, "first.txt", 0, time.Time{}, post)
	preview.cancel()
	select {
	case fn := <-posts:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cancelled load")
	}
	if state := preview.state.Peek(); state != nil {
		t.Fatalf("cancelled state = %+v", state)
	}
}

func TestRenderFilePreview(t *testing.T) {
	state := &filePreviewState{
		path:      `C:\Docs\readme.txt`,
		name:      "readme.txt",
		kind:      filePreviewText,
		size:      2048,
		mtime:     time.Date(2026, 12, 22, 10, 30, 0, 0, time.Local),
		text:      "hello preview",
		truncated: true,
	}
	tt := ui.NewTester(func() { renderFilePreview(state) }, 360, 520)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	for _, want := range []string{
		"readme.txt", "hello preview", "仅显示文件开头部分", "属性",
		"类型", "TXT 文件", "2.0 KB", "修改时间", "位置", `C:\Docs\readme.txt`,
	} {
		if !tt.HasText(want) {
			t.Fatalf("preview missing %q: %v", want, tt.Texts())
		}
	}

	dirState := &filePreviewState{
		path:  `C:\Docs`,
		name:  "Docs",
		kind:  filePreviewDirectory,
		mtime: time.Date(2026, 12, 22, 10, 30, 0, 0, time.Local),
	}
	ttDir := ui.NewTester(func() { renderFilePreview(dirState) }, 360, 400)
	defer ttDir.Close()
	ttDir.SetLocale("zh-Hans")
	ttDir.Frame()
	if !ttDir.HasText("文件夹") || ttDir.HasText("大小") {
		t.Fatalf("directory preview texts = %v", ttDir.Texts())
	}
}

func TestPaneFilePreviewFollowsSelectionAndVisibility(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	firstPath := writePreviewFile(t, "first.txt", []byte("first content"))
	secondPath := writePreviewFile(t, "second.txt", []byte("second content"))
	first := launcher.ContentItem{
		Id:   launcher.FileId(firstPath),
		Name: "first.txt",
		Path: firstPath,
		Size: 13,
	}
	second := launcher.ContentItem{
		Id:   launcher.FileId(secondPath),
		Name: "second.txt",
		Path: secondPath,
		Size: 14,
	}
	h.query.Set("txt")
	h.results.Set([]launcher.ContentItem{first, second})
	h.page.Set(launcher.PageState{Kind: launcher.PageFiles})
	tt.Frame()

	state := h.contentPane.filePreview.state.Peek()
	if state == nil || state.path != firstPath || !state.loading {
		t.Fatalf("initial preview state = %+v", state)
	}
	if !tt.HasText("正在加载预览…") {
		t.Fatalf("loading placeholder missing: %v", tt.Texts())
	}

	// 切换选中项后重新加载新文件。
	h.selected.Set(second.Id)
	tt.Frame()
	state = h.contentPane.filePreview.state.Peek()
	if state == nil || state.path != secondPath || !state.loading {
		t.Fatalf("selection preview state = %+v", state)
	}

	// 隐藏面板会清空预览并取消过期加载。
	tt.SetWindowHidden(true)
	tt.Frame()
	if state := h.contentPane.filePreview.state.Peek(); state != nil {
		t.Fatalf("hidden preview state = %+v", state)
	}
	// 重新显示后恢复加载。
	tt.SetWindowHidden(false)
	tt.Frame()
	state = h.contentPane.filePreview.state.Peek()
	if state == nil || state.path != secondPath {
		t.Fatalf("reshown preview state = %+v", state)
	}

	// 切到应用混合搜索时清空文件预览。
	h.page.Set(launcher.PageState{Kind: launcher.PageHomeSearch, Section: launcher.SectionApps})
	tt.Frame()
	if state := h.contentPane.filePreview.state.Peek(); state != nil {
		t.Fatalf("apps page preview state = %+v", state)
	}
}

func TestPaneFileResultWithToolHidesPreviewSplit(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	path := writePreviewFile(t, "note.txt", []byte("preview body"))
	tool := launcher.ContentItem{Id: "tool:calc:0", Name: "14", CopyText: "14", Size: -1}
	file := launcher.ContentItem{Id: launcher.FileId(path), Name: "note.txt", Path: path, Size: int64(len("preview body"))}
	h.query.Set("=1+1")
	h.results.Set([]launcher.ContentItem{tool, file})
	h.page.Set(launcher.PageState{Kind: launcher.PageFiles})
	tt.Frame()

	if got := h.selected.Peek(); got != tool.Id {
		t.Fatalf("initial selected = %q", got)
	}
	if state := h.contentPane.filePreview.state.Peek(); state != nil {
		t.Fatalf("tool selection preview = %+v", state)
	}
	if tt.HasText("正在加载预览…") {
		t.Fatalf("preview split shown for tool item: %v", tt.Texts())
	}

	// 选中文件后出现预览分栏并开始加载。
	h.selected.Set(file.Id)
	tt.Frame()
	state := h.contentPane.filePreview.state.Peek()
	if state == nil || state.path != path || !state.loading {
		t.Fatalf("file selection preview = %+v", state)
	}
	if !tt.HasText("正在加载预览…") {
		t.Fatalf("preview placeholder missing: %v", tt.Texts())
	}

	// 选回工具条目时取消预览并回到单栏。
	h.selected.Set(tool.Id)
	tt.Frame()
	if state := h.contentPane.filePreview.state.Peek(); state != nil {
		t.Fatalf("tool reselect preview = %+v", state)
	}
}

func TestPaneFilePreviewLoadedContentRendered(t *testing.T) {
	h := newPaneHarness(t, launcher.HomeLayoutList)
	tt := h.tt
	path := writePreviewFile(t, "note.txt", []byte("preview body"))
	item := launcher.ContentItem{
		Id:   launcher.FileId(path),
		Name: "note.txt",
		Path: path,
		Size: int64(len("preview body")),
	}
	h.query.Set("note")
	h.results.Set([]launcher.ContentItem{item})
	h.page.Set(launcher.PageState{Kind: launcher.PageFiles})
	// 第一帧发布加载中的状态；等待后台读取完成后第二帧应用结果。
	tt.Frame()
	deadline := time.Now().Add(2 * time.Second)
	for {
		tt.Frame()
		if state := h.contentPane.filePreview.state.Peek(); state != nil && !state.loading {
			if state.kind != filePreviewText || state.text != "preview body" {
				t.Fatalf("loaded state = %+v", state)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("preview did not finish loading")
		}
		time.Sleep(time.Millisecond)
	}
	if !tt.HasText("preview body") || !tt.HasText("TXT 文件") {
		t.Fatalf("loaded preview texts = %v", tt.Texts())
	}
}
