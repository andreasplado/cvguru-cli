package main

import "testing"

func TestExplain(t *testing.T) {
	for in, want := range map[string]string{
		"keyword,category":            "matches: keywords, category",
		"low_salary:keyword,location": "not applied: salary below your minimum; matches: keywords, location",
		"ai+profile":                  "matches: AI review, profile match",
		"no_cv":                       "no CV on your account — upload one on cvguru.ee",
		"":                            "",
	} {
		if got := explain(in); got != want {
			t.Errorf("explain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStrs(t *testing.T) {
	if got := strs([]string{"a", "b"}); len(got) != 2 {
		t.Fatal("[]string lost")
	}
	if got := strs([]any{"a", 1.0}); got[1] != "1" {
		t.Fatal(got)
	}
}
