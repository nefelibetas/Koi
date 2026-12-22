package windows

import (
	"runtime"
	"testing"
)

func TestMatchTiersAndZOrder(t *testing.T) {
	list := []Window{
		{Handle: 1, Title: "Notes", Process: "notepad.exe"},
		{Handle: 2, Title: "Note", Process: "x.exe"},
		{Handle: 3, Title: "My Note App", Process: "y.exe"},
		{Handle: 4, Title: "Other", Process: "note.exe"},
	}
	matched := Match(list, "note")
	if len(matched) != 4 {
		t.Fatalf("matched = %+v", matched)
	}
	// 完全匹配（标题 / 进程名去扩展名）保持 Z 顺序，其次前缀，再其次包含。
	want := []uintptr{2, 4, 1, 3}
	for i := range want {
		if matched[i].Handle != want[i] {
			t.Fatalf("match order = %+v, want handles %v", matched, want)
		}
	}

	// 大小写不敏感。
	if got := Match(list, "NOTEPAD"); len(got) != 1 || got[0].Handle != 1 {
		t.Fatalf("case-insensitive match = %+v", got)
	}

	// 空查询保持原 Z 顺序和内容。
	if got := Match(list, "  "); len(got) != len(list) || got[0].Handle != 1 || got[3].Handle != 4 {
		t.Fatalf("empty query = %+v", got)
	}
	if got := Match(nil, "x"); got != nil {
		t.Fatalf("nil list match = %+v", got)
	}
	if got := Match(list, "missing"); got != nil {
		t.Fatalf("missing match = %+v", got)
	}
}

func TestListWindowsOnly(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("window enumeration requires Windows")
	}
	// 空列表时也必须能正常返回（不强制要求桌面一定打开窗口）。
	list, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	seen := make(map[uintptr]bool, len(list))
	for _, window := range list {
		if window.Handle == 0 || window.Title == "" {
			t.Fatalf("invalid window entry: %+v", window)
		}
		if window.ProcessID == 0 || window.ProcessID == ownProcessID {
			t.Fatalf("own or invalid process window returned: %+v", window)
		}
		if seen[window.Handle] {
			t.Fatalf("duplicate window handle: %+v", window)
		}
		seen[window.Handle] = true
	}
}

func TestActivateRejectsInvalidHandle(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("window activation requires Windows")
	}
	if err := Activate(0); err == nil {
		t.Fatal("Activate(0) returned nil")
	}
	// 不存在的句柄应返回错误，而不是尝试切换窗口。
	if err := Activate(0x7ffffff0); err == nil {
		t.Fatal("Activate(bogus) returned nil")
	}
}
