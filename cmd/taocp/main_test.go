package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		out  string
	}{
		{nil, 0, "Usage: taocp"},
		{[]string{"version"}, 0, "taocp dev"},
		{[]string{"--version"}, 0, "taocp dev"},
		{[]string{"version", "x"}, 2, ""},
		{[]string{"nothing"}, 2, ""},
		{[]string{"bench"}, 3, ""},
		{[]string{"fidelity"}, 2, ""},
		{[]string{"eval"}, 2, ""},
		{[]string{"eval", "prove"}, 3, ""},
		{[]string{"eval", "state", "-lean", "no-such-dir"}, 1, "0 signed"},
		{[]string{"fidelity", "sign"}, 3, ""},
		{[]string{"fidelity", "run", "-content", "no-such-dir"}, 1, ""},
		{[]string{"site"}, 2, ""},
		{[]string{"site", "nothing"}, 2, ""},
		{[]string{"status", "-only", "done"}, 2, ""},
		{[]string{"index", "-content", "."}, 2, ""},
		{[]string{"check", "-content", "no-such-dir"}, 1, ""},
		{[]string{"check", "x"}, 2, ""},
	} {
		var out, errb bytes.Buffer
		if got := run(tc.args, &out, &errb); got != tc.code {
			t.Errorf("taocp %v: exit %d, want %d (%s)", tc.args, got, tc.code, errb.String())
		}
		if !strings.Contains(out.String(), tc.out) {
			t.Errorf("taocp %v: the output does not have %q", tc.args, tc.out)
		}
	}
}

func TestNamesAreUnique(t *testing.T) {
	n := names()
	for i := 1; i < len(n); i++ {
		if n[i] == n[i-1] {
			t.Errorf("two commands have the name %s", n[i])
		}
	}
}
