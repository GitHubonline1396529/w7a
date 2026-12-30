//go:build !windows

package platform

import "runtime"

// HostOS reports the Go runtime platform on systems without Windows version
// APIs.
func HostOS() OSInfo {
	return OSInfo{Family: runtime.GOOS, Arch: runtime.GOARCH}
}
