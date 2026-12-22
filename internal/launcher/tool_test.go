package launcher

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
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
		{"1/3", "0.333333333333333333333333333333"},
		{"7%3", "1"},
		{"-(2+3)*2", "-10"},
		{"(1+2)*(3+4)", "21"},
		{"5-8", "-3"},
		{"12345678901234567890+1", "12345678901234567891"},
		{"1e3+1", "1001"},
		{"1.5e-3", "0.0015"},
	}
	for _, tc := range cases {
		items := ToolResultItems(ToolCalc, tc.arg, now)
		if len(items) != 1 || items[0].Name != tc.want || items[0].CopyText != tc.want ||
			items[0].Size != -1 || items[0].Id != "tool:calc:0" {
			t.Fatalf("ToolResultItems(%q) = %+v, want %q", tc.arg, items, tc.want)
		}
	}

	// 浮点舍入误差在 30 位有效数字输出下被消除。
	for arg, want := range map[string]string{
		"1/3*3":       "1",
		"0.1*0.2":     "0.02",
		"2*0.5":       "1",
		"2^10":        "1024",
		"2^-1":        "0.5",
		"-2^2":        "-4",
		"(-2)^2":      "4",
		"(-2)^3":      "-8",
		"2^3^2":       "512",
		"5!":          "120",
		"0!":          "1",
		"fact(6)":     "720",
		"floor(-1.2)": "-2",
		"ceil(1.2)":   "2",
		"round(2.5)":  "3",
		"round(-2.5)": "-3",
		"abs(-3.5)":   "3.5",
		"mod(7,3)":    "1",
		"deg(pi)":     "180",
	} {
		items := ToolResultItems(ToolCalc, arg, now)
		if len(items) != 1 || items[0].CopyText != want {
			t.Fatalf("ToolResultItems(%q) = %+v, want %q", arg, items, want)
		}
	}
}

func assertCalcClose(t *testing.T, arg, want string) {
	t.Helper()
	items := ToolResultItems(ToolCalc, arg, time.Now())
	if len(items) != 1 {
		t.Fatalf("ToolResultItems(%q) = %+v, want one result", arg, items)
	}
	got, ok := newCalcFloat().SetString(items[0].CopyText)
	if !ok {
		t.Fatalf("ToolResultItems(%q) produced unparsable %q", arg, items[0].CopyText)
	}
	wantValue, ok := newCalcFloat().SetString(want)
	if !ok {
		t.Fatalf("bad expected value %q", want)
	}
	diff := newCalcFloat().Abs(newCalcFloat().Sub(got, wantValue))
	// 允许 30 位输出最后一位的舍入误差；期望值为 0 时使用绝对误差。
	limit := mustCalcFloat("1e-28")
	if wantValue.Sign() != 0 {
		limit = newCalcFloat().Mul(limit, newCalcFloat().Abs(wantValue))
	}
	if diff.Cmp(limit) > 0 {
		t.Fatalf("ToolResultItems(%q) = %s, want about %s", arg, items[0].CopyText, want)
	}
}

func TestCalculatorScientificFunctions(t *testing.T) {
	assertCalcClose(t, "sqrt(2)", "1.41421356237309504880168872420969807857")
	assertCalcClose(t, "sqrt(2)^2", "2")
	assertCalcClose(t, "cbrt(27)", "3")
	assertCalcClose(t, "cbrt(-8)", "-2")
	assertCalcClose(t, "pi", "3.14159265358979323846264338327950288419")
	assertCalcClose(t, "e", "2.71828182845904523536028747135266249775")
	assertCalcClose(t, "2*pi", "6.28318530717958647692528676655900576839")
	assertCalcClose(t, "tau", "6.28318530717958647692528676655900576839")

	assertCalcClose(t, "sin(pi/6)", "0.5")
	assertCalcClose(t, "sin(pi/2)", "1")
	assertCalcClose(t, "sin(0)", "0")
	assertCalcClose(t, "cos(pi)", "-1")
	assertCalcClose(t, "cos(0)", "1")
	assertCalcClose(t, "tan(pi/4)", "1")
	assertCalcClose(t, "sin(rad(30))", "0.5")
	assertCalcClose(t, "asin(0.5)", "0.5235987755982988730771072305465838")
	assertCalcClose(t, "acos(0.5)", "1.0471975511965977461542144610931676")
	assertCalcClose(t, "atan(1)", "0.7853981633974483096156608458198757")
	assertCalcClose(t, "atan(1)*4", "3.14159265358979323846264338327950288419")
	assertCalcClose(t, "atan(2)+atan(0.5)", "1.5707963267948966192313216916397514")
	assertCalcClose(t, "atan2(1,1)", "0.7853981633974483096156608458198757")
	assertCalcClose(t, "atan2(-1,-1)", "-2.3561944901923449288469825374596271")
	assertCalcClose(t, "asin(1)", "1.5707963267948966192313216916397514")
	assertCalcClose(t, "acos(-1)", "3.14159265358979323846264338327950288419")
	assertCalcClose(t, "sin(-pi/2)", "-1")
	assertCalcClose(t, "cos(pi/2)", "0")
	assertCalcClose(t, "sinh(1)", "1.1752011936438014568823818505956008")
	assertCalcClose(t, "cosh(1)", "1.5430806348152437784779056207570617")
	assertCalcClose(t, "tanh(1)", "0.7615941559557648881194582826047936")

	assertCalcClose(t, "exp(1)", "2.71828182845904523536028747135266249775")
	assertCalcClose(t, "exp(0)", "1")
	assertCalcClose(t, "exp(-1)", "0.3678794411714423215955237701614608")
	assertCalcClose(t, "exp(ln(5))", "5")
	assertCalcClose(t, "ln(e)", "1")
	assertCalcClose(t, "ln(2)", "0.69314718055994530941723212145817656807")
	assertCalcClose(t, "ln(0.5)", "-0.69314718055994530941723212145817656807")
	assertCalcClose(t, "ln(10)", "2.3025850929940456840179914546843642076")
	assertCalcClose(t, "log(0.01)", "-2")
	assertCalcClose(t, "log(1000)", "3")
	assertCalcClose(t, "log10(100)", "2")
	assertCalcClose(t, "log2(1024)", "10")
	assertCalcClose(t, "pow(2,10)", "1024")
	assertCalcClose(t, "pow(9,0.5)", "3")
	assertCalcClose(t, "9^0.5", "3")
	assertCalcClose(t, "SIN(PI/2)", "1")
	assertCalcClose(t, "2*e", "5.4365636569180904707205749427053249955")
	assertCalcClose(t, "20!", "2432902008176640000")
}

