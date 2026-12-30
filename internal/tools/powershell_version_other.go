//go:build !windows

package tools

func powerShellFileVersion(path string) (major, minor, build int, ok bool) {
	return 0, 0, 0, false
}

func powerShellRegistryVersion() (string, int, bool) {
	return "", 0, false
}

func powerShellVersionName(major, minor, build int) (string, int) {
	return "", 0
}
