package tools

import (
	"strings"
	"testing"
)

func TestHeadTailBufferKeepsBothEnds(t *testing.T) {
	buf := newHeadTailBuffer(100)
	head := strings.Repeat("H", 90)
	tail := strings.Repeat("T", 90)
	if _, err := buf.Write([]byte(head)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte(tail)); err != nil {
		t.Fatal(err)
	}
	if !buf.Truncated() {
		t.Fatal("expected truncation")
	}
	got := buf.String()
	if !strings.HasPrefix(got, strings.Repeat("H", 50)) {
		t.Fatalf("head not preserved: %q", got)
	}
	if !strings.HasSuffix(got, strings.Repeat("T", 50)) {
		t.Fatalf("tail not preserved: %q", got)
	}
	if !strings.Contains(got, "bytes omitted") {
		t.Fatalf("missing marker: %q", got)
	}
}

func TestHeadTailBufferSmallWriteUnchanged(t *testing.T) {
	buf := newHeadTailBuffer(1024)
	if _, err := buf.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if buf.Truncated() {
		t.Fatal("unexpected truncation")
	}
	if buf.String() != "hello" {
		t.Fatalf("got %q", buf.String())
	}
}
