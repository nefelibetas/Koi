//go:build windows && (386 || arm)

package filedialog

// winInput 对应 Win32 INPUT 结构（32 位布局）：type 后直接跟联合体；
// MOUSEINPUT 占 24 字节，键盘输入 16 字节后补齐。
type winInput struct {
	typ uint32
	ki  winKeyboardInput
	_   [8]byte
}

type winKeyboardInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

func newKeyInput(vk uint16, up bool) winInput {
	var in winInput
	in.typ = 1 // INPUT_KEYBOARD
	in.ki.wVk = vk
	if up {
		in.ki.dwFlags = keyEventFKeyUp
	}
	return in
}

func newUnicodeInput(code uint16, up bool) winInput {
	var in winInput
	in.typ = 1 // INPUT_KEYBOARD
	in.ki.wScan = code
	in.ki.dwFlags = keyEventUnicode
	if up {
		in.ki.dwFlags |= keyEventFKeyUp
	}
	return in
}
