package cloudformation

import (
	"net/url"
	"testing"
)

func TestParseParameters(t *testing.T) {
	t.Parallel()
	vals := url.Values{
		"Parameters.member.1.ParameterKey":   {"Stage"},
		"Parameters.member.1.ParameterValue": {"dev"},
		"Parameters.member.2.ParameterKey":   {"Service"},
		"Parameters.member.2.ParameterValue": {"hello"},
	}
	params := parseParameters(vals)
	if len(params) != 2 || params[0].Key != "Stage" || params[1].Value != "hello" {
		t.Fatalf("parseParameters: %+v", params)
	}
}

func TestMemberValues(t *testing.T) {
	t.Parallel()
	vals := url.Values{
		"Capabilities.member.1": {"CAPABILITY_IAM"},
		"Capabilities.member.2": {"CAPABILITY_NAMED_IAM"},
	}
	caps := memberValues(vals, "Capabilities")
	if len(caps) != 2 || caps[0] != "CAPABILITY_IAM" {
		t.Fatalf("memberValues: %+v", caps)
	}
}
