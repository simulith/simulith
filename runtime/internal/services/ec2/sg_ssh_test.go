package ec2

import (
	"context"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestSSHIngressAllowed(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := context.Background()

	if err := sshIngressAllowed(ctx, store, nil); err != nil {
		t.Fatalf("empty sg: %v", err)
	}

	// Egress-only SG (instance-min pattern) — allow.
	sg := state.StoredEC2SecurityGroup{GroupID: "sg-test", VPCID: "vpc-1", GroupName: "t", Description: "t", CreatedAt: "now"}
	if err := store.CreateSecurityGroup(ctx, sg); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSecurityGroupRules(ctx, "sg-test", []state.StoredEC2SecurityGroupRule{
		{RuleID: "sgr-1", GroupID: "sg-test", IsEgress: true, IPProtocol: "-1", FromPort: 0, ToPort: 0, CIDRIPv4: "0.0.0.0/0"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := sshIngressAllowed(ctx, store, []string{"sg-test"}); err != nil {
		t.Fatalf("egress only: %v", err)
	}

	sg2 := state.StoredEC2SecurityGroup{GroupID: "sg-block", VPCID: "vpc-1", GroupName: "b", Description: "b", CreatedAt: "now"}
	if err := store.CreateSecurityGroup(ctx, sg2); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSecurityGroupRules(ctx, "sg-block", []state.StoredEC2SecurityGroupRule{
		{RuleID: "sgr-2", GroupID: "sg-block", IPProtocol: "tcp", FromPort: 443, ToPort: 443, CIDRIPv4: "0.0.0.0/0"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := sshIngressAllowed(ctx, store, []string{"sg-block"}); err == nil {
		t.Fatal("expected block for 443-only ingress")
	}

	sg3 := state.StoredEC2SecurityGroup{GroupID: "sg-ssh", VPCID: "vpc-1", GroupName: "s", Description: "s", CreatedAt: "now"}
	if err := store.CreateSecurityGroup(ctx, sg3); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSecurityGroupRules(ctx, "sg-ssh", []state.StoredEC2SecurityGroupRule{
		{RuleID: "sgr-3", GroupID: "sg-ssh", IPProtocol: "tcp", FromPort: 22, ToPort: 22, CIDRIPv4: "0.0.0.0/0"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := sshIngressAllowed(ctx, store, []string{"sg-ssh"}); err != nil {
		t.Fatalf("ssh ingress: %v", err)
	}
}