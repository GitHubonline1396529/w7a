//go:build windows

package tools

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	versionDLL                  = syscall.NewLazyDLL("version.dll")
	advancedapiDLL              = syscall.NewLazyDLL("advapi32.dll")
	procGetFileVersionInfoSizeW = versionDLL.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfoW     = versionDLL.NewProc("GetFileVersionInfoW")
	procVerQueryValueW          = versionDLL.NewProc("VerQueryValueW")
	procRegOpenKeyExW           = advancedapiDLL.NewProc("RegOpenKeyExW")
	procRegQueryValueExW        = advancedapiDLL.NewProc("RegQueryValueExW")
	procRegCloseKey             = advancedapiDLL.NewProc("RegCloseKey")
)

const (
	hkeyLocalMachine = 0x80000002
	keyRead          = 0x20019
	keyWow6464       = 0x0100
)

// powerShellRegistryVersion is the authoritative source: Windows registers
// PowerShell 2 under ...\1 and PowerShell 3+ under ...\3, and the value stays
// correct even when powershell.exe's PE version is pinned at 6.2 for
// compatibility (Windows 10 reports 6.2 in VS_FIXEDFILEINFO).
func powerShellRegistryVersion() (string, int, bool) {
	keys := []string{
		`SOFTWARE\Microsoft\PowerShell\3\PowerShellEngine`,
		`SOFTWARE\Microsoft\PowerShell\1\PowerShellEngine`,
	}
	accesses := []uintptr{keyRead | keyWow6464, keyRead}
	for _, access := range accesses {
		for _, key := range keys {
			if value, ok := readRegistryString(hkeyLocalMachine, key, "PowerShellVersion", access); ok {
				return value, parseMajor(value), true
			}
		}
	}
	return "", 0, false
}

func readRegistryString(root uintptr, key, name string, access uintptr) (string, bool) {
	keyPtr, err := syscall.UTF16PtrFromString(key)
	if err != nil {
		return "", false
	}
	var handle syscall.Handle
	rc, _, _ := procRegOpenKeyExW.Call(root, uintptr(unsafe.Pointer(keyPtr)), 0, access, uintptr(unsafe.Pointer(&handle)))
	if rc != 0 {
		return "", false
	}
	defer procRegCloseKey.Call(uintptr(handle))

	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false
	}
	var valueType uint32
	var size uint32
	rc, _, _ = procRegQueryValueExW.Call(
		uintptr(handle), uintptr(unsafe.Pointer(namePtr)), 0,
		uintptr(unsafe.Pointer(&valueType)), 0, uintptr(unsafe.Pointer(&size)))
	if rc != 0 || size == 0 {
		return "", false
	}
	buf := make([]uint16, size/2+1)
	rc, _, _ = procRegQueryValueExW.Call(
		uintptr(handle), uintptr(unsafe.Pointer(namePtr)), 0,
		uintptr(unsafe.Pointer(&valueType)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if rc != 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

type vsFixedFileInfo struct {
	Signature        uint32
	StrucVersion     uint32
	FileVersionMS    uint32
	FileVersionLS    uint32
	ProductVersionMS uint32
	ProductVersionLS uint32
	FileFlagsMask    uint32
	FileFlags        uint32
	FileOS           uint32
	FileType         uint32
	FileSubtype      uint32
	FileDateMS       uint32
	FileDateLS       uint32
}

// powerShellFileVersion reads powershell.exe's PE version resource without
// starting a process. Starting PowerShell just to ask for its version costs
// 0.5~2s on a legacy machine, which used to be paid on every w7a launch.
func powerShellFileVersion(path string) (major, minor, build int, ok bool) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, 0, false
	}
	size, _, _ := procGetFileVersionInfoSizeW.Call(uintptr(unsafe.Pointer(name)), 0)
	if size == 0 {
		return 0, 0, 0, false
	}
	buf := make([]byte, size)
	okCall, _, _ := procGetFileVersionInfoW.Call(
		uintptr(unsafe.Pointer(name)), 0, uintptr(size), uintptr(unsafe.Pointer(&buf[0])))
	if okCall == 0 {
		return 0, 0, 0, false
	}

	sub, err := syscall.UTF16PtrFromString(`\`)
	if err != nil {
		return 0, 0, 0, false
	}
	var info unsafe.Pointer
	var infoLen uint32
	okCall, _, _ = procVerQueryValueW.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(sub)),
		uintptr(unsafe.Pointer(&info)),
		uintptr(unsafe.Pointer(&infoLen)))
	if okCall == 0 || info == nil {
		return 0, 0, 0, false
	}

	fixed := (*vsFixedFileInfo)(info)
	return int(fixed.FileVersionMS >> 16), int(fixed.FileVersionMS & 0xffff), int(fixed.FileVersionLS >> 16), true
}

// powerShellVersionName maps the powershell.exe file version to the PowerShell
// product version. Windows 7 ships 6.1 (PowerShell 2.0); later releases update
// the same executable to 6.2/6.3 or 10.0.
func powerShellVersionName(major, minor, build int) (string, int) {
	switch {
	case major >= 10:
		return "5.1", 5
	case major == 6 && minor >= 3:
		return "4.0", 4
	case major == 6 && minor >= 2:
		return "3.0", 3
	case major > 0:
		return fmt.Sprintf("%d.%d.%d", major, minor, build), 2
	}
	return "", 0
}
