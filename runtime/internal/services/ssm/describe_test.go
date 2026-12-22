package ssm

import "testing"

func TestMatchDescribeFilters(t *testing.T) {
	t.Parallel()
	meta := map[string]any{"Name": "/app/demo/env", "Type": "String"}
	filters := []parameterStringFilter{{
		Key: "Name", Option: "Equals", Values: []string{"/app/demo/env"},
	}}
	if !MatchDescribeFilters(meta, filters) {
		t.Fatal("expected name match")
	}
	if MatchDescribeFilters(meta, []parameterStringFilter{{
		Key: "Name", Option: "Equals", Values: []string{"/app/other"},
	}}) {
		t.Fatal("expected no name match")
	}
	if !MatchDescribeFilters(map[string]any{"Name": "/x", "Type": "String"}, nil) {
		t.Fatal("empty filters match all")
	}
	typeFilters := []parameterStringFilter{{
		Key: "Type", Option: "Equals", Values: []string{"SecureString"},
	}}
	if MatchDescribeFilters(meta, typeFilters) {
		t.Fatal("expected no type match")
	}
	meta["Type"] = "SecureString"
	if !MatchDescribeFilters(meta, typeFilters) {
		t.Fatal("expected type match")
	}
	if MatchDescribeFilters(meta, []parameterStringFilter{{Key: "Path", Option: "Equals", Values: []string{"/"}}}) {
		t.Fatal("unsupported filter key should not match")
	}
}