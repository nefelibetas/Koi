package app

import (
	"os"
	"path/filepath"
	"testing"

	"koi/internal/filedialog"
	"koi/internal/files"
)

func TestFileDialogTargetFolder(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sub, "report.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		result  files.Result
		want    string
		wantErr bool
	}{
		{name: "folder goes to itself", result: files.Result{Path: sub, IsDir: true}, want: sub},
		{name: "file goes to parent folder", result: files.Result{Path: file, IsDir: false}, want: sub},
		{name: "missing folder", result: files.Result{Path: filepath.Join(root, "missing"), IsDir: true}, wantErr: true},
		{name: "directory flag on file", result: files.Result{Path: file, IsDir: true}, wantErr: true},
		{name: "empty path", result: files.Result{}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fileDialogTargetFolder(tc.result)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got %q, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFileDialogOverlayWidth(t *testing.T) {
	cases := []struct {
		dialogWidth int
		workWidth   int
		want        int
	}{
		{dialogWidth: 1100, workWidth: 1920, want: 480},
		{dialogWidth: 300, workWidth: 1920, want: 276},
		{dialogWidth: 100, workWidth: 1920, want: 240},
		{dialogWidth: 1100, workWidth: 400, want: 384},
	}
	for _, tc := range cases {
		if got := fileDialogOverlayWidth(tc.dialogWidth, tc.workWidth); got != tc.want {
			t.Errorf("width(%d, %d) = %d, want %d", tc.dialogWidth, tc.workWidth, got, tc.want)
		}
	}
}

func TestFileDialogOverlayPosition(t *testing.T) {
	dialog := filedialog.DIPRect{X: 300, Y: 200, Width: 800, Height: 500}
	work := filedialog.DIPRect{X: 0, Y: 0, Width: 1920, Height: 1080}
	x, y := fileDialogOverlayPosition(dialog, work, 480, 200)
	if want := 300 + (800-480)/2; x != want {
		t.Fatalf("centered x = %d, want %d", x, want)
	}
	if want := 200 + 500 + 8; y != want {
		t.Fatalf("below y = %d, want %d", y, want)
	}

	// 底部空间不足时放到对话框上方。
	low := filedialog.DIPRect{X: 300, Y: 800, Width: 800, Height: 240}
	x, y = fileDialogOverlayPosition(low, work, 480, 200)
	if want := 800 - 8 - 200; x != 300+(800-480)/2 || y != want {
		t.Fatalf("above fallback = (%d, %d), want (%d, %d)", x, y, 300+(800-480)/2, want)
	}
}
