package platform

import (
	"bytes"
	"errors"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	EncodingAuto    = "auto"
	EncodingUTF8    = "utf-8"
	EncodingUTF8BOM = "utf-8-bom"
	EncodingUTF16LE = "utf-16le"
	EncodingUTF16BE = "utf-16be"
	EncodingGBK     = "gbk"
	EncodingANSI    = "ansi"
)

var ErrUnknownEncoding = errors.New("unknown text encoding")

func NormalizeEncoding(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", EncodingAuto:
		return EncodingAuto
	case "utf8", "utf-8", "utf_8":
		return EncodingUTF8
	case "utf-8-bom", "utf8-bom", "utf-8-sig", "utf8sig":
		return EncodingUTF8BOM
	case "utf-16", "utf-16le", "utf16", "utf16le", "unicode":
		return EncodingUTF16LE
	case "utf-16be", "utf16be", "big-endian":
		return EncodingUTF16BE
	case "gbk", "gb2312", "gb18030", "cp936", "ansi", "acp":
		return EncodingGBK
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

// Decode detects the encoding and converts text to UTF-8.
func Decode(data []byte) (string, string, error) {
	if len(data) >= 3 && bytes.Equal(data[:3], []byte{0xEF, 0xBB, 0xBF}) {
		return string(data[3:]), EncodingUTF8BOM, nil
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16(data[2:], true), EncodingUTF16LE, nil
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16(data[2:], false), EncodingUTF16BE, nil
	}
	if !hasHighBit(data) {
		// Pure ASCII is valid UTF-8 and identical in every ANSI code page.
		return string(data), EncodingUTF8, nil
	}
	if utf8.Valid(data) {
		text := string(data)
		if containsCJK(text) {
			return text, EncodingUTF8, nil
		}
		if alt, err := ansiDecode(data, cpACP); err == nil && containsCJK(alt) {
			return alt, EncodingANSI, nil
		}
		return text, EncodingUTF8, nil
	}
	if text, err := ansiDecode(data, cpACP); err == nil {
		return text, EncodingANSI, nil
	}
	return string(data), "", errors.New("unable to detect text encoding; pass encoding explicitly")
}

func hasHighBit(data []byte) bool {
	for _, b := range data {
		if b >= 0x80 {
			return true
		}
	}
	return false
}

func DecodeWithEncoding(data []byte, encoding string) (string, string, error) {
	encoding = NormalizeEncoding(encoding)
	if encoding == EncodingAuto {
		return Decode(data)
	}
	switch encoding {
	case EncodingUTF8:
		if !utf8.Valid(data) {
			return "", encoding, errors.New("file is not valid UTF-8")
		}
		return string(data), encoding, nil
	case EncodingUTF8BOM:
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		if !utf8.Valid(data) {
			return "", encoding, errors.New("file is not valid UTF-8")
		}
		return string(data), encoding, nil
	case EncodingUTF16LE:
		if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
			data = data[2:]
		}
		return decodeUTF16(data, true), encoding, nil
	case EncodingUTF16BE:
		if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
			data = data[2:]
		}
		return decodeUTF16(data, false), encoding, nil
	case EncodingGBK:
		text, err := ansiDecode(data, cpACP)
		return text, encoding, err
	default:
		return "", encoding, ErrUnknownEncoding
	}
}

func Encode(text, encoding string) ([]byte, error) {
	encoding = NormalizeEncoding(encoding)
	switch encoding {
	case "", EncodingAuto, EncodingUTF8:
		return []byte(text), nil
	case EncodingUTF8BOM:
		return append([]byte{0xEF, 0xBB, 0xBF}, []byte(text)...), nil
	case EncodingUTF16LE:
		return encodeUTF16(text, true), nil
	case EncodingUTF16BE:
		return encodeUTF16(text, false), nil
	case EncodingGBK:
		return ansiEncode(text, cpACP)
	default:
		return nil, ErrUnknownEncoding
	}
}

func DecodeCommandOutput(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	if !bytes.ContainsRune(data, 0) && utf8.Valid(data) {
		text := string(data)
		if !hasHighBit(data) {
			return text
		}
		if containsCJK(text) {
			return text
		}
		if alt, err := ansiDecode(data, cpOEMCP); err == nil && containsCJK(alt) {
			return alt
		}
		if alt, err := ansiDecode(data, cpACP); err == nil && containsCJK(alt) {
			return alt
		}
		return text
	}
	if text, err := ansiDecode(data, cpOEMCP); err == nil {
		return text
	}
	if text, err := ansiDecode(data, cpACP); err == nil {
		return text
	}
	return string(data)
}

func containsCJK(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
			unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

// LooksBinary is a cheap text heuristic for decoded content.
func LooksBinary(text string) bool {
	if text == "" {
		return false
	}
	count := 0
	control := 0
	for _, r := range text {
		if count >= 8192 {
			break
		}
		count++
		if r == 0 {
			return true
		}
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			control++
		}
	}
	return count > 0 && float64(control)/float64(count) > 0.10
}

func decodeUTF16(data []byte, littleEndian bool) string {
	if len(data)%2 != 0 {
		data = data[:len(data)-1]
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if littleEndian {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		} else {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		}
	}
	return string(utf16.Decode(units))
}

func encodeUTF16(text string, littleEndian bool) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, 0, 2+len(units)*2)
	if littleEndian {
		out = append(out, 0xFF, 0xFE)
		for _, unit := range units {
			out = append(out, byte(unit), byte(unit>>8))
		}
		return out
	}
	out = append(out, 0xFE, 0xFF)
	for _, unit := range units {
		out = append(out, byte(unit>>8), byte(unit))
	}
	return out
}
