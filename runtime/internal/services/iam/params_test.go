package iam

import (
	"net/url"
	"reflect"
	"testing"
)

func TestParseIAMTags_memberAndFlat(t *testing.T) {
	t.Parallel()
	member := url.Values{
		"Tags.member.1.Key":   {"Environment"},
		"Tags.member.1.Value": {"dev"},
		"Tags.member.2.Key":   {"Name"},
		"Tags.member.2.Value": {"proxy-role"},
	}
	got := parseIAMTags(member)
	want := map[string]string{"Environment": "dev", "Name": "proxy-role"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("member tags: got %v want %v", got, want)
	}

	flat := url.Values{
		"Tags.1.Key":   {"CostCenter"},
		"Tags.1.Value": {"123"},
	}
	got2 := parseIAMTags(flat)
	if !reflect.DeepEqual(got2, map[string]string{"CostCenter": "123"}) {
		t.Fatalf("flat tags: got %v", got2)
	}
}

func TestParseIAMTagKeys(t *testing.T) {
	t.Parallel()
	vals := url.Values{
		"TagKeys.member.1": {"a"},
		"TagKeys.member.2": {"b"},
	}
	got := parseIAMTagKeys(vals)
	if !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("got %v", got)
	}
}