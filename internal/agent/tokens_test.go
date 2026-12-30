package agent

import (
	"strings"
	"testing"

	"w7a/internal/openai"
)

func TestEstimateTokensCJKAndASCII(t *testing.T) {
	ascii := strings.Repeat("a", 360)
	if got := EstimateTokens(ascii); got < 95 || got > 105 {
		t.Fatalf("ASCII estimate = %d, want ~100", got)
	}
	cjk := strings.Repeat("中", 100)
	if got := EstimateTokens(cjk); got < 120 || got > 130 {
		t.Fatalf("CJK estimate = %d, want ~125", got)
	}
	if EstimateTokens("") != 0 {
		t.Fatal("empty string should be 0 tokens")
	}
}

func TestEstimateMessageTokensIncludesReasoning(t *testing.T) {
	m := openai.Message{Role: "assistant", Content: "hello", ReasoningContent: strings.Repeat("思", 100)}
	without := openai.Message{Role: "assistant", Content: "hello"}
	if EstimateMessageTokens(m) <= EstimateMessageTokens(without)+100 {
		t.Fatalf("reasoning not counted: %d vs %d", EstimateMessageTokens(m), EstimateMessageTokens(without))
	}
}

func TestCalibrationClampAndSmoothing(t *testing.T) {
	a := &Agent{}
	a.updateCalibration(100, 200)
	if a.calibrationRatio() != 2.0 {
		t.Fatalf("ratio = %v, want 2.0 after clamp", a.calibrationRatio())
	}
	a2 := &Agent{}
	a2.updateCalibration(100, 150)
	if a2.calibrationRatio() != 1.5 {
		t.Fatalf("first ratio = %v, want 1.5", a2.calibrationRatio())
	}
	a2.updateCalibration(100, 50)
	if a2.calibrationRatio() < 0.5 || a2.calibrationRatio() > 2.0 {
		t.Fatalf("ratio out of range: %v", a2.calibrationRatio())
	}
	// 1.5 * 0.5 + 0.5 * 0.5 = 1.0
	if a2.calibrationRatio() != 1.0 {
		t.Fatalf("smoothed ratio = %v, want 1.0", a2.calibrationRatio())
	}
}
