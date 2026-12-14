//go:build !windows

package platform

import "errors"

const (
	cpACP   = 0
	cpOEMCP = 1
)

func ansiDecode(_ []byte, _ uint32) (string, error) {
	return "", errors.New("ANSI code page conversion is only available on Windows")
}

func ansiEncode(_ string, _ uint32) ([]byte, error) {
	return nil, errors.New("ANSI code page conversion is only available on Windows")
}
