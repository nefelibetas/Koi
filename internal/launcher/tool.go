package launcher

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"koi/locales"
)

// ToolItems 解析输入框开头的小工具前缀并返回合成结果条目。未识别前缀
// 或解析失败时返回 nil，调用方按普通搜索处理。
//
// 支持：`=表达式`、`ts` / `ts 时间戳` / `ts 日期时间`、`b64` / `b64 -d`、
// `uuid`、`hash` / `md5` / `sha1` / `sha256`。
func ToolItems(query string, now time.Time) []ContentItem {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil
	}
	switch {
	case strings.HasPrefix(trimmed, "="):
		return calcTool(trimmed)
	case trimmed == "ts" || strings.HasPrefix(trimmed, "ts "):
		return timestampTool(strings.TrimSpace(trimmed[2:]), now)
	case strings.HasPrefix(trimmed, "b64 "):
		return base64Tool(strings.TrimSpace(trimmed[3:]))
	case trimmed == "uuid":
		return uuidTool()
	case strings.HasPrefix(trimmed, "hash "):
		return hashTool("sha256", strings.TrimSpace(trimmed[len("hash "):]))
	case strings.HasPrefix(trimmed, "md5 "):
		return hashTool("md5", strings.TrimSpace(trimmed[len("md5 "):]))
	case strings.HasPrefix(trimmed, "sha1 "):
		return hashTool("sha1", strings.TrimSpace(trimmed[len("sha1 "):]))
	case strings.HasPrefix(trimmed, "sha256 "):
		return hashTool("sha256", strings.TrimSpace(trimmed[len("sha256 "):]))
	default:
		return nil
	}
}

func toolItem(index int, name, copyText string) ContentItem {
	return ContentItem{
		Id:       ItemId("tool:" + strconv.Itoa(index)),
		Name:     name,
		CopyText: copyText,
		Size:     -1,
	}
}

func calcTool(trimmed string) []ContentItem {
	expr := strings.TrimSpace(trimmed[1:])
	if expr == "" {
		return nil
	}
	value, ok := evaluateExpression(expr)
	if !ok {
		return nil
	}
	result := formatCalcResult(value)
	return []ContentItem{toolItem(0, result, result)}
}

func timestampTool(arg string, now time.Time) []ContentItem {
	if arg == "" {
		seconds := strconv.FormatInt(now.Unix(), 10)
		millis := strconv.FormatInt(now.UnixMilli(), 10)
		return []ContentItem{
			toolItem(0, locales.ToolUnixSeconds(seconds), seconds),
			toolItem(1, locales.ToolUnixMillis(millis), millis),
		}
	}
	if formatted, ok := parseTimestampNumber(arg); ok {
		return []ContentItem{toolItem(0, formatted, formatted)}
	}
	if parsed, ok := parseTimestampDate(arg); ok {
		value := strconv.FormatInt(parsed.Unix(), 10)
		return []ContentItem{toolItem(0, value, value)}
	}
	return nil
}

// parseTimestampNumber 把 Unix 秒或毫秒时间戳转换为本地日期时间；绝对值
// 达到 1e11 时按毫秒处理（秒级时间戳要到公元 5138 年才会达到该值）。
func parseTimestampNumber(arg string) (string, bool) {
	if arg == "" {
		return "", false
	}
	digits := arg
	if strings.HasPrefix(digits, "-") {
		digits = digits[1:]
	}
	if digits == "" {
		return "", false
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return "", false
		}
	}
	value, err := strconv.ParseInt(arg, 10, 64)
	if err != nil {
		return "", false
	}
	abs := uint64(value)
	if value < 0 {
		abs = uint64(-(value + 1)) + 1
	}
	var moment time.Time
	if abs >= 100_000_000_000 {
		moment = time.UnixMilli(value)
	} else {
		moment = time.Unix(value, 0)
	}
	return moment.Local().Format("2006-01-02 15:04:05"), true
}

func parseTimestampDate(arg string) (time.Time, bool) {
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, arg, time.Local); err == nil {
			return parsed, true
		}
	}
	if parsed, err := time.Parse(time.RFC3339, arg); err == nil {
		return parsed, true
	}
	return time.Time{}, false
}

func base64Tool(arg string) []ContentItem {
	if arg == "" || arg == "-d" {
		return nil
	}
	decode := false
	payload := arg
	if strings.HasPrefix(arg, "-d ") {
		decode = true
		payload = strings.TrimSpace(arg[3:])
	}
	if payload == "" {
		return nil
	}
	if !decode {
		encoded := base64.StdEncoding.EncodeToString([]byte(payload))
		return []ContentItem{toolItem(0, encoded, encoded)}
	}
	decoded, ok := decodeBase64(payload)
	if !ok || !utf8.Valid(decoded) {
		return nil
	}
	text := string(decoded)
	return []ContentItem{toolItem(0, toolDisplayText(text), text)}
}

func decodeBase64(payload string) ([]byte, bool) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, encoding := range encodings {
		if decoded, err := encoding.DecodeString(payload); err == nil {
			return decoded, true
		}
	}
	return nil, false
}

// toolDisplayText 把多行文本压成单行列表项标题并限制长度；完整内容仍由
// CopyText 保存，复制时不受截断影响。
func toolDisplayText(text string) string {
	single := strings.Join(strings.Fields(text), " ")
	if single == "" {
		return text
	}
	runes := []rune(single)
	if len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	return single
}

func uuidTool() []ContentItem {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	value := fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
	return []ContentItem{toolItem(0, value, value)}
}

func hashTool(algorithm, payload string) []ContentItem {
	if payload == "" {
		return nil
	}
	var sum []byte
	switch algorithm {
	case "md5":
		digest := md5.Sum([]byte(payload))
		sum = digest[:]
	case "sha1":
		digest := sha1.Sum([]byte(payload))
		sum = digest[:]
	default:
		digest := sha256.Sum256([]byte(payload))
		sum = digest[:]
	}
	value := hex.EncodeToString(sum)
	return []ContentItem{toolItem(0, value, value)}
}
