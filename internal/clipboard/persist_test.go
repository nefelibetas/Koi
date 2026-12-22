package clipboard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
)

func textEntry(text string) Entry {
	at := time.Unix(1700000000, 0)
	return Entry{
		ID:         "1",
		CapturedAt: at,
		Kind:       KindText,
		Items: []Item{{
			Representations: []Representation{{Format: transfer.Text, Data: []byte(text)}},
		}},
		Formats:   []FormatInfo{{Format: transfer.Text, Size: len(text)}},
		TotalSize: int64(len(text)),
	}
}

func TestSaveLoadHistoryEncrypted(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI persistence requires Windows")
	}
	path := filepath.Join(t.TempDir(), "Koi", "clipboard.dat")
	filesEntry := Entry{
		ID:         "3",
		CapturedAt: time.Unix(1700000300, 0),
		Kind:       KindFiles,
		Items: []Item{{
			Representations: []Representation{{Format: transfer.FileList, Data: []byte("path-data")}},
		}},
		Files:     []FileInfo{{Path: `C:\Docs\a.txt`, Name: "a.txt", Size: 12}},
		Formats:   []FormatInfo{{Format: transfer.FileList, Size: 9}},
		TotalSize: 9,
	}
	imageEntry := Entry{
		ID:          "2",
		CapturedAt:  time.Unix(1700000200, 0),
		Kind:        KindImage,
		Items:       []Item{{Representations: []Representation{{Format: transfer.PNG, Data: []byte("image-bytes")}}}},
		ImageWidth:  8,
		ImageHeight: 8,
		ImageSize:   11,
		Formats:     []FormatInfo{{Format: transfer.PNG, Size: 11}},
		TotalSize:   11,
	}
	otherEntry := Entry{
		ID:         "4",
		CapturedAt: time.Unix(1700000400, 0),
		Kind:       KindOther,
		Items: []Item{{
			Representations: []Representation{{Format: transfer.Format("application/x-custom"), Data: []byte("custom-format")}},
		}},
	}
	entries := []Entry{otherEntry, filesEntry, imageEntry, textEntry("secret text")}

	if err := SaveHistory(path, entries); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, persistMagic) {
		t.Fatal("persisted file is missing magic header")
	}
	// 加密后的文件不能出现明文内容。
	if bytes.Contains(raw, []byte("secret text")) || bytes.Contains(raw, []byte(`C:\Docs\a.txt`)) {
		t.Fatal("persisted file contains plaintext")
	}

	loaded, err := LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 3 {
		t.Fatalf("loaded %d entries, want 3 (KindOther skipped)", len(loaded))
	}
	if loaded[0].Kind != KindFiles || loaded[0].Files[0].Path != `C:\Docs\a.txt` {
		t.Fatalf("files entry = %+v", loaded[0])
	}
	if loaded[1].Kind != KindImage || loaded[1].ImageWidth != 8 || string(loaded[1].ImagePNG()) != "image-bytes" {
		t.Fatalf("image entry = %+v", loaded[1])
	}
	if loaded[2].Kind != KindText || loaded[2].Text() != "secret text" {
		t.Fatalf("text entry = %+v", loaded[2])
	}

	// 再次保存会原子替换旧文件。
	if err := SaveHistory(path, entries[:1]); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 0 {
		t.Fatalf("second save loaded %d entries, want 0", len(loaded))
	}
}

func TestLoadHistoryErrors(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI persistence requires Windows")
	}
	if entries, err := LoadHistory(filepath.Join(t.TempDir(), "missing.dat")); err != nil || entries != nil {
		t.Fatalf("missing file = %+v, %v", entries, err)
	}
	path := filepath.Join(t.TempDir(), "clipboard.dat")
	if err := os.WriteFile(path, []byte("not a clipboard file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadHistory(path); err == nil {
		t.Fatal("unrecognized file loaded without error")
	}

	// 魔数正确但密文被篡改时必须报错。
	protected, err := protect([]byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	protected[len(protected)-1] ^= 0xff
	if err := os.WriteFile(path, append(append([]byte(nil), persistMagic...), protected...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadHistory(path); err == nil {
		t.Fatal("tampered payload loaded without error")
	}
}

func TestLoadHistoryRejectsFutureVersion(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI persistence requires Windows")
	}
	payload, err := json.Marshal(persistedHistory{Version: persistVersion + 1})
	if err != nil {
		t.Fatal(err)
	}
	protected, err := protect(payload)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "clipboard.dat")
	if err := os.WriteFile(path, append(append([]byte(nil), persistMagic...), protected...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadHistory(path); err == nil {
		t.Fatal("future version loaded without error")
	}
}
