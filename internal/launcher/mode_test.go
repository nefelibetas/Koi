package launcher

import "testing"

func TestWindowModeAndIds(t *testing.T) {
	if !(PageState{Kind: PageWindows}).IsExplicitMode() {
		t.Fatal("PageWindows should be an explicit mode")
	}
	found := false
	for _, mode := range AllModes {
		if mode == PageWindows {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("AllModes missing PageWindows: %v", AllModes)
	}
	if ModeIcon(PageWindows) == nil {
		t.Fatal("ModeIcon(PageWindows) is nil")
	}
	if !(PageState{Kind: PageTools}).IsExplicitMode() || ModeIcon(PageTools) == nil {
		t.Fatal("PageTools should be an explicit mode with an icon")
	}
	foundTools := false
	for _, item := range ActionItems() {
		if item.Id == ActionModeId(PageTools) {
			foundTools = true
		}
	}
	if !foundTools {
		t.Fatal("ActionItems missing Tools action")
	}

	id := WindowId(0x1234abcd)
	if id != "window:1234abcd" {
		t.Fatalf("WindowId = %q", id)
	}
	handle, ok := ParseWindowId(id)
	if !ok || handle != 0x1234abcd {
		t.Fatalf("ParseWindowId(%q) = %x, %v", id, handle, ok)
	}
	for _, invalid := range []ItemId{"", "window:", "window:0", "window:zz", "app:1234"} {
		if _, ok := ParseWindowId(invalid); ok {
			t.Fatalf("ParseWindowId(%q) succeeded", invalid)
		}
	}
}
