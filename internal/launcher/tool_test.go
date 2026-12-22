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
		arg  string
		want string
	}{
		{"2*(3+4)", "14"},
		{" 2 * (3 + 4)", "14"},
		{"0.1+0.2", "0.3"},
		{"10/4", "2.5"},
		{"1/3", "0.333333333333"},
		{"7%3", "1"},
		{"-(2+3)*2", "-10"},
		{"(1+2)*(3+4)", "21"},
		{"5-8", "-3"},
	}
	for _, tc := range cases {
		items := ToolResultItems(ToolCalc, tc.arg, now)
		if len(items) != 1 || items[0].Name != tc.want || items[0].CopyText != tc.want ||
			items[0].Size != -1 || items[0].Id != "tool:calc:0" {
			t.Fatalf("ToolResultItems(%q) = %+v, want %q", tc.arg, items, tc.want)
		}
	}
	for _, arg := range []string{
		"", "   ", "2+", "*3", "1/0", "1%0", "(1+2", "1+2)",
		"abc", "=report.pdf", "2 3", "1..2", ".",
	} {
		if items := ToolResultItems(ToolCalc, arg, now); len(items) != 0 {
			t.Fatalf("ToolResultItems(calc, %q) = %+v, want nil", arg, items)
		}
	}
}

func TestTimestampTool(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 34, 56, 789_000_000, time.Local)
	items := ToolResultItems(ToolTimestamp, "", now)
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
	items = ToolResultItems(ToolTimestamp, itoa64(seconds.Unix()), now)
	want := seconds.Format("2006-01-02 15:04:05")
	if len(items) != 1 || items[0].Name != want || items[0].CopyText != want {
		t.Fatalf("seconds conversion = %+v, want %q", items, want)
	}

	millis := seconds.Add(123 * time.Millisecond)
	items = ToolResultItems(ToolTimestamp, itoa64(millis.UnixMilli()), now)
	if len(items) != 1 || items[0].CopyText != millis.Format("2006-01-02 15:04:05") {
		t.Fatalf("millis conversion = %+v", items)
	}

	items = ToolResultItems(ToolTimestamp, "2026-12-22 12:00", now)
	if len(items) != 1 || items[0].CopyText != itoa64(seconds.AddDate(1, 0, 0).Unix()) {
		t.Fatalf("date conversion = %+v", items)
	}

	for _, arg := range []string{"notadate", "2026-13-40", "-", "tssomething"} {
		if items := ToolResultItems(ToolTimestamp, arg, now); len(items) != 0 {
			t.Fatalf("ToolResultItems(ts, %q) = %+v, want nil", arg, items)
		}
	}
}

func itoa64(value int64) string {
	return strconv.FormatInt(value, 10)
}

func TestBase64Tool(t *testing.T) {
	now := time.Now()
	items := ToolResultItems(ToolBase64, "hello", now)
	if len(items) != 1 || items[0].CopyText != "aGVsbG8=" || items[0].Name != "aGVsbG8=" {
		t.Fatalf("encode = %+v", items)
	}
	items = ToolResultItems(ToolBase64, "-d aGVsbG8=", now)
	if len(items) != 1 || items[0].CopyText != "hello" || items[0].Name != "hello" {
		t.Fatalf("decode = %+v", items)
	}
	items = ToolResultItems(ToolBase64, "-d aGVsbG8", now)
	if len(items) != 1 || items[0].CopyText != "hello" {
		t.Fatalf("decode unpadded = %+v", items)
	}
	items = ToolResultItems(ToolBase64, "-d aGVsbG8Kd29ybGQ=", now)
	if len(items) != 1 || items[0].CopyText != "hello\nworld" || items[0].Name != "hello world" {
		t.Fatalf("decode multiline = %+v", items)
	}
	for _, arg := range []string{"", "-d", "-d !!!", "-d /w=="} {
		if items := ToolResultItems(ToolBase64, arg, now); len(items) != 0 {
			t.Fatalf("ToolResultItems(b64, %q) = %+v, want nil", arg, items)
		}
	}
}

func TestUUIDTool(t *testing.T) {
	items := ToolResultItems(ToolUUID, "", time.Now())
	if len(items) != 1 || items[0].CopyText != items[0].Name {
		t.Fatalf("uuid = %+v", items)
	}
	pattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !pattern.MatchString(items[0].Name) {
		t.Fatalf("uuid format = %q", items[0].Name)
	}
	// UUID 工具不读取参数：进入工具后即使输入框里有残留文本也持续生成。
	if extra := ToolResultItems(ToolUUID, "extra", time.Now()); len(extra) != 1 || !pattern.MatchString(extra[0].Name) {
		t.Fatalf("uuid with extra = %+v", extra)
	}
}

