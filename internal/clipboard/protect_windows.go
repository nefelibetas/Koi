//go:build windows

package clipboard

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
)

const (
	// CRYPTPROTECT_UI_FORBIDDEN 禁止 DPAPI 弹出任何交互界面。
	cryptProtectUIForbidden = 0x1
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func blobOf(data []byte) dataBlob {
	if len(data) == 0 {
		return dataBlob{}
	}
	return dataBlob{cbData: uint32(len(data)), pbData: &data[0]}
}

// protect 使用 Windows DPAPI 当前用户范围加密，只有同一 Windows 用户能解密。
func protect(data []byte) ([]byte, error) {
	return dpapiCall(procCryptProtectData, data)
}

func unprotect(data []byte) ([]byte, error) {
	return dpapiCall(procCryptUnprotectData, data)
}

func dpapiCall(proc *syscall.LazyProc, data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("clipboard history: empty payload")
	}
	in := blobOf(data)
	var out dataBlob
	r1, _, callErr := proc.Call(
		uintptr(unsafe.Pointer(&in)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(data)
	if r1 == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return nil, callErr
		}
		return nil, errors.New("clipboard history: DPAPI call failed")
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	if out.pbData == nil || out.cbData == 0 {
		return nil, errors.New("clipboard history: DPAPI returned empty data")
	}
	result := make([]byte, out.cbData)
	copy(result, unsafe.Slice(out.pbData, int(out.cbData)))
	return result, nil
}
