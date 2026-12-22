package ec2

import (
	"context"
	"fmt"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

// sshIngressAllowed checks security group ingress rules for TCP port 22 reachability.
// Groups with no ingress rules are allowed (common Terraform sg with egress-only).
func sshIngressAllowed(ctx context.Context, store state.EC2Store, sgIDs []string) error {
	if len(sgIDs) == 0 {
		return nil
	}
	hasIngress := false
	allowsSSH := false
	for _, sgID := range sgIDs {
		sg, err := store.GetSecurityGroup(ctx, sgID)
		if err != nil {
			return err
		}
		for _, r := range sg.Rules {
			if r.IsEgress {
				continue
			}
			hasIngress = true
			if ruleAllowsSSH(r) {
				allowsSSH = true
				break
			}
		}
		if allowsSSH {
			return nil
		}
	}
	if !hasIngress {
		return nil
	}
	return fmt.Errorf("security group ingress does not allow tcp/22 (required for SSH sidecar)")
}

func ruleAllowsSSH(r state.StoredEC2SecurityGroupRule) bool {
	proto := strings.ToLower(strings.TrimSpace(r.IPProtocol))
	if proto == "-1" || proto == "all" {
		return true
	}
	if proto != "tcp" {
		return false
	}
	from, to := r.FromPort, r.ToPort
	if from == 0 && to == 0 {
		return true
	}
	return from <= 22 && to >= 22
}