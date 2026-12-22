package launcher

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCalculatorTool(t *testing.T) {
	now := time.Now()
	cases := []struct {
		query string
		want  string
	}{
		{"=2*(3+4)", "14"},
		{"= 2 * (3 + 4)", "14"},
		{"=0.1+0.2", "0.3"},
		{"=10/4", "2.5"},
		{"=1/3", "0.333333333333"},
		{"=7%3", "1"},
		{"=-(2+3)*2", "-10"},
		{"=(1+2)*(3+4)", "21"},
		{"=5-8", "-3"},
	}
	for _, tc := range cases {
		items := ToolItems(tc.query, now)
		if len(items) != 1 || items[0].Name != tc.want || items[0].CopyText != tc.want || items[0].Size != -1 {
			t.Fatalf("ToolItems(%q) = %+v, want %q", tc.query, items, tc.want)
		}
	}
	for _, query := range []string{
		"=", "=   ", "=2+", "=*3", "=1/0", "=1%0", "=(1+2", "=1+2)",
		"=abc", "=report.pdf", "=2 3", "=1..2", "=.",
	} {
		if items := ToolItems(query, now); len(items) != 0 {
			t.Fatalf("ToolItems(%q) = %+v, want nil", query, items)
		}
	}
}

func TestTimestampTool(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 34, 56, 789_000_000, time.Local)
	items := ToolItems("ts", now)
	if len(items) != 2 {
		t.Fatalf("ts items = %+v", items)
	}
	if items[0].CopyText != itoa64(now.Unix()) || items[1].CopyText != itoa64(now.UnixMilli()) {
		t.Fatalf("ts copy values = %q, %q", items[0].CopyText, items[1].CopyText)
	}
	if !strings.Contains(items[0].Name, items[0].CopyText) || !strings.Contains(items[1].Name, items[1].CopyText) {
		t.Fatalf("ts names = %q, %q", items[0].Name, items[1].Name)
	}

	seconds := time.Date(2025, 12, 22, 12, 0, 0, 0, time.Local)
	items = ToolItems("ts "+itoa64(seconds.Unix()), now)
	want := seconds.Format("2006-01-02 15:04:05")
	if len(items) != 1 || items[0].Name != want || items[0].CopyText != want {
		t.Fatalf("seconds conversion = %+v, want %q", items, want)
	}

	millis := seconds.Add(123 * time.Millisecond)
	items = ToolItems("ts "+itoa64(millis.UnixMilli()), now)
	if len(items) != 1 || items[0].CopyText != millis.Format("2006-01-02 15:04:05") {
		t.Fatalf("millis conversion = %+v", items)
	}

	items = ToolItems("ts 2026-12-22 12:00", now)
	if len(items) != 1 || items[0].CopyText != itoa64(seconds.AddDate(1, 0, 0).Unix()) {
		t.Fatalf("date conversion = %+v", items)
	}

	for _, query := range []string{"ts notadate", "ts 2026-13-40", "ts -", "tssomething"} {
		if items := ToolItems(query, now); len(items) != 0 {
			t.Fatalf("ToolItems(%q) = %+v, want nil", query, items)
		}
	}
}

func itoa64(value int64) string {
	return strconv.FormatInt(value, 10)
}

func TestBase64Tool(t *testing.T) {
	now := time.Now()
	items := ToolItems("b64 hello", now)
	if len(items) != 1 || items[0].CopyText != "aGVsbG8=" || items[0].Name != "aGVsbG8=" {
		t.Fatalf("encode = %+v", items)
	}
	items = ToolItems("b64 -d aGVsbG8=", now)
	if len(items) != 1 || items[0].CopyText != "hello" || items[0].Name != "hello" {
		t.Fatalf("decode = %+v", items)
	}
	items = ToolItems("b64 -d aGVsbG8", now)
	if len(items) != 1 || items[0].CopyText != "hello" {
		t.Fatalf("decode unpadded = %+v", items)
	}
	items = ToolItems("b64 -d aGVsbG8Kd29ybGQ=", now)
	if len(items) != 1 || items[0].CopyText != "hello\nworld" || items[0].Name != "hello world" {
		t.Fatalf("decode multiline = %+v", items)
	}
	for _, query := range []string{"b64", "b64 -d", "b64 -d !!!", "b64hello", "b64 -d /w=="} {
		if items := ToolItems(query, now); len(items) != 0 {
			t.Fatalf("ToolItems(%q) = %+v, want nil", query, items)
		}
	}
}

func TestUUIDTool(t *testing.T) {
	items := ToolItems("uuid", time.Now())
	if len(items) != 1 || items[0].CopyText != items[0].Name {
		t.Fatalf("uuid = %+v", items)
	}
	pattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !pattern.MatchString(items[0].Name) {
		t.Fatalf("uuid format = %q", items[0].Name)
	}
	if items := ToolItems("uuid extra", time.Now()); len(items) != 0 {
		t.Fatalf("uuid with extra = %+v", items)
	}
}

func TestHashTool(t *testing.T) {
	now := time.Now()
	sha256Sum := sha256.Sum256([]byte("hello"))
	sha1Sum := sha1.Sum([]byte("hello"))
	md5Sum := md5.Sum([]byte("hello"))
	cases := []struct {
		query string
		want  string
	}{
		{"hash hello", hex.EncodeToString(sha256Sum[:])},
		{"sha256 hello", hex.EncodeToString(sha256Sum[:])},
		{"sha1 hello", hex.EncodeToString(sha1Sum[:])},
		{"md5 hello", hex.EncodeToString(md5Sum[:])},
	}
	for _, tc := range cases {
		items := ToolItems(tc.query, now)
		if len(items) != 1 || items[0].CopyText != tc.want || items[0].Name != tc.want {
			t.Fatalf("ToolItems(%q) = %+v, want %q", tc.query, items, tc.want)
		}
	}
	for _, query := range []string{"hash", "hash ", "md5", "sha1", "sha256", "md5 ", "sha1 ", "sha256 "} {
		if items := ToolItems(query, now); len(items) != 0 {
			t.Fatalf("ToolItems(%q) = %+v, want nil", query, items)
		}
	}
}

func TestToolFallbackToSearch(t *testing.T) {
	now := time.Now()
	for _, query := range []string{"", "   ", "report", "=report.pdf", "tsx", "uuid2", "b64x hello"} {
		if items := ToolItems(query, now); len(items) != 0 {
			t.Fatalf("ToolItems(%q) = %+v, want nil", query, items)
		}
	}
}
