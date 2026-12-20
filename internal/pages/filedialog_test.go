package pages

import (
	"testing"

	"koi/internal/design"
	"koi/internal/files"

	"github.com/egoist/mygo/ui"
)

func TestFileDialogPaneKeyboardNavigation(t *testing.T) {
	loading := ui.NewSignal(false)
	filesError := ui.NewSignal("")
	var activated files.Result
	activations := 0
	escapes := 0
	pane := NewFileDialogPane(FileDialogPaneOptions{
		FilesLoading: loading,
		FilesError:   filesError,
		OnActivate: func(result files.Result) {
			activated = result
			activations++
		},
		OnEscape: func() { escapes++ },
	})
	tt := ui.NewTester(func() { pane.View() }, 480, 320)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("搜索文件或文件夹"); err != nil {
		t.Fatal(err)
	}
	if got, want := pane.Height(), design.FileDialogInputHeight; got != want {
		t.Fatalf("empty query height = %d, want %d", got, want)
	}

	tt.Type("not-a-file")
	tt.Frame()
	if got := pane.QuerySignal().Peek(); got != "not-a-file" {
		t.Fatalf("query = %q", got)
	}
	if got, want := pane.Height(), design.FileDialogInputHeight+design.FileDialogDividerHeight+design.FileDialogStatusHeight+design.FileDialogPanelPaddingBottom; got != want {
		t.Fatalf("no-result height = %d, want %d", got, want)
	}

	results := []files.Result{
		{Name: "docs", Path: `C:\work\docs`, IsDir: true},
		{Name: "report.txt", Path: `C:\work\report.txt`, IsDir: false},
	}
	pane.SetResults(results, false)
	tt.Frame()
	wantHeight := design.FileDialogInputHeight + design.FileDialogDividerHeight + design.FileDialogPanelPaddingBottom + 2*design.FileDialogResultHeight
	if got := pane.Height(); got != wantHeight {
		t.Fatalf("results height = %d, want %d", got, wantHeight)
	}
	if selected, ok := pane.SelectedResult(); !ok || selected.Path != results[0].Path {
		t.Fatalf("initial selection = %+v, %v", selected, ok)
	}

	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if activations != 1 || activated.Path != results[1].Path {
		t.Fatalf("activated = %+v, count=%d", activated, activations)
	}

	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if activations != 2 || activated.Path != results[0].Path {
		t.Fatalf("clamped activation = %+v, count=%d", activated, activations)
	}

	// Escape 先清空查询和结果；查询为空时再交给 app 把焦点还给对话框。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := pane.QuerySignal().Peek(); got != "" {
		t.Fatalf("after first escape query = %q", got)
	}
	if _, ok := pane.SelectedResult(); ok {
		t.Fatal("selection survived reset")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if escapes != 1 {
		t.Fatalf("escape callback count = %d", escapes)
	}

	if untracked := tt.Untracked(); len(untracked) != 0 {
		t.Fatalf("untracked reads: %v", untracked)
	}
	if effects := tt.StaticEffects(); len(effects) != 0 {
		t.Fatalf("static effects: %v", effects)
	}
}

func TestFileDialogPaneStatusAndSelection(t *testing.T) {
	loading := ui.NewSignal(true)
	filesError := ui.NewSignal("")
	pane := NewFileDialogPane(FileDialogPaneOptions{
		FilesLoading: loading,
		FilesError:   filesError,
	})
	tt := ui.NewTester(func() { pane.View() }, 480, 320)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("搜索文件或文件夹"); err != nil {
		t.Fatal(err)
	}
	tt.Type("a")
	tt.Frame()
	statusHeight := design.FileDialogInputHeight + design.FileDialogDividerHeight + design.FileDialogStatusHeight + design.FileDialogPanelPaddingBottom
	if got := pane.Height(); got != statusHeight {
		t.Fatalf("loading height = %d, want %d", got, statusHeight)
	}
	loading.Set(false)
	filesError.Set(files.ErrorAccessDenied)
	tt.Frame()
	if got := pane.Height(); got != statusHeight {
		t.Fatalf("error height = %d, want %d", got, statusHeight)
	}

	// 索引更新后同一查询的新结果保留仍在列表中的选中项。
	results := []files.Result{
		{Name: "alpha", Path: `C:\alpha`, IsDir: true},
		{Name: "apricot", Path: `C:\apricot`, IsDir: true},
	}
	pane.SetResults(results, false)
	tt.Frame()
	pane.move(1)
	tt.Frame()
	pane.SetResults(results, false)
	if selected, ok := pane.SelectedResult(); !ok || selected.Path != results[1].Path {
		t.Fatalf("selection after refresh = %+v, %v", selected, ok)
	}
	pane.SetResults(results[:1], false)
	if selected, ok := pane.SelectedResult(); !ok || selected.Path != results[0].Path {
		t.Fatalf("selection after removal = %+v, %v", selected, ok)
	}
}