func TestHashTool(t *testing.T) {
	now := time.Now()
	sha256Sum := sha256.Sum256([]byte("hello"))
	sha1Sum := sha1.Sum([]byte("hello"))
	md5Sum := md5.Sum([]byte("hello"))
	cases := []struct {
		arg  string
		want string
	}{
		{"hello", hex.EncodeToString(sha256Sum[:])},
		{"sha256 hello", hex.EncodeToString(sha256Sum[:])},
		{"sha1 hello", hex.EncodeToString(sha1Sum[:])},
		{"md5 hello", hex.EncodeToString(md5Sum[:])},
		{"MD5 hello", hex.EncodeToString(md5Sum[:])},
	}
	for _, tc := range cases {
		items := ToolResultItems(ToolHash, tc.arg, now)
		if len(items) != 1 || items[0].CopyText != tc.want || items[0].Name != tc.want {
			t.Fatalf("ToolResultItems(hash, %q) = %+v, want %q", tc.arg, items, tc.want)
		}
	}
	for _, arg := range []string{"", " ", "md5", "sha1 ", "sha256 "} {
		if items := ToolResultItems(ToolHash, arg, now); len(items) != 0 {
			t.Fatalf("ToolResultItems(hash, %q) = %+v, want nil", arg, items)
		}
	}
	if items := ToolResultItems("unknown", "hello", now); len(items) != 0 {
		t.Fatalf("unknown tool = %+v", items)
	}
}

func TestToolRegistryAndChoices(t *testing.T) {
	tools := Tools()
	if len(tools) != 5 {
		t.Fatalf("Tools() = %+v", tools)
	}
	wantOrder := []string{ToolCalc, ToolTimestamp, ToolBase64, ToolUUID, ToolHash}
	for i, id := range wantOrder {
		if tools[i].ID != id || tools[i].Token != id {
			t.Fatalf("tool %d = %+v, want id %q", i, tools[i], id)
		}
		if tools[i].Name == "" || tools[i].Description == "" || tools[i].Placeholder == "" || tools[i].Icon == nil {
			t.Fatalf("tool %q missing localized metadata: %+v", id, tools[i])
		}
	}

	if tool, ok := FindTool(" CALC "); !ok || tool.ID != ToolCalc {
		t.Fatalf("FindTool( CALC ) = %+v, %v", tool, ok)
	}
	if _, ok := FindTool("unknown"); ok {
		t.Fatal("FindTool(unknown) succeeded")
	}

	all := ToolChoices("")
	if len(all) != 5 {
		t.Fatalf("ToolChoices(\"\") = %+v", all)
	}
	for _, item := range all {
		if !strings.HasPrefix(string(item.Id), "toolpick:") || item.Size != -1 || item.Path == "" || item.Icon == nil {
			t.Fatalf("tool choice = %+v", item)
		}
	}
	if !strings.Contains(all[0].Path, ToolCalc) {
		t.Fatalf("tool choice path should show trigger token: %q", all[0].Path)
	}
	if got := ToolChoices(">calc"); len(got) != 1 || got[0].Id != ToolPickId(ToolCalc) {
		t.Fatalf("ToolChoices(>calc) = %+v", got)
	}
	filtered := ToolChoices("b64")
	if len(filtered) < 1 || filtered[0].Id != ToolPickId(ToolBase64) {
		t.Fatalf("ToolChoices(b64) = %+v", filtered)
	}

	if id, ok := ParseToolPickId(ToolPickId(ToolTimestamp)); !ok || id != ToolTimestamp {
		t.Fatalf("ParseToolPickId = %q, %v", id, ok)
	}
	for _, invalid := range []ItemId{"", "toolpick:", "toolpick:unknown", "tool:calc:0"} {
		if _, ok := ParseToolPickId(invalid); ok {
			t.Fatalf("ParseToolPickId(%q) succeeded", invalid)
		}
	}
}

func TestToolQueryHelpers(t *testing.T) {
	if !IsToolQuery(">") || !IsToolQuery("  >calc 1+2") || !IsToolQuery("> ca") {
		t.Fatal("IsToolQuery should accept leading > after optional spaces")
	}
	for _, query := range []string{"", "calc", "a > b", "=", "ts 123"} {
		if IsToolQuery(query) {
			t.Fatalf("IsToolQuery(%q) = true", query)
		}
	}
	if got := ToolQueryFilter("  > calc "); got != "calc" {
		t.Fatalf("ToolQueryFilter = %q", got)
	}
	if got := ToolQueryFilter(">"); got != "" {
		t.Fatalf("ToolQueryFilter(>) = %q", got)
	}
	if got := ToolQueryFilter("plain"); got != "" {
		t.Fatalf("ToolQueryFilter(plain) = %q", got)
	}
}