func TestCalculatorInvalidInput(t *testing.T) {
	now := time.Now()
	for _, arg := range []string{
		"", "   ", "2+", "*3", "1/0", "1%0", "(1+2", "1+2)",
		"abc", "=report.pdf", "2 3", "1..2", ".",
		"sqrt(-1)", "ln(0)", "ln(-1)", "log(0)", "log2(-2)",
		"asin(2)", "acos(-2)", "tan(pi/2)", "sin(", "sin()", "sin(1,2)",
		"pow(2)", "mod(1)", "atan2(0,0)", "2^", "2**3",
		"(-1)!", "1.5!", "fact(1001)", "2^1000001", "exp(20000)",
		"1e", "2e", "0^0", "(-2)^0.5",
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
	items := ToolResultItemsWithMode(ToolBase64, ToolModeEncode, "hello", now)
	if len(items) != 1 || items[0].CopyText != "aGVsbG8=" || items[0].Name != "aGVsbG8=" {
		t.Fatalf("encode = %+v", items)
	}
	// 未指定模式时默认编码。
	if items := ToolResultItems(ToolBase64, "hello", now); len(items) != 1 || items[0].CopyText != "aGVsbG8=" {
		t.Fatalf("default encode = %+v", items)
	}
	items = ToolResultItemsWithMode(ToolBase64, ToolModeDecode, "aGVsbG8=", now)
	if len(items) != 1 || items[0].CopyText != "hello" || items[0].Name != "hello" {
		t.Fatalf("decode = %+v", items)
	}
	items = ToolResultItemsWithMode(ToolBase64, ToolModeDecode, "aGVsbG8", now)
	if len(items) != 1 || items[0].CopyText != "hello" {
		t.Fatalf("decode unpadded = %+v", items)
	}
	items = ToolResultItemsWithMode(ToolBase64, ToolModeDecode, "aGVsbG8Kd29ybGQ=", now)
	if len(items) != 1 || items[0].CopyText != "hello\nworld" || items[0].Name != "hello world" {
		t.Fatalf("decode multiline = %+v", items)
	}
	for _, arg := range []string{"", "!!!", "/w=="} {
		if items := ToolResultItemsWithMode(ToolBase64, ToolModeDecode, arg, now); len(items) != 0 {
			t.Fatalf("decode %q = %+v, want nil", arg, items)
		}
	}
	if items := ToolResultItemsWithMode(ToolBase64, ToolModeEncode, "", now); len(items) != 0 {
		t.Fatalf("encode empty = %+v, want nil", items)
	}
	// 模式不再通过输入文本里的 -d 前缀表达，编码模式按字面量处理。
	items = ToolResultItemsWithMode(ToolBase64, ToolModeEncode, "-d hello", now)
	if len(items) != 1 || items[0].CopyText != "LWQgaGVsbG8=" {
		t.Fatalf("literal -d encode = %+v", items)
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
	data := []byte("hello")
	md5Sum := md5.Sum(data)
	sha1Sum := sha1.Sum(data)
	sha224Sum := sha256.Sum224(data)
	sha256Sum := sha256.Sum256(data)
	sha384Sum := sha512.Sum384(data)
	sha512Sum := sha512.Sum512(data)
	cases := []struct {
		label string
		sum   []byte
	}{
		{"MD5", md5Sum[:]},
		{"SHA-1", sha1Sum[:]},
		{"SHA-224", sha224Sum[:]},
		{"SHA-256", sha256Sum[:]},
		{"SHA-384", sha384Sum[:]},
		{"SHA-512", sha512Sum[:]},
	}
	items := ToolResultItems(ToolHash, "hello", now)
	if len(items) != len(cases) {
		t.Fatalf("hash items = %d, want %d: %+v", len(items), len(cases), items)
	}
	for index, tc := range cases {
		want := hex.EncodeToString(tc.sum)
		item := items[index]
		if item.Id != ItemId("tool:hash:"+strconv.Itoa(index)) ||
			item.CopyText != want || item.Name != tc.label+": "+want || item.Size != -1 {
			t.Fatalf("hash item %d = %+v, want %s %s", index, item, tc.label, want)
		}
	}
	// 不再把首词 md5/sha1/sha256 当作算法选择，始终哈希完整输入文本。
	items = ToolResultItems(ToolHash, "md5 hello", now)
	want := md5.Sum([]byte("md5 hello"))
	if len(items) != len(cases) || items[0].CopyText != hex.EncodeToString(want[:]) {
		t.Fatalf("hash literal text = %+v", items)
	}
	for _, arg := range []string{"", " ", "   "} {
		if items := ToolResultItems(ToolHash, arg, now); len(items) != 0 {
			t.Fatalf("hash %q = %+v, want nil", arg, items)
		}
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
