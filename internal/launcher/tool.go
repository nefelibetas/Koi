package launcher

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"koi/internal/icons"
	"koi/locales"

	"github.com/egoist/mygo/ui"
)

// 小工具 ID 同时也是输入框里 `>` 后面的触发词，例如 `>calc 2+2`。
const (
	ToolCalc      = "calc"
	ToolTimestamp = "ts"
	ToolBase64    = "b64"
	ToolUUID      = "uuid"
	ToolHash      = "hash"
)

// Base64 工具的模式由输入框右侧的切换控件决定，保存在 PageState.ToolMode。
const (
	ToolModeEncode = "encode"
	ToolModeDecode = "decode"
)

// NormalizeBase64Mode 把工具模式归一化为编码或解码，空值默认编码。
func NormalizeBase64Mode(mode string) string {
	if mode == ToolModeDecode {
		return ToolModeDecode
	}
	return ToolModeEncode
}

// ToolDef 描述一个内置小工具。名字、说明和占位符在调用时按当前语言生成，
// 语言切换后重新调用 Tools 即可得到新文案。
type ToolDef struct {
	ID          string
	Token       string
	Name        string
	Description string
	Placeholder string
	Icon        *ui.SVG
}

var toolOrder = []string{ToolCalc, ToolTimestamp, ToolBase64, ToolUUID, ToolHash}

// Tools 返回全部内置小工具，按主页与工具选择列表的展示顺序排列。
func Tools() []ToolDef {
	tools := make([]ToolDef, 0, len(toolOrder))
	for _, id := range toolOrder {
		if tool, ok := toolByID(id); ok {
			tools = append(tools, tool)
		}
	}
	return tools
}

// FindTool 按 ID/触发词查找工具，忽略大小写；找不到时返回 false。
func FindTool(token string) (ToolDef, bool) {
	return toolByID(strings.ToLower(strings.TrimSpace(token)))
}

// ToolHint 返回指定工具在打开后输入框里的提示文案，供空态与占位符使用。
func ToolHint(toolID string) string {
	return ToolHintWithMode(toolID, "")
}

// ToolHintWithMode 按工具模式返回提示文案；Base64 解码模式使用单独提示。
func ToolHintWithMode(toolID, mode string) string {
	if toolID == ToolBase64 && NormalizeBase64Mode(mode) == ToolModeDecode {
		return locales.ToolBase64DecodePlaceholder()
	}
	tool, ok := toolByID(toolID)
	if !ok {
		return ""
	}
	return tool.Placeholder
}

func toolByID(id string) (ToolDef, bool) {
	switch id {
	case ToolCalc:
		return ToolDef{
			ID:          ToolCalc,
			Token:       ToolCalc,
			Name:        locales.ToolCalcName(),
			Description: locales.ToolCalcDescription(),
			Placeholder: locales.ToolCalcPlaceholder(),
			Icon:        icons.Calculator,
		}, true
	case ToolTimestamp:
		return ToolDef{
			ID:          ToolTimestamp,
			Token:       ToolTimestamp,
			Name:        locales.ToolTimestampName(),
			Description: locales.ToolTimestampDescription(),
			Placeholder: locales.ToolTimestampPlaceholder(),
			Icon:        icons.Clock,
		}, true
	case ToolBase64:
		return ToolDef{
			ID:          ToolBase64,
			Token:       ToolBase64,
			Name:        locales.ToolBase64Name(),
			Description: locales.ToolBase64Description(),
			Placeholder: locales.ToolBase64Placeholder(),
			Icon:        icons.Code,
		}, true
	case ToolUUID:
		return ToolDef{
			ID:          ToolUUID,
			Token:       ToolUUID,
			Name:        locales.ToolUUIDName(),
			Description: locales.ToolUUIDDescription(),
			Placeholder: locales.ToolUUIDPlaceholder(),
			Icon:        icons.Fingerprint,
		}, true
	case ToolHash:
		return ToolDef{
			ID:          ToolHash,
			Token:       ToolHash,
			Name:        locales.ToolHashName(),
			Description: locales.ToolHashDescription(),
			Placeholder: locales.ToolHashPlaceholder(),
			Icon:        icons.Hash,
		}, true
	default:
		return ToolDef{}, false
	}
}

// IsToolQuery 报告查询是否以工具触发符 `>` 开头。工具选择列表只在
// 主页混合搜索和工具选择页使用；进入具体工具后输入框里是参数。
func IsToolQuery(query string) bool {
	return strings.HasPrefix(strings.TrimSpace(query), ">")
}

// ToolQueryFilter 返回 `>` 之后用于筛选工具列表的文本。
func ToolQueryFilter(query string) string {
	trimmed := strings.TrimSpace(query)
	if !strings.HasPrefix(trimmed, ">") {
		return ""
	}
	return strings.TrimSpace(trimmed[1:])
}

// ToolPickId 返回工具选择列表中一项的条目 ID。
func ToolPickId(toolID string) ItemId {
	return ItemId("toolpick:" + toolID)
}

// ParseToolPickId 解析工具选择条目的 ID；不是工具条目或工具未知时返回
// false。条目 ID 来源统一为 `toolpick:`，与可复制的结果条目 `tool:` 区分。
func ParseToolPickId(id ItemId) (string, bool) {
	raw := string(id)
	const prefix = "toolpick:"
	if !strings.HasPrefix(raw, prefix) {
		return "", false
	}
	toolID := strings.TrimPrefix(raw, prefix)
	if tool, ok := toolByID(toolID); ok {
		return tool.ID, true
	}
	return "", false
}

