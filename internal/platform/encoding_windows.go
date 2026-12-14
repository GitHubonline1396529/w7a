//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	cpACP   = 0
	cpOEMCP = 1
)

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procMultiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")
	procWideCharToMultiByte = kernel32.NewProc("WideCharToMultiByte")
)

func ansiDecode(data []byte, codePage uint32) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	length, _, err := procMultiByteToWideChar.Call(
		uintptr(codePage),
		0,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)),
		0,
		0,
	)
	if length == 0 {
		return "", fmt.Errorf("MultiByteToWideChar failed: %v", err)
	}
	buf := make([]uint16, int(length))
	written, _, err := procMultiByteToWideChar.Call(
		uintptr(codePage),
		0,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if written == 0 {
		return "", fmt.Errorf("MultiByteToWideChar failed: %v", err)
	}
	return string(utf16.Decode(buf[:int(written)])), nil
}

func ansiEncode(text string, codePage uint32) ([]byte, error) {
	if text == "" {
		return []byte{}, nil
	}
	units := utf16.Encode([]rune(text))
	length, _, err := procWideCharToMultiByte.Call(
		uintptr(codePage),
		0,
		uintptr(unsafe.Pointer(&units[0])),
		uintptr(len(units)),
		0,
		0,
		0,
		0,
	)
	if length == 0 {
		return nil, fmt.Errorf("WideCharToMultiByte failed: %v", err)
	}
	buf := make([]byte, int(length))
	written, _, err := procWideCharToMultiByte.Call(
		uintptr(codePage),
		0,
		uintptr(unsafe.Pointer(&units[0])),
		uintptr(len(units)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		0,
		0,
	)
	if written == 0 {
		return nil, fmt.Errorf("WideCharToMultiByte failed: %v", err)
	}
	return buf[:int(written)], nil
}
