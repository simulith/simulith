package ssm

import "testing"

func TestNormalizePath_root(t *testing.T) {
	t.Parallel()
	got, err := NormalizePath("/")
	if err != nil {
		t.Fatalf("NormalizePath(/): %v", err)
	}
	if got != "/" {
		t.Fatalf("got %q", got)
	}
}

func TestMatchParameterByPath_rootPrefix(t *testing.T) {
	t.Parallel()
	if !MatchParameterByPath("/app/demo/x", "/", true) {
		t.Fatal("recursive root should match nested")
	}
	if MatchParameterByPath("/app/demo/x", "/", false) {
		t.Fatal("non-recursive root should not match nested")
	}
	if !MatchParameterByPath("/app", "/", false) {
		t.Fatal("non-recursive root should match /app")
	}
}

func TestMatchParameterByPath(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		recursive bool
		want      bool
	}{
		{"/app/demo/api-url", false, true},
		{"/app/demo/env", false, true},
		{"/app/demo/nested/x", false, false},
		{"/app/demo/nested/x", true, true},
		{"/app/other", false, false},
		{"/app/demo", false, true},
	}
	for _, tc := range cases {
		got := MatchParameterByPath(tc.name, "/app/demo", tc.recursive)
		if got != tc.want {
			t.Errorf("MatchParameterByPath(%q, /app/demo, %v) = %v want %v", tc.name, tc.recursive, got, tc.want)
		}
	}
}

func TestFilterNamesByPath_sorted(t *testing.T) {
	t.Parallel()
	names := []string{"/app/demo/env", "/app/demo/api-url", "/app/other"}
	got := FilterNamesByPath(names, "/app/demo", false)
	if len(got) != 2 || got[0] != "/app/demo/api-url" || got[1] != "/app/demo/env" {
		t.Fatalf("got %v", got)
	}
}

func TestPaginateNames(t *testing.T) {
	t.Parallel()
	names := []string{"/a", "/b", "/c"}
	page, tok := PaginateNames(names, 0, 2)
	if len(page) != 2 || tok == "" {
		t.Fatalf("page1: %v tok=%q", page, tok)
	}
	off, err := ParsePathPageToken(tok)
	if err != nil || off != 2 {
		t.Fatalf("parse: off=%d err=%v", off, err)
	}
	page2, tok2 := PaginateNames(names, off, 2)
	if len(page2) != 1 || tok2 != "" {
		t.Fatalf("page2: %v tok=%q", page2, tok2)
	}
}
