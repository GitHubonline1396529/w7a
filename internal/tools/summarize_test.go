package tools

import (
	"strings"
	"testing"
)

func TestSummarizeKeepsHeadTailAndKeyLines(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 200; i++ {
		switch i {
		case 1:
			b.WriteString("go test ./...\n")
		case 100:
			b.WriteString("internal/foo/bar.go:42: undefined: Missing\n")
		case 200:
			b.WriteString("FAIL\tw7a/internal/foo\t0.12s\n")
		default:
			b.WriteString("ordinary output line\n")
		}
	}
	out := b.String()
	got, changed := SummarizeToolOutput(out, 1200)
	if !changed {
		t.Fatal("expected output to be summarized")
	}
	for _, want := range []string{"go test ./...", "bar.go:42", "FAIL", "omitted"} {
		if !strings.Contains(got, want) {
			t.Fatalf("summary missing %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "ordinary output line") > 60 {
		t.Fatalf("middle filler was not removed (count=%d):\n%s", strings.Count(got, "ordinary output line"), got)
	}
	if len(got) > 1200+4096 {
		t.Fatalf("summary too large: %d", len(got))
	}
}

func TestSummarizeShortOutputUnchanged(t *testing.T) {
	out := "short\n"
	got, changed := SummarizeToolOutput(out, 100)
	if changed || got != out {
		t.Fatalf("got %q changed=%v", got, changed)
	}
}

func TestSummarizeHandlesLongSingleLine(t *testing.T) {
	out := strings.Repeat("好", 5000)
	got, changed := SummarizeToolOutput(out, 500)
	if !changed {
		t.Fatal("expected change")
	}
	if !strings.Contains(got, "bytes omitted") {
		t.Fatalf("missing omission marker: %q", got)
	}
	if len(got) > 2000 {
		t.Fatalf("summary too large: %d", len(got))
	}
}
