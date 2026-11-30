package semver

import "testing"

func TestExtract(t *testing.T) {
	cases := []struct {
		in   string
		want Version
		ok   bool
	}{
		{"go version go1.27.2 windows/amd64", Version{1, 27, 2}, true},
		{"v24.19.0", Version{24, 19, 0}, true},
		{"Python 3.13.15", Version{3, 13, 15}, true},
		{"rustc 1.98.1 (797e8a9bc 2026-08-05)", Version{1, 98, 1}, true},
		{"20", Version{20, 0, 0}, true},
		{"no version here", Version{}, false},
	}
	for _, tc := range cases {
		got, ok := Extract(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("Extract(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSatisfies(t *testing.T) {
	cases := []struct {
		ver  Version
		expr string
		want bool
	}{
		{Version{24, 19, 0}, ">=20.0.0", true},
		{Version{18, 0, 0}, ">=20.0.0", false},
		{Version{3, 13, 15}, ">=3.11, <3.14", true},
		{Version{3, 14, 0}, ">=3.11, <3.14", false},
		{Version{1, 5, 2}, "^1.2.3", true},
		{Version{2, 0, 0}, "^1.2.3", false},
		{Version{0, 2, 5}, "^0.2.3", true},
		{Version{0, 3, 0}, "^0.2.3", false},
		{Version{1, 2, 9}, "~1.2.3", true},
		{Version{1, 3, 0}, "~1.2.3", false},
		{Version{20, 5, 1}, "20.x", true},
		{Version{22, 0, 0}, "^18.0.0 || >=20.0.0", true},
		{Version{16, 0, 0}, "^18.0.0 || >=20.0.0", false},
		{Version{1, 0, 0}, "*", true},
	}
	for _, tc := range cases {
		got, err := Satisfies(tc.ver, tc.expr)
		if err != nil {
			t.Errorf("Satisfies(%v, %q) unexpected err: %v", tc.ver, tc.expr, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Satisfies(%v, %q) = %v, want %v", tc.ver, tc.expr, got, tc.want)
		}
	}

	if _, err := Satisfies(Version{1, 0, 0}, ">=invalid"); err == nil {
		t.Error("expected error on invalid constraint")
	}
}
