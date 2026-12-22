package app

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"

	"koi/internal/files"
	"koi/internal/launcher"
)

// storedSettings 是 settings.json 的全部用户配置。
type storedSettings struct {
	// IgnoreRules 是文件搜索的忽略路径列表及各自启用状态；nil 表示从未
	// 保存过，调用方会填入内置默认清单；空切片表示用户已删除全部条目。
	IgnoreRules []files.IgnoreRule `json:"ignorePaths"`
	// IgnoreRulesVersion 记录内置忽略规则清单已并入的版本，用于把新增的
	// 内置项并入旧设置一次；缺少该字段的旧设置为 0。
	IgnoreRulesVersion int `json:"ignoreRulesVersion,omitempty"`
	// SearchEngine 是默认搜索引擎的 Id；空字符串表示使用内置默认值。
	SearchEngine string `json:"searchEngine,omitempty"`
	// DeletedEngines 记录被用户删除的内置搜索引擎 Id，启动时过滤掉。
	DeletedEngines []string `json:"deletedEngines,omitempty"`
	// Shortcut 是唤出启动器的全局快捷键加速键；nil 表示从未保存过，使用
	// 默认快捷键；指向空字符串表示用户清除了快捷键，不再注册全局热键。
	Shortcut *string `json:"shortcut,omitempty"`
	// HomeLayout 是主页根页面的显示形式：list（默认）或 grid。
	HomeLayout launcher.HomeLayout `json:"homeLayout,omitempty"`
	// HomeOrder 是主页项（书签与动作项）的持久化 ItemId 顺序。
	HomeOrder []string `json:"homeOrder,omitempty"`
	// DisableFileDialogSearch 关闭系统文件选择框下方的搜索浮层。
	DisableFileDialogSearch bool `json:"disableFileDialogSearch,omitempty"`
	// PersistClipboard 把剪贴板历史用 Windows DPAPI 加密保存到磁盘，默认关闭。
	PersistClipboard bool `json:"persistClipboard,omitempty"`
}

func settingsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Koi", "settings.json")
}

// loadSettings 读取用户设置；文件不存在或损坏时返回零值，忽略路径保持 nil
// 以便调用方填入内置默认清单，默认搜索引擎使用内置默认值。
func loadSettings() storedSettings {
	data, err := os.ReadFile(settingsFile())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Print("read settings: ", err)
		}
		return storedSettings{}
	}
	var settings storedSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		log.Print("parse settings: ", err)
		return storedSettings{}
	}
	return settings
}

// saveSettings 把完整用户配置写回 settings.json。
func saveSettings(settings storedSettings) {
	data, err := json.MarshalIndent(settings, "", "\t")
	if err != nil {
		log.Print("encode settings: ", err)
		return
	}
	path := settingsFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Print("create settings directory: ", err)
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Print("write settings: ", err)
	}
}