func TestFileDialogPaneResultClickKeepsKeyboardFocus(t *testing.T) {
	loading := ui.NewSignal(false)
	filesError := ui.NewSignal("")
	activations := 0
	activated := files.Result{}
	pane := NewFileDialogPane(FileDialogPaneOptions{
		FilesLoading: loading,
		FilesError:   filesError,
		OnActivate: func(result files.Result) {
			activations++
			activated = result
		},
	})
	tt := ui.NewTester(func() { pane.View() }, 480, 320)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("搜索文件或文件夹"); err != nil {
		t.Fatal(err)
	}
	tt.Type("report")
	tt.Frame()
	results := []files.Result{
		{Name: "report.txt", Path: `C:\work\report.txt`},
		{Name: "report-final.txt", Path: `C:\work\final\report-final.txt`},
	}
	pane.SetResults(results, false)
	tt.Frame()
	if !tt.Focused("搜索文件或文件夹") {
		t.Fatal("input lost focus before click")
	}

	// 点击结果行和输入栏图标不应把焦点从输入框拿走；直到 Enter 仍只用键盘确认。
	resultY := float32(design.FileDialogInputHeight+design.FileDialogDividerHeight) + float32(design.FileDialogResultHeight)/2
	tt.ClickAt(ui.Point{X: 200, Y: resultY})
	if !tt.Focused("搜索文件或文件夹") {
		t.Fatal("clicking a result row took focus away from the input")
	}
	tt.ClickAt(ui.Point{X: 12, Y: design.FileDialogInputHeight / 2})
	if !tt.Focused("搜索文件或文件夹") {
		t.Fatal("clicking the search icon took focus away from the input")
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if activations != 1 || activated.Path != results[1].Path {
		t.Fatalf("activated = %+v, count = %d, want %q once", activated, activations, results[1].Path)
	}
}

func TestFileDialogPanePaginationAndIcons(t *testing.T) {
	loading := ui.NewSignal(false)
	filesError := ui.NewSignal("")
	items := make([]files.Result, 0, 40)
	for i := range 20 {
		items = append(items, files.Result{Name: "item" + string(rune('a'+i)), Path: `C:\work\item` + string(rune('a'+i))})
	}
	iconSignals := map[string]*ui.Signal[ui.ImageSource]{}
	iconCalls := 0
	loadMoreCalls := 0
	var pane *FileDialogPane
	pane = NewFileDialogPane(FileDialogPaneOptions{
		FilesLoading: loading,
		FilesError:   filesError,
		Icon: func(path string) *ui.Signal[ui.ImageSource] {
			iconCalls++
			sig, ok := iconSignals[path]
			if !ok {
				sig = ui.NewSignal[ui.ImageSource](nil)
				iconSignals[path] = sig
			}
			return sig
		},
		OnLoadMore: func() {
			loadMoreCalls++
			for i := len(items); i < 40; i++ {
				items = append(items, files.Result{Name: "item" + string(rune('a'+i)), Path: `C:\work\item` + string(rune('a'+i))})
			}
			pane.SetResults(items, false)
		},
	})
	tt := ui.NewTester(func() { pane.View() }, 480, 360)
	defer tt.Close()
	tt.SetLocale("zh-Hans")
	if err := tt.Focus("搜索文件或文件夹"); err != nil {
		t.Fatal(err)
	}
	tt.Type("item")
	tt.Frame()
	pane.SetResults(items, true)
	tt.Frame()
	wantHeight := design.FileDialogInputHeight + design.FileDialogDividerHeight + design.FileDialogPanelPaddingBottom + design.FileDialogMaxVisibleResults*design.FileDialogResultHeight
	if got := pane.Height(); got != wantHeight {
		t.Fatalf("height = %d, want %d", got, wantHeight)
	}
	if got := len(pane.visible.Peek()); got != design.FileDialogMaxVisibleResults {
		t.Fatalf("visible count = %d, want %d", got, design.FileDialogMaxVisibleResults)
	}
	if pane.visible.Peek()[0].Path != items[0].Path {
		t.Fatalf("initial visible start = %q", pane.visible.Peek()[0].Path)
	}
	if iconCalls < design.FileDialogMaxVisibleResults {
		t.Fatalf("icon calls = %d, want at least %d", iconCalls, design.FileDialogMaxVisibleResults)
	}

	for range design.FileDialogSearchBatch - design.FileDialogLoadMoreThreshold {
		tt.Key(0, ui.KeyDown)
	}
	tt.Frame()
	if loadMoreCalls != 1 {
		t.Fatalf("load more calls = %d, want 1", loadMoreCalls)
	}
	if selected, ok := pane.SelectedResult(); !ok || selected.Path != items[18].Path {
		t.Fatalf("selected = %+v, %v, want index 18", selected, ok)
	}
	visible := pane.visible.Peek()
	if len(visible) != design.FileDialogMaxVisibleResults || visible[0].Path != items[13].Path || visible[5].Path != items[18].Path {
		t.Fatalf("visible window = %+v", visible)
	}
	if untracked := tt.Untracked(); len(untracked) != 0 {
		t.Fatalf("untracked reads: %v", untracked)
	}
	if effects := tt.StaticEffects(); len(effects) != 0 {
		t.Fatalf("static effects: %v", effects)
	}
}
