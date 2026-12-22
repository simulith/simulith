package ec2

import (
	"net/url"
	"testing"
)

func TestMemberValues_indexedAndMemberForms(t *testing.T) {
	t.Parallel()
	member := url.Values{
		"VpcEndpointId.member.1": {"vpce-aaa"},
		"VpcEndpointId.member.2": {"vpce-bbb"},
	}
	got := memberValues(member, "VpcEndpointId")
	if len(got) != 2 || got[0] != "vpce-aaa" || got[1] != "vpce-bbb" {
		t.Fatalf("member form: %#v", got)
	}

	indexed := url.Values{
		"VpcEndpointId.1": {"vpce-ccc"},
		"VpcEndpointId.2": {"vpce-ddd"},
	}
	got = memberValues(indexed, "VpcEndpointId")
	if len(got) != 2 || got[0] != "vpce-ccc" || got[1] != "vpce-ddd" {
		t.Fatalf("indexed form: %#v", got)
	}
}
