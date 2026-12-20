//go:build windows && (amd64 || arm64)

package filedialog

// winInput 对应 Win32 INPUT 结构（64 位布局）：type + 对齐填充 + 32 字节
// 的联合体，其中键盘输入占前 24 字节，余下 8 字节补齐到 MOUSEINPUT 大小。
type winInput struct {
	typ uint32
	_   uint32
	ki  winKeyboardInput
	_   [8]byte
}

type winKeyboardInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	_           uint32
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
