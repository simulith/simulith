package ssm

import "testing"

func TestRegisterAWSParam_dedupesName(t *testing.T) {
	env := &env{awsParams: nil}
	env.registerAWSParam("/app/a")
	env.registerAWSParam("/app/a")
	if len(env.awsParams) != 1 {
		t.Fatalf("expected 1 tracked param, got %d: %v", len(env.awsParams), env.awsParams)
	}
}

func TestUntrackAWSParam_removesAllDuplicates(t *testing.T) {
	env := &env{awsParams: []string{"/a", "/b", "/a"}}
	env.untrackAWSParam("/a")
	if len(env.awsParams) != 1 || env.awsParams[0] != "/b" {
		t.Fatalf("untrack left %v", env.awsParams)
	}
}
