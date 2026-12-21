package main

import "testing"

func TestApplyBreakNeedsExactlyOneMatch(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		wantErr   bool
	}{
		{"one match", "a { x: 1; }", false},
		{"no match", "a { y: 1; }", true},
		{"two matches", "a { x: 1; } b { x: 1; }", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := applyBreak(tc.src, "x: 1;", "x: 2;")
			if (err != nil) != tc.wantErr {
				t.Fatalf("applyBreak(%q, ...) error = %v, want error %t", tc.src, err, tc.wantErr)
			}
			if !tc.wantErr && got != "a { x: 2; }" {
				t.Errorf("applyBreak(%q, ...) = %q, want %q", tc.src, got, "a { x: 2; }")
			}
		})
	}
}

func TestFailedMatchesOnlyTheNamedTest(t *testing.T) {
	for _, tc := range []struct {
		out  string
		want bool
	}{
		{"--- FAIL: TestLinks (0.07s)", true},
		{"--- FAIL: TestLinksExtra (0.07s)", false},
		{"    --- FAIL: TestLinks/fragments (0.01s)", false},
		{"FAIL rednafi.com/tests [build failed]", false},
	} {
		if got := failed(tc.out, "TestLinks"); got != tc.want {
			t.Errorf("failed(%q, TestLinks) = %t, want %t", tc.out, got, tc.want)
		}
	}
}
