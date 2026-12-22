package clipboard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// 持久化文件以 8 字节魔数开头，后面是用 Windows DPAPI 当前用户范围加密的
// JSON 负载。
var persistMagic = []byte("KOICLIP1")

const persistVersion = 1

type persistedHistory struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// persistableKind 报告条目类型是否允许落盘。只保存文本、图片和文件列表；
// 其他自定义格式不持久化，避免把无法识别的二进制内容写到磁盘。
func persistableKind(kind Kind) bool {
	switch kind {
	case KindText, KindImage, KindFiles:
		return true
	default:
		return false
	}
}

// SaveHistory 把剪贴板历史（最新的在前）加密写入 path。写入先落到同目录
// 临时文件再原子替换，避免中途崩溃留下半截文件。
func SaveHistory(path string, entries []Entry) error {
	if path == "" {
		return nil
	}
	kept := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if persistableKind(entry.Kind) {
			kept = append(kept, entry)
		}
	}
	payload, err := json.Marshal(persistedHistory{Version: persistVersion, Entries: kept})
	if err != nil {
		return err
	}
	protected, err := protect(payload)
	if err != nil {
		return err
	}
	data := make([]byte, 0, len(persistMagic)+len(protected))
	data = append(data, persistMagic...)
	data = append(data, protected...)

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".clipboard-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// LoadHistory 读取并解密剪贴板历史，返回保存时的顺序（最新的在前）。
// 文件不存在时返回 nil, nil；文件损坏或无法解密时返回错误。
func LoadHistory(path string) ([]Entry, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if len(data) < len(persistMagic) || !bytes.Equal(data[:len(persistMagic)], persistMagic) {
		return nil, errors.New("clipboard history: unrecognized file format")
	}
	payload, err := unprotect(data[len(persistMagic):])
	if err != nil {
		return nil, fmt.Errorf("clipboard history: %w", err)
	}
	var stored persistedHistory
	if err := json.Unmarshal(payload, &stored); err != nil {
		return nil, fmt.Errorf("clipboard history: %w", err)
	}
	if stored.Version != persistVersion {
		return nil, fmt.Errorf("clipboard history: unsupported version %d", stored.Version)
	}
	entries := make([]Entry, 0, len(stored.Entries))
	for _, entry := range stored.Entries {
		if persistableKind(entry.Kind) {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}
