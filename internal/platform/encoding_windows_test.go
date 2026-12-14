//go:build windows

package platform

import "testing"

func TestGBKRoundTrip(t *testing.T) {
	data, err := Encode("中文测试", EncodingGBK)
	if err != nil {
		t.Fatal(err)
	}
	text, enc, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if text != "中文测试" {
		t.Fatalf("Decode = %q", text)
	}
	if enc != EncodingANSI {
		t.Fatalf("encoding = %q", enc)
	}
}

func TestDecodeCommandOutputGBK(t *testing.T) {
	data, err := Encode("目录", EncodingGBK)
	if err != nil {
		t.Fatal(err)
	}
	if got := DecodeCommandOutput(data); got != "目录" {
		t.Fatalf("DecodeCommandOutput = %q", got)
	}
}
