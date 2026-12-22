package launcher

import (
	"math/big"
	"strings"
)

const (
	// calcPrecision 是 big.Float 的尾数位数：256 位约 77 位十进制有效数字，
	// 足够支撑 30 位结果输出和科学函数的中间精度。
	calcPrecision = 256
	// calcDisplayDigits 是结果展示的有效数字位数。
	calcDisplayDigits = 30
)

func newCalcFloat() *big.Float {
	return new(big.Float).SetPrec(calcPrecision)
}

func mustCalcFloat(text string) *big.Float {
	value, ok := newCalcFloat().SetString(text)
	if !ok {
		panic("invalid calculator constant: " + text)
	}
	return value
}

func calcPowerOfTwo(exp int) *big.Float {
	one := newCalcFloat().SetInt64(1)
	return newCalcFloat().SetMantExp(one, exp)
}

var (
	calcOne          = newCalcFloat().SetInt64(1)
	calcTwo          = newCalcFloat().SetInt64(2)
	calcHalf         = mustCalcFloat("0.5")
	calcNegHalf      = mustCalcFloat("-0.5")
	calcPi           = mustCalcFloat("3.14159265358979323846264338327950288419716939937510582097494459230781640628620899")
	calcE            = mustCalcFloat("2.71828182845904523536028747135266249775724709369995957496696762772407663035354759")
	calcLn2          = mustCalcFloat("0.69314718055994530941723212145817656807550013436025525412068000949339362196969472")
	calcLn10         = mustCalcFloat("2.30258509299404568401799145468436420760110148862877297603332790096757260967735248")
	calcSmallAngle   = mustCalcFloat("0.05")
	calcExpLimit     = mustCalcFloat("10000")
	calcTrigLimit    = mustCalcFloat("100000000000000000000000000000000000000000000000000") // 1e50
	calcEps          = calcPowerOfTwo(-(calcPrecision + 8))
	calcTanEps       = calcPowerOfTwo(-128)
	calcMaxFactorial = big.NewInt(1000)
	calcMaxPowExp    = big.NewInt(1_000_000)
)

var (
	calcTwoPi  = newCalcFloat().Mul(calcTwo, calcPi)
	calcHalfPi = newCalcFloat().Mul(calcHalf, calcPi)
	calcNegPi  = newCalcFloat().Neg(calcPi)
)

// calcParser 是高精度四则与科学函数表达式的递归下降解析器。
// 优先级从低到高：加减 → 乘除取模 → 一元正负号 → 乘方（右结合）→ 阶乘。
type calcParser struct {
	input string
	pos   int
}

// evaluateExpression 计算表达式；语法错误、除零、定义域错误或结果溢出
// 返回 false。
func evaluateExpression(expr string) (*big.Float, bool) {
	parser := &calcParser{input: expr}
	value, ok := parser.expression()
	if !ok {
		return nil, false
	}
	parser.skipSpaces()
	if parser.pos != len(parser.input) || value == nil || value.IsInf() {
		return nil, false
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

func (parser *calcParser) expression() (*big.Float, bool) {
	value, ok := parser.term()
	if !ok {
		return nil, false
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
			return nil, false
		}
		if op == '+' {
			value = newCalcFloat().Add(value, right)
		} else {
			value = newCalcFloat().Sub(value, right)
		}
	}
}

func (parser *calcParser) term() (*big.Float, bool) {
	value, ok := parser.unary()
	if !ok {
		return nil, false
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
			return nil, false
		}
		switch op {
		case '*':
			value = newCalcFloat().Mul(value, right)
		case '/':
			if right.Sign() == 0 {
				return nil, false
			}
			value = newCalcFloat().Quo(value, right)
		case '%':
			remainder, ok := calcMod(value, right)
			if !ok {
				return nil, false
			}
			value = remainder
		}
	}
}

func (parser *calcParser) unary() (*big.Float, bool) {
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
				return nil, false
			}
			return newCalcFloat().Neg(value), true
		}
	}
	return parser.power()
}

func (parser *calcParser) power() (*big.Float, bool) {
	value, ok := parser.postfix()
	if !ok {
		return nil, false
	}
	parser.skipSpaces()
	if parser.pos < len(parser.input) && parser.input[parser.pos] == '^' {
		parser.pos++
		exponent, ok := parser.unary()
		if !ok {
			return nil, false
		}
		return calcPow(value, exponent)
	}
	return value, true
}

