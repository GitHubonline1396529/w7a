//go:build windows

package platform

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

type rtlOSVersionInfoW struct {
	OSVersionInfoSize uint32
	MajorVersion      uint32
	MinorVersion      uint32
	BuildNumber       uint32
	PlatformID        uint32
	CSDVersion        [128]uint16
}

var (
	hostOnce          sync.Once
	hostInfo          OSInfo
	ntdll             = syscall.NewLazyDLL("ntdll.dll")
	procRtlGetVersion = ntdll.NewProc("RtlGetVersion")
)

// HostOS reports the real Windows version. GetVersionEx lies without an
// application manifest, so RtlGetVersion is used instead.
func HostOS() OSInfo {
	hostOnce.Do(func() { hostInfo = detectHostOS() })
	return hostInfo
}

func detectHostOS() OSInfo {
	info := OSInfo{Arch: runtime.GOARCH}
	var vi rtlOSVersionInfoW
	vi.OSVersionInfoSize = uint32(unsafe.Sizeof(vi))
	ret, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&vi)))
	if ret != 0 {
		info.Family = "windows"
		return info
	}
	info.Major = vi.MajorVersion
	info.Minor = vi.MinorVersion
	info.Build = vi.BuildNumber
	info.Family = familyForVersion(info.Major, info.Minor, info.Build)
	return info
}