// ToolChoices 返回按查询筛选后的工具选择条目。空查询按展示顺序返回全部；
// 非空时按“完全匹配 → 前缀 → 包含”排序，同层级保持展示顺序。
func ToolChoices(filter string) []ContentItem {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if strings.HasPrefix(filter, ">") {
		filter = strings.TrimSpace(strings.TrimPrefix(filter, ">"))
	}
	tools := Tools()
	var tiers [3][]ContentItem
	for _, tool := range tools {
		item := ContentItem{
			Id:   ToolPickId(tool.ID),
			Icon: tool.Icon,
			Name: tool.Name,
			// 选择项副标题同时展示触发词，用户键入 `>` 后能直接看到
			// 空格进入工具模式所需的命令。
			Path: tool.Token + " · " + tool.Description,
			Size: -1,
		}
		if filter == "" {
			tiers[0] = append(tiers[0], item)
			continue
		}
		id := strings.ToLower(tool.ID)
		name := strings.ToLower(tool.Name)
		description := strings.ToLower(tool.Description)
		switch {
		case filter == id || filter == name:
			tiers[0] = append(tiers[0], item)
		case strings.HasPrefix(id, filter) || strings.HasPrefix(name, filter):
			tiers[1] = append(tiers[1], item)
		case strings.Contains(id, filter) || strings.Contains(name, filter) || strings.Contains(description, filter):
			tiers[2] = append(tiers[2], item)
		}
	}
	items := make([]ContentItem, 0, len(tiers[0])+len(tiers[1])+len(tiers[2]))
	for i := range tiers {
		items = append(items, tiers[i]...)
	}
	return items
}

// ToolResultItems 根据具体工具和输入参数生成结果条目。解析失败或参数
// 不完整时返回 nil，由页面空态提示用户。
func ToolResultItems(toolID, arg string, now time.Time) []ContentItem {
	return ToolResultItemsWithMode(toolID, "", arg, now)
}

// ToolResultItemsWithMode 与 ToolResultItems 相同，并按工具模式生成结果：
// Base64 工具根据 mode 选择编码或解码，其它工具忽略 mode。
func ToolResultItemsWithMode(toolID, mode, arg string, now time.Time) []ContentItem {
	switch toolID {
	case ToolCalc:
		return calcToolResult(arg)
	case ToolTimestamp:
		return timestampTool(strings.TrimSpace(arg), now)
	case ToolBase64:
		return base64Tool(strings.TrimSpace(arg), mode)
	case ToolUUID:
		return uuidTool()
	case ToolHash:
		return hashToolResults(arg)
	default:
		return nil
	}
}

func toolItem(toolID string, index int, name, copyText string) ContentItem {
	return ContentItem{
		Id:       ItemId("tool:" + toolID + ":" + strconv.Itoa(index)),
		Name:     name,
		CopyText: copyText,
		Size:     -1,
	}
}

func calcToolResult(arg string) []ContentItem {
	expr := strings.TrimSpace(arg)
	if expr == "" {
		return nil
	}
	value, ok := evaluateExpression(expr)
	if !ok {
		return nil
	}
	result := formatCalcResult(value)
	return []ContentItem{toolItem(ToolCalc, 0, result, result)}
}

func timestampTool(arg string, now time.Time) []ContentItem {
	if arg == "" {
		seconds := strconv.FormatInt(now.Unix(), 10)
		millis := strconv.FormatInt(now.UnixMilli(), 10)
		return []ContentItem{
			toolItem(ToolTimestamp, 0, locales.ToolUnixSeconds(seconds), seconds),
			toolItem(ToolTimestamp, 1, locales.ToolUnixMillis(millis), millis),
		}
	}
	if formatted, ok := parseTimestampNumber(arg); ok {
		return []ContentItem{toolItem(ToolTimestamp, 0, formatted, formatted)}
	}
	if parsed, ok := parseTimestampDate(arg); ok {
		value := strconv.FormatInt(parsed.Unix(), 10)
		return []ContentItem{toolItem(ToolTimestamp, 0, value, value)}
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

func base64Tool(arg, mode string) []ContentItem {
	if arg == "" {
		return nil
	}
	if NormalizeBase64Mode(mode) == ToolModeDecode {
		decoded, ok := decodeBase64(arg)
		if !ok || !utf8.Valid(decoded) {
			return nil
		}
		text := string(decoded)
		return []ContentItem{toolItem(ToolBase64, 0, toolDisplayText(text), text)}
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(arg))
	return []ContentItem{toolItem(ToolBase64, 0, encoded, encoded)}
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
	return []ContentItem{toolItem(ToolUUID, 0, value, value)}
}

// hashToolResults 对输入文本同时计算常见哈希算法，每个算法生成一条结果；
// 行名称带算法标签，复制内容为完整十六进制摘要。
func hashToolResults(arg string) []ContentItem {
	payload := strings.TrimSpace(arg)
	if payload == "" {
		return nil
	}
	data := []byte(payload)
	md5Sum := md5.Sum(data)
	sha1Sum := sha1.Sum(data)
	sha224Sum := sha256.Sum224(data)
	sha256Sum := sha256.Sum256(data)
	sha384Sum := sha512.Sum384(data)
	sha512Sum := sha512.Sum512(data)
	digests := []struct {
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
	items := make([]ContentItem, 0, len(digests))
	for index, digest := range digests {
		value := hex.EncodeToString(digest.sum)
		items = append(items, toolItem(ToolHash, index, digest.label+": "+value, value))
	}
	return items
}
