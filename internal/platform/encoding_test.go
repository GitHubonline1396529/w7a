package platform

import (
	"strings"
	"testing"
)

func TestDecodeUTF8AndBOM(t *testing.T) {
	text, enc, err := Decode([]byte("hello"))
	if err != nil || text != "hello" || enc != EncodingUTF8 {
		t.Fatalf("Decode = %q, %q, %v", text, enc, err)
	}
	text, enc, err = Decode([]byte{0xEF, 0xBB, 0xBF, 'h', 'i'})
	if err != nil || text != "hi" || enc != EncodingUTF8BOM {
		t.Fatalf("BOM Decode = %q, %q, %v", text, enc, err)
	}
}

func TestDecodeUTF16LE(t *testing.T) {
	data, err := Encode("中文", EncodingUTF16LE)
	if err != nil {
		t.Fatal(err)
	}
	text, enc, err := Decode(data)
	if err != nil || text != "中文" || enc != EncodingUTF16LE {
		t.Fatalf("Decode = %q, %q, %v", text, enc, err)
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	for _, enc := range []string{EncodingUTF8, EncodingUTF8BOM, EncodingUTF16LE, EncodingUTF16BE} {
		data, err := Encode("hello 中文", enc)
		if err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		text, got, err := Decode(data)
		if err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		if text != "hello 中文" || got != enc {
			t.Fatalf("%s: got %q as %q", enc, text, got)
		}
	}
}

func TestLooksBinary(t *testing.T) {
	if LooksBinary("normal text\n") {
		t.Fatal("normal text marked binary")
	}
	if !LooksBinary("abc\x00def") {
		t.Fatal("NUL should be binary")
	}
}

func TestNormalizeEncoding(t *testing.T) {
	for input, want := range map[string]string{
		"":            EncodingAuto,
		"utf8":        EncodingUTF8,
		"UTF-8-BOM":   EncodingUTF8BOM,
		"gb2312":      EncodingGBK,
		"cp936":       EncodingGBK,
		"utf-16":      EncodingUTF16LE,
		"unknown-enc": "unknown-enc",
	} {
		if got := NormalizeEncoding(input); got != want {
			t.Fatalf("NormalizeEncoding(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDecodeWithExplicitUTF8(t *testing.T) {
	text, enc, err := DecodeWithEncoding([]byte("hello"), "utf-8")
	if err != nil || text != "hello" || enc != EncodingUTF8 {
		t.Fatalf("DecodeWithEncoding = %q, %q, %v", text, enc, err)
	}
	if _, _, err := DecodeWithEncoding([]byte{0xFF, 0xFE}, "utf-8"); err == nil {
		t.Fatal("invalid UTF-8 should fail")
	}
	if !strings.Contains(ErrUnknownEncoding.Error(), "encoding") {
		t.Fatal("unexpected error text")
	}
}
