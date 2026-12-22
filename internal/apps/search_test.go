package apps

import (
	"testing"

	"koi/internal/launcher"

	"github.com/egoist/mygo"
)

func TestSearchAppsPinyin(t *testing.T) {
	installed := []mygo.InstalledApp{
		{Name: "微信", ID: "wechat", Path: `C:\WeChat.exe`},
		{Name: "微信输入法", ID: "wechat-ime", Path: `C:\WeChatIME.exe`},
		{Name: "QQ音乐", ID: "qqmusic", Path: `C:\QQMusic.exe`},
		{Name: "长沙银行", ID: "changsha", Path: `C:\Changsha.exe`},
		{Name: "重庆银行", ID: "chongqing", Path: `C:\Chongqing.exe`},
		{Name: "Visual Studio Code", ID: "vscode", Path: `C:\Code.exe`},
	}
	catalog := New(nil, nil)
	catalog.Apps.Set(installed)
	catalog.index, catalog.appsByID = buildIndex(installed)

	cases := []struct {
		query string
		first string
	}{
		{"weix", "wechat"},
		{"wx", "wechat"},
		{"weixin", "wechat"},
		{"qqyy", "qqmusic"},
		{"changsha", "changsha"},
		{"chongqing", "chongqing"},
		{"vsc", "vscode"},
		{"vs code", "vscode"},
	}
	for _, test := range cases {
		items := catalog.Search(test.query)
		if len(items) == 0 || items[0].Id != launcher.ItemId("app:"+test.first) {
			t.Fatalf("Search(%q) = %+v, want first app:%s", test.query, items, test.first)
		}
	}

	// 条目要带回名称和图标键，供 ContentPane 渲染。
	items := catalog.Search("weix")
	if items[0].Name != "微信" || items[0].IconKey != `C:\WeChat.exe` || items[0].Size != -1 {
		t.Fatalf("item = %+v", items[0])
	}
	if app, ok := catalog.App(items[0].Id); !ok || app.ID != "wechat" {
		t.Fatalf("App(%q) = %+v %v", items[0].Id, app, ok)
	}
}

func TestSearchRankedWithinSameScore(t *testing.T) {
	installed := []mygo.InstalledApp{
		{Name: "Report", ID: "exact", Path: `C:\Exact.exe`},
		{Name: "Report Viewer", ID: "viewer", Path: `C:\Viewer.exe`},
		{Name: "Report Maker", ID: "maker", Path: `C:\Maker.exe`},
		{Name: "Other Report", ID: "other", Path: `C:\Other.exe`},
	}
	catalog := New(nil, nil)
	catalog.Apps.Set(installed)
	catalog.index, catalog.appsByID = buildIndex(installed)

	ranks := map[launcher.ItemId]int64{
		"app:other":  1000, // 包含匹配，热度再高也不能排到前缀匹配前
		"app:viewer": 10,
		"app:maker":  50,
		"app:exact":  1, // 精确匹配，热度再低也排在前缀匹配前
	}
	score := func(id launcher.ItemId) int64 { return ranks[id] }
	items := catalog.SearchRanked("report", score)
	want := []launcher.ItemId{"app:exact", "app:maker", "app:viewer", "app:other"}
	if len(items) != len(want) {
		t.Fatalf("items = %+v", items)
	}
	for i := range want {
		if items[i].Id != want[i] {
			t.Fatalf("items = %+v, want ids %v", items, want)
		}
	}

	// 没有热度时保持原匹配顺序（同层按安装列表顺序）。
	plain := catalog.Search("report")
	plainWant := []launcher.ItemId{"app:exact", "app:viewer", "app:maker", "app:other"}
	for i := range plainWant {
		if plain[i].Id != plainWant[i] {
			t.Fatalf("plain order = %+v, want ids %v", plain, plainWant)
		}
	}
}

func TestSearchAppsModesAndEmpty(t *testing.T) {
	installed := []mygo.InstalledApp{{Name: "微信", ID: "wechat", Path: `C:\WeChat.exe`}}
	catalog := New(nil, nil)
	catalog.Apps.Set(installed)
	catalog.index, catalog.appsByID = buildIndex(installed)

	for _, query := range []string{"", "  "} {
		got := catalog.Search(query)
		if len(got) != 1 || got[0].Id != "app:wechat" {
			t.Fatalf("empty query %q = %+v, want all apps", query, got)
		}
	}
	if got := catalog.Search("不存在"); got != nil {
		t.Fatalf("no match = %+v", got)
	}
	// 索引尚未建立时不应 panic，也不应返回旧结果。
	catalog.index = nil
	if got := catalog.Search("weix"); got != nil {
		t.Fatalf("missing index = %+v", got)
	}
}