func (parser *calcParser) postfix() (*big.Float, bool) {
	value, ok := parser.primary()
	if !ok {
		return nil, false
	}
	for {
		parser.skipSpaces()
		if parser.pos >= len(parser.input) || parser.input[parser.pos] != '!' {
			return value, true
		}
		parser.pos++
		value, ok = calcFactorial(value)
		if !ok {
			return nil, false
		}
	}
}

func (parser *calcParser) primary() (*big.Float, bool) {
	parser.skipSpaces()
	if parser.pos >= len(parser.input) {
		return nil, false
	}
	ch := parser.input[parser.pos]
	switch {
	case ch == '(':
		parser.pos++
		value, ok := parser.expression()
		if !ok {
			return nil, false
		}
		parser.skipSpaces()
		if parser.pos >= len(parser.input) || parser.input[parser.pos] != ')' {
			return nil, false
		}
		parser.pos++
		return value, true
	case (ch >= '0' && ch <= '9') || ch == '.':
		return parser.number()
	case strings.HasPrefix(parser.input[parser.pos:], "π"):
		parser.pos += len("π")
		return newCalcFloat().Set(calcPi), true
	case (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z'):
		return parser.identifier()
	default:
		return nil, false
	}
}

func (parser *calcParser) number() (*big.Float, bool) {
	start := parser.pos
	digits := 0
	for parser.pos < len(parser.input) && isCalcDigit(parser.input[parser.pos]) {
		parser.pos++
		digits++
	}
	if parser.pos < len(parser.input) && parser.input[parser.pos] == '.' {
		parser.pos++
		for parser.pos < len(parser.input) && isCalcDigit(parser.input[parser.pos]) {
			parser.pos++
			digits++
		}
	}
	if digits == 0 {
		return nil, false
	}
	// 支持 1e3 / 1.5E-4 这样的科学计数法；e 后没有数字时退回常量 e 的
	// 处理，让 2*e 正常解析，同时 2e 因缺少运算符而报错。
	if parser.pos < len(parser.input) && (parser.input[parser.pos] == 'e' || parser.input[parser.pos] == 'E') {
		save := parser.pos
		parser.pos++
		if parser.pos < len(parser.input) && (parser.input[parser.pos] == '+' || parser.input[parser.pos] == '-') {
			parser.pos++
		}
		expDigits := 0
		for parser.pos < len(parser.input) && isCalcDigit(parser.input[parser.pos]) {
			parser.pos++
			expDigits++
		}
		if expDigits == 0 {
			parser.pos = save
		}
	}
	value, ok := newCalcFloat().SetString(parser.input[start:parser.pos])
	if !ok {
		return nil, false
	}
	return value, true
}

func (parser *calcParser) identifier() (*big.Float, bool) {
	start := parser.pos
	for parser.pos < len(parser.input) {
		ch := parser.input[parser.pos]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			isCalcDigit(ch) || ch == '_' {
			parser.pos++
			continue
		}
		break
	}
	name := strings.ToLower(parser.input[start:parser.pos])
	parser.skipSpaces()
	if parser.pos < len(parser.input) && parser.input[parser.pos] == '(' {
		parser.pos++
		args, ok := parser.arguments()
		if !ok {
			return nil, false
		}
		return calcFunction(name, args)
	}
	switch name {
	case "pi":
		return newCalcFloat().Set(calcPi), true
	case "e":
		return newCalcFloat().Set(calcE), true
	case "tau":
		return newCalcFloat().Set(calcTwoPi), true
	default:
		return nil, false
	}
}

func (parser *calcParser) arguments() ([]*big.Float, bool) {
	args := make([]*big.Float, 0, 2)
	parser.skipSpaces()
	if parser.pos < len(parser.input) && parser.input[parser.pos] == ')' {
		parser.pos++
		return args, true
	}
	for {
		arg, ok := parser.expression()
		if !ok {
			return nil, false
		}
		args = append(args, arg)
		parser.skipSpaces()
		if parser.pos >= len(parser.input) {
			return nil, false
		}
		switch parser.input[parser.pos] {
		case ',':
			parser.pos++
		case ')':
			parser.pos++
			return args, true
		default:
			return nil, false
		}
	}
}

func isCalcDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func calcFunction(name string, args []*big.Float) (*big.Float, bool) {
	switch name {
	case "sqrt":
		return calcUnary(args, calcSqrt)
	case "cbrt":
		return calcUnary(args, calcCbrt)
	case "abs":
		return calcUnary(args, func(x *big.Float) (*big.Float, bool) {
			return newCalcFloat().Abs(x), true
		})
	case "floor":
		return calcUnary(args, calcFloor)
	case "ceil":
		return calcUnary(args, calcCeil)
	case "round":
		return calcUnary(args, calcRound)
	case "sin":
		return calcUnary(args, calcSin)
	case "cos":
		return calcUnary(args, calcCos)
	case "tan":
		return calcUnary(args, calcTan)
	case "asin":
		return calcUnary(args, calcAsin)
	case "acos":
		return calcUnary(args, calcAcos)
	case "atan":
		return calcUnary(args, calcAtan)
	case "sinh":
		return calcUnary(args, calcSinh)
	case "cosh":
		return calcUnary(args, calcCosh)
	case "tanh":
		return calcUnary(args, calcTanh)
	case "exp":
		return calcUnary(args, calcExp)
	case "ln":
		return calcUnary(args, calcLn)
	case "log", "log10":
		return calcUnary(args, calcLog10)
	case "log2":
		return calcUnary(args, calcLog2)
	case "fact":
		return calcUnary(args, calcFactorial)
	case "deg":
		return calcUnary(args, calcDegrees)
	case "rad":
		return calcUnary(args, calcRadians)
	case "pow":
		if len(args) != 2 {
			return nil, false
		}
		return calcPow(args[0], args[1])
	case "mod":
		if len(args) != 2 {
			return nil, false
		}
		return calcMod(args[0], args[1])
	case "atan2":
		if len(args) != 2 {
			return nil, false
		}
		return calcAtan2(args[0], args[1])
	default:
		return nil, false
	}
}

func calcUnary(args []*big.Float, fn func(*big.Float) (*big.Float, bool)) (*big.Float, bool) {
	if len(args) != 1 {
		return nil, false
	}
	return fn(args[0])
}

func calcAbsValue(x *big.Float) *big.Float {
	return newCalcFloat().Abs(x)
}

func calcSqrt(x *big.Float) (*big.Float, bool) {
	if x.Sign() < 0 {
		return nil, false
	}
	return newCalcFloat().Sqrt(x), true
}

func calcCbrt(x *big.Float) (*big.Float, bool) {
	if x.Sign() == 0 {
		return newCalcFloat(), true
	}
	negative := x.Sign() < 0
	abs := calcAbsValue(x)
	ln, ok := calcLn(abs)
	if !ok {
		return nil, false
	}
	third := newCalcFloat().Quo(ln, newCalcFloat().SetInt64(3))
	value, ok := calcExp(third)
	if !ok {
		return nil, false
	}
	if negative {
		value.Neg(value)
	}
	return value, true
}

func calcFloor(x *big.Float) (*big.Float, bool) {
	integer, _ := x.Int(nil)
	value := newCalcFloat().SetInt(integer)
	if x.Sign() < 0 && x.Cmp(value) != 0 {
		integer.Sub(integer, big.NewInt(1))
		value.SetInt(integer)
	}
	return value, true
}

func calcCeil(x *big.Float) (*big.Float, bool) {
	integer, _ := x.Int(nil)
	value := newCalcFloat().SetInt(integer)
	if x.Sign() > 0 && x.Cmp(value) != 0 {
		integer.Add(integer, big.NewInt(1))
		value.SetInt(integer)
	}
	return value, true
}

func calcRound(x *big.Float) (*big.Float, bool) {
	if x.Sign() > 0 {
		return calcFloor(newCalcFloat().Add(x, calcHalf))
	}
	if x.Sign() < 0 {
		return calcCeil(newCalcFloat().Add(x, calcNegHalf))
	}
	return newCalcFloat(), true
}

func calcMod(x, y *big.Float) (*big.Float, bool) {
	if y.Sign() == 0 {
		return nil, false
	}
	quotient := newCalcFloat().Quo(x, y)
	integer, _ := quotient.Int(nil)
	product := newCalcFloat().Mul(newCalcFloat().SetInt(integer), y)
	return newCalcFloat().Sub(x, product), true
}

func calcDegrees(x *big.Float) (*big.Float, bool) {
	degrees := newCalcFloat().Mul(x, newCalcFloat().SetInt64(180))
	return newCalcFloat().Quo(degrees, calcPi), true
}

func calcRadians(x *big.Float) (*big.Float, bool) {
	radians := newCalcFloat().Mul(x, calcPi)
	return newCalcFloat().Quo(radians, newCalcFloat().SetInt64(180)), true
}

func calcExp(x *big.Float) (*big.Float, bool) {
	if x.Sign() == 0 {
		return newCalcFloat().SetInt64(1), true
	}
	if newCalcFloat().Abs(x).Cmp(calcExpLimit) > 0 {
		return nil, false
	}
	// x = k*ln2 + r，r 在 [-ln2/2, ln2/2] 内；e^x = e^r * 2^k。
	quotient := newCalcFloat().Quo(x, calcLn2)
	kInt := roundCalcInt(quotient)
	k := kInt.Int64()
	r := newCalcFloat().Sub(x, newCalcFloat().Mul(newCalcFloat().SetInt64(k), calcLn2))
	term := newCalcFloat().SetInt64(1)
	sum := newCalcFloat().SetInt64(1)
	for n := 1; n < 600; n++ {
		term = newCalcFloat().Quo(newCalcFloat().Mul(term, r), newCalcFloat().SetInt64(int64(n)))
		sum = newCalcFloat().Add(sum, term)
		if calcAbsValue(term).Cmp(calcEps) < 0 {
			break
		}
	}
	result := newCalcFloat().SetMantExp(sum, int(k))
	if result.IsInf() {
		return nil, false
	}
	return result, true
}

func calcLn(x *big.Float) (*big.Float, bool) {
	if x.Sign() <= 0 {
		return nil, false
	}
	if x.Cmp(calcOne) == 0 {
		return newCalcFloat(), true
	}
	mantissa := newCalcFloat()
	exp := x.MantExp(mantissa)
	// MantExp 的 mantissa 在 [0.5, 1)；换到 [1, 2) 让 atanh 级数收敛更快。
	mantissa = newCalcFloat().Mul(mantissa, calcTwo)
	exp--
	numerator := newCalcFloat().Sub(mantissa, calcOne)
	denominator := newCalcFloat().Add(mantissa, calcOne)
	z := newCalcFloat().Quo(numerator, denominator)
	z2 := newCalcFloat().Mul(z, z)
	power := newCalcFloat().Set(z)
	sum := newCalcFloat().Set(z)
	for n := 3; n < 2000; n += 2 {
		power = newCalcFloat().Mul(power, z2)
		part := newCalcFloat().Quo(power, newCalcFloat().SetInt64(int64(n)))
		sum = newCalcFloat().Add(sum, part)
		if calcAbsValue(part).Cmp(calcEps) < 0 {
			break
		}
	}
	result := newCalcFloat().Mul(sum, calcTwo)
	if exp != 0 {
		scaled := newCalcFloat().Mul(newCalcFloat().SetInt64(int64(exp)), calcLn2)
		result = newCalcFloat().Add(result, scaled)
	}
	return result, true
}

func calcLog10(x *big.Float) (*big.Float, bool) {
	ln, ok := calcLn(x)
	if !ok {
		return nil, false
	}
	return newCalcFloat().Quo(ln, calcLn10), true
}

func calcLog2(x *big.Float) (*big.Float, bool) {
	ln, ok := calcLn(x)
	if !ok {
		return nil, false
	}
	return newCalcFloat().Quo(ln, calcLn2), true
}

// calcSinCos 使用 2π 周期归约到 [-π/2, π/2] 后计算泰勒级数。
func calcSinCos(x *big.Float) (sin, cos *big.Float, ok bool) {
	if calcAbsValue(x).Cmp(calcTrigLimit) > 0 {
		return nil, nil, false
	}
	quotient := newCalcFloat().Quo(x, calcTwoPi)
	turns := roundCalcInt(quotient)
	r := newCalcFloat().Sub(x, newCalcFloat().Mul(newCalcFloat().SetInt(turns), calcTwoPi))
	cosSign := 1
	if r.Cmp(calcHalfPi) > 0 {
		r = newCalcFloat().Sub(calcPi, r)
		cosSign = -1
	} else if r.Cmp(newCalcFloat().Neg(calcHalfPi)) < 0 {
		r = newCalcFloat().Sub(calcNegPi, r)
		cosSign = -1
	}
	r2 := newCalcFloat().Mul(r, r)
	sinTerm := newCalcFloat().Set(r)
	sinSum := newCalcFloat().Set(r)
	cosTerm := newCalcFloat().SetInt64(1)
	cosSum := newCalcFloat().SetInt64(1)
	for n := 1; n < 600; n++ {
		sinDenom := newCalcFloat().Mul(
			newCalcFloat().SetInt64(int64(2*n)),
			newCalcFloat().SetInt64(int64(2*n+1)),
		)
		sinTerm = newCalcFloat().Quo(newCalcFloat().Mul(sinTerm, r2), sinDenom)
		sinTerm.Neg(sinTerm)
		sinSum = newCalcFloat().Add(sinSum, sinTerm)
		cosDenom := newCalcFloat().Mul(
			newCalcFloat().SetInt64(int64(2*n-1)),
			newCalcFloat().SetInt64(int64(2*n)),
		)
		cosTerm = newCalcFloat().Quo(newCalcFloat().Mul(cosTerm, r2), cosDenom)
		cosTerm.Neg(cosTerm)
		cosSum = newCalcFloat().Add(cosSum, cosTerm)
		if calcAbsValue(sinTerm).Cmp(calcEps) < 0 && calcAbsValue(cosTerm).Cmp(calcEps) < 0 {
			break
		}
	}
	if cosSign < 0 {
		cosSum.Neg(cosSum)
	}
	return sinSum, cosSum, true
}

func calcSin(x *big.Float) (*big.Float, bool) {
	sin, _, ok := calcSinCos(x)
	return sin, ok
}

func calcCos(x *big.Float) (*big.Float, bool) {
	_, cos, ok := calcSinCos(x)
	return cos, ok
}

func calcTan(x *big.Float) (*big.Float, bool) {
	sin, cos, ok := calcSinCos(x)
	if !ok || calcAbsValue(cos).Cmp(calcTanEps) < 0 {
		return nil, false
	}
	return newCalcFloat().Quo(sin, cos), true
}

func calcAtan(x *big.Float) (*big.Float, bool) {
	if x.Sign() == 0 {
		return newCalcFloat(), true
	}
	negative := x.Sign() < 0
	abs := calcAbsValue(x)
	inverted := false
	if abs.Cmp(calcOne) > 0 {
		abs = newCalcFloat().Quo(calcOne, abs)
		inverted = true
	}
	multiplier := 1
	for i := 0; i < 8 && abs.Cmp(calcSmallAngle) > 0; i++ {
		// atan(x) = 2 atan(x / (1 + sqrt(1 + x^2)))。
		abs2 := newCalcFloat().Mul(abs, abs)
		root := newCalcFloat().Sqrt(newCalcFloat().Add(calcOne, abs2))
		denominator := newCalcFloat().Add(calcOne, root)
		abs = newCalcFloat().Quo(abs, denominator)
		multiplier *= 2
	}
	abs2 := newCalcFloat().Mul(abs, abs)
	power := newCalcFloat().Set(abs)
	sum := newCalcFloat().Set(abs)
	for n := 1; n < 600; n++ {
		power = newCalcFloat().Mul(power, abs2)
		part := newCalcFloat().Quo(power, newCalcFloat().SetInt64(int64(2*n+1)))
		if n%2 == 1 {
			part.Neg(part)
		}
		sum = newCalcFloat().Add(sum, part)
		if calcAbsValue(part).Cmp(calcEps) < 0 {
			break
		}
	}
	result := newCalcFloat().Mul(sum, newCalcFloat().SetInt64(int64(multiplier)))
	if inverted {
		result = newCalcFloat().Sub(calcHalfPi, result)
	}
	if negative {
		result.Neg(result)
	}
	return result, true
}

func calcAsin(x *big.Float) (*big.Float, bool) {
	abs := calcAbsValue(x)
	if abs.Cmp(calcOne) > 0 {
		return nil, false
	}
	if abs.Cmp(calcOne) == 0 {
		result := newCalcFloat().Set(calcHalfPi)
		if x.Sign() < 0 {
			result.Neg(result)
		}
		return result, true
	}
	denominator := newCalcFloat().Sqrt(newCalcFloat().Sub(calcOne, newCalcFloat().Mul(x, x)))
	argument := newCalcFloat().Quo(x, denominator)
	return calcAtan(argument)
}

func calcAcos(x *big.Float) (*big.Float, bool) {
	asin, ok := calcAsin(x)
	if !ok {
		return nil, false
	}
	return newCalcFloat().Sub(calcHalfPi, asin), true
}

func calcAtan2(y, x *big.Float) (*big.Float, bool) {
	if x.Sign() == 0 {
		if y.Sign() == 0 {
			return nil, false
		}
		result := newCalcFloat().Set(calcHalfPi)
		if y.Sign() < 0 {
			result.Neg(result)
		}
		return result, true
	}
	angle, ok := calcAtan(newCalcFloat().Quo(y, x))
	if !ok {
		return nil, false
	}
	if x.Sign() < 0 {
		if y.Sign() >= 0 {
			angle = newCalcFloat().Add(angle, calcPi)
		} else {
			angle = newCalcFloat().Sub(angle, calcPi)
		}
	}
	return angle, true
}

func calcSinhCosh(x *big.Float) (sinh, cosh *big.Float, ok bool) {
	exp, ok := calcExp(x)
	if !ok {
		return nil, nil, false
	}
	inverse := newCalcFloat().Quo(calcOne, exp)
	sum := newCalcFloat().Add(exp, inverse)
	diff := newCalcFloat().Sub(exp, inverse)
	cosh = newCalcFloat().Quo(sum, calcTwo)
	sinh = newCalcFloat().Quo(diff, calcTwo)
	return sinh, cosh, true
}

func calcSinh(x *big.Float) (*big.Float, bool) {
	sinh, _, ok := calcSinhCosh(x)
	return sinh, ok
}

func calcCosh(x *big.Float) (*big.Float, bool) {
	_, cosh, ok := calcSinhCosh(x)
	return cosh, ok
}

func calcTanh(x *big.Float) (*big.Float, bool) {
	sinh, cosh, ok := calcSinhCosh(x)
	if !ok {
		return nil, false
	}
	return newCalcFloat().Quo(sinh, cosh), true
}

func calcPow(base, exponent *big.Float) (*big.Float, bool) {
	if exponent.IsInt() {
		expInt, _ := exponent.Int(nil)
		absExp := new(big.Int).Abs(expInt)
		if absExp.Cmp(calcMaxPowExp) > 0 {
			return nil, false
		}
		if base.Sign() == 0 {
			if expInt.Sign() > 0 {
				return newCalcFloat(), true
			}
			return nil, false
		}
		negativeBase := base.Sign() < 0
		negativeResult := negativeBase && expInt.Bit(0) == 1
		result := calcPowInt(newCalcFloat().Abs(base), expInt.Int64())
		if negativeResult {
			result.Neg(result)
		}
		return result, true
	}
	if base.Sign() <= 0 {
		return nil, false
	}
	lnBase, ok := calcLn(base)
	if !ok {
		return nil, false
	}
	product := newCalcFloat().Mul(exponent, lnBase)
	return calcExp(product)
}

func calcPowInt(base *big.Float, exponent int64) *big.Float {
	if exponent < 0 {
		// 调用方保证 |exponent| ≤ 1e6，不会出现 int64 最小值。
		return calcPowInt(newCalcFloat().Quo(calcOne, base), -exponent)
	}
	result := newCalcFloat().SetInt64(1)
	factor := newCalcFloat().Set(base)
	for exponent > 0 {
		if exponent&1 == 1 {
			result = newCalcFloat().Mul(result, factor)
		}
		exponent >>= 1
		if exponent > 0 {
			factor = newCalcFloat().Mul(factor, factor)
		}
	}
	return result
}

func calcFactorial(x *big.Float) (*big.Float, bool) {
	if !x.IsInt() {
		return nil, false
	}
	integer, _ := x.Int(nil)
	if integer.Sign() < 0 || integer.Cmp(calcMaxFactorial) > 0 {
		return nil, false
	}
	n := integer.Int64()
	result := newCalcFloat().SetInt64(1)
	for i := int64(2); i <= n; i++ {
		result = newCalcFloat().Mul(result, newCalcFloat().SetInt64(i))
	}
	return result, true
}

func roundCalcInt(x *big.Float) *big.Int {
	integer, _ := x.Int(nil)
	fraction := newCalcFloat().Sub(x, newCalcFloat().SetInt(integer))
	if fraction.Sign() >= 0 {
		if fraction.Cmp(calcHalf) >= 0 {
			integer.Add(integer, big.NewInt(1))
		}
	} else if fraction.Cmp(calcNegHalf) <= 0 {
		integer.Sub(integer, big.NewInt(1))
	}
	return integer
}

// formatCalcResult 把结果格式化为 30 位有效数字：整数与短小数直接显示，
// 去掉十进制末尾多余的零；极大或极小的数使用科学计数法。
func formatCalcResult(value *big.Float) string {
	if value == nil || value.Sign() == 0 {
		return "0"
	}
	text := value.Text('g', calcDisplayDigits)
	if !strings.ContainsAny(text, "eE") && strings.ContainsRune(text, '.') {
		text = strings.TrimRight(text, "0")
		text = strings.TrimSuffix(text, ".")
	}
	return text
}
