package launcher

import (
	"math"
	"strconv"
)

// calcParser 是手写的四则运算递归下降解析器，支持整数、小数、括号、
// 一元正负号和 + - * / %，不使用 eval 或动态执行。
type calcParser struct {
	input string
	pos   int
}

// evaluateExpression 计算表达式；语法错误、除零或非有限结果返回 false。
func evaluateExpression(expr string) (float64, bool) {
	parser := &calcParser{input: expr}
	value, ok := parser.expression()
	if !ok {
		return 0, false
	}
	parser.skipSpaces()
	if parser.pos != len(parser.input) || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

func (parser *calcParser) skipSpaces() {
	for parser.pos < len(parser.input) {
		switch parser.input[parser.pos] {
		case ' ', '\t':
			parser.pos++
		default:
			return
		}
	}
}

func (parser *calcParser) expression() (float64, bool) {
	value, ok := parser.term()
	if !ok {
		return 0, false
	}
	for {
		parser.skipSpaces()
		if parser.pos >= len(parser.input) {
			return value, true
		}
		op := parser.input[parser.pos]
		if op != '+' && op != '-' {
			return value, true
		}
		parser.pos++
		right, ok := parser.term()
		if !ok {
			return 0, false
		}
		if op == '+' {
			value += right
		} else {
			value -= right
		}
	}
}

func (parser *calcParser) term() (float64, bool) {
	value, ok := parser.unary()
	if !ok {
		return 0, false
	}
	for {
		parser.skipSpaces()
		if parser.pos >= len(parser.input) {
			return value, true
		}
		op := parser.input[parser.pos]
		if op != '*' && op != '/' && op != '%' {
			return value, true
		}
		parser.pos++
		right, ok := parser.unary()
		if !ok {
			return 0, false
		}
		switch op {
		case '*':
			value *= right
		case '/':
			if right == 0 {
				return 0, false
			}
			value /= right
		case '%':
			if right == 0 {
				return 0, false
			}
			value = math.Mod(value, right)
		}
	}
}

func (parser *calcParser) unary() (float64, bool) {
	parser.skipSpaces()
	if parser.pos < len(parser.input) {
		switch parser.input[parser.pos] {
		case '+':
			parser.pos++
			return parser.unary()
		case '-':
			parser.pos++
			value, ok := parser.unary()
			if !ok {
				return 0, false
			}
			return -value, true
		}
	}
	return parser.primary()
}

func (parser *calcParser) primary() (float64, bool) {
	parser.skipSpaces()
	if parser.pos >= len(parser.input) {
		return 0, false
	}
	if parser.input[parser.pos] == '(' {
		parser.pos++
		value, ok := parser.expression()
		if !ok {
			return 0, false
		}
		parser.skipSpaces()
		if parser.pos >= len(parser.input) || parser.input[parser.pos] != ')' {
			return 0, false
		}
		parser.pos++
		return value, true
	}
	start := parser.pos
	seenDigit := false
	seenDot := false
	for parser.pos < len(parser.input) {
		ch := parser.input[parser.pos]
		if ch >= '0' && ch <= '9' {
			seenDigit = true
			parser.pos++
			continue
		}
		if ch == '.' && !seenDot {
			seenDot = true
			parser.pos++
			continue
		}
		break
	}
	if !seenDigit {
		return 0, false
	}
	value, err := strconv.ParseFloat(parser.input[start:parser.pos], 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// formatCalcResult 把结果格式化为界面与复制文本：整数不带小数点，其余
// 保留约 12 位有效数字，避免浮点误差把 0.1+0.2 显示成很长的小数。
func formatCalcResult(value float64) string {
	if value == 0 {
		return "0"
	}
	if math.Abs(value) < 1e15 && value == math.Trunc(value) {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'g', 12, 64)
}
