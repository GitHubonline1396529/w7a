package openai

import (
	"encoding/json"
	"testing"
)

func TestUsageNormalizesCacheFields(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want int
	}{
		{"details", `{"prompt_tokens_details":{"cached_tokens":7}}`, 7},
		{"deepseek", `{"prompt_cache_hit_tokens":9}`, 9},
		{"top-level", `{"cached_tokens":11}`, 11},
	}
	for _, tc := range cases {
		var u Usage
		if err := json.Unmarshal([]byte(tc.raw), &u); err != nil {
			t.Fatal(err)
		}
		u.normalize()
		if u.CachedTokens != tc.want {
			t.Fatalf("%s: cached=%d want %d", tc.name, u.CachedTokens, tc.want)
		}
	}
}

func TestUsageAddSumsCache(t *testing.T) {
	a := Usage{PromptTokens: 10, CachedTokens: 3}
	b := Usage{PromptTokens: 5, CachedTokens: 2, PromptCacheHitTokens: 2}
	a.add(&b)
	if a.PromptTokens != 15 || a.CachedTokens != 5 {
		t.Fatalf("usage = %#v", a)
	}
}
