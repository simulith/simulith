package seed

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func applyVPC(ctx context.Context, store *state.SQLiteStore, fixture VPCFixture, opts ApplyOptions) error {
	if len(fixture.VPCs) == 0 && len(fixture.Subnets) == 0 && len(fixture.SecurityGroups) == 0 {
		return nil
	}

	region := opts.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, v := range fixture.VPCs {
		cidr := strings.TrimSpace(v.CIDRBlock)
		if cidr == "" {
			return fmt.Errorf("vpc.vpcs[%d].cidrBlock is required", i)
		}
		vpcID := strings.TrimSpace(v.ID)
		if vpcID == "" {
			id, err := newSeedEC2ID("vpc-")
			if err != nil {
				return fmt.Errorf("vpc.vpcs[%d]: generate id: %w", i, err)
			}
			vpcID = id
		}
		if _, err := store.GetVPC(ctx, vpcID); err == nil {
			return fmt.Errorf("vpc.vpcs[%d] %q already exists", i, vpcID)
		} else if !errors.Is(err, state.ErrEC2VPCNotFound) {
			return fmt.Errorf("vpc.vpcs[%d] %q: %w", i, vpcID, err)
		}

		rtID, err := newSeedEC2ID("rtb-")
		if err != nil {
			return fmt.Errorf("vpc.vpcs[%d] %q route table: %w", i, vpcID, err)
		}
		enableDNS := true
		if v.EnableDNSSupport != nil {
			enableDNS = *v.EnableDNSSupport
		}
		enableHostnames := false
		if v.EnableDNSHostnames != nil {
			enableHostnames = *v.EnableDNSHostnames
		}
		now := time.Now().UTC().Format(time.RFC3339)
		vpc := state.StoredEC2VPC{
			VPCID:              vpcID,
			CIDRBlock:          cidr,
			State:              "available",
			EnableDNSSupport:   enableDNS,
			EnableDNSHostnames: enableHostnames,
			DefaultRouteTable:  rtID,
			OwnerID:            accountID,
			Tags:               v.Tags,
			CreatedAt:          now,
		}
		mainRT := state.StoredEC2RouteTable{
			RouteTableID: rtID,
			VPCID:        vpcID,
			Main:         true,
			Tags:         map[string]string{},
			CreatedAt:    now,
		}
		if err := store.CreateVPC(ctx, vpc, mainRT); err != nil {
			return fmt.Errorf("vpc.vpcs[%d] %q: %w", i, vpcID, err)
		}
		_ = region // reserved for future tag/ARN helpers
	}

	for i, sn := range fixture.Subnets {
		vpcID := strings.TrimSpace(sn.VPCID)
		cidr := strings.TrimSpace(sn.CIDRBlock)
		if vpcID == "" {
			return fmt.Errorf("vpc.subnets[%d].vpcId is required", i)
		}
		if cidr == "" {
			return fmt.Errorf("vpc.subnets[%d].cidrBlock is required", i)
		}
		if _, err := store.GetVPC(ctx, vpcID); err != nil {
			return fmt.Errorf("vpc.subnets[%d] vpc %q: %w", i, vpcID, err)
		}
		subnetID := strings.TrimSpace(sn.ID)
		if subnetID == "" {
			id, err := newSeedEC2ID("subnet-")
			if err != nil {
				return fmt.Errorf("vpc.subnets[%d]: generate id: %w", i, err)
			}
			subnetID = id
		}
		if _, err := store.GetSubnet(ctx, subnetID); err == nil {
			return fmt.Errorf("vpc.subnets[%d] %q already exists", i, subnetID)
		} else if !errors.Is(err, state.ErrEC2SubnetNotFound) {
			return fmt.Errorf("vpc.subnets[%d] %q: %w", i, subnetID, err)
		}
		az := strings.TrimSpace(sn.AvailabilityZone)
		if az == "" {
			az = region + "a"
		}
		mapPublic := false
		if sn.MapPublicIPOnLaunch != nil {
			mapPublic = *sn.MapPublicIPOnLaunch
		}
		subnet := state.StoredEC2Subnet{
			SubnetID:                subnetID,
			VPCID:                   vpcID,
			CIDRBlock:               cidr,
			AvailabilityZone:        az,
			MapPublicIPOnLaunch:     mapPublic,
			State:                   "available",
			AvailableIPAddressCount: 251,
			Tags:                    sn.Tags,
			CreatedAt:               time.Now().UTC().Format(time.RFC3339),
		}
		if err := store.CreateSubnet(ctx, subnet); err != nil {
			return fmt.Errorf("vpc.subnets[%d] %q: %w", i, subnetID, err)
		}
	}

	for i, g := range fixture.SecurityGroups {
		name := strings.TrimSpace(g.GroupName)
		vpcID := strings.TrimSpace(g.VPCID)
		if name == "" {
			return fmt.Errorf("vpc.securityGroups[%d].groupName is required", i)
		}
		if vpcID == "" {
			return fmt.Errorf("vpc.securityGroups[%d].vpcId is required", i)
		}
		if _, err := store.GetVPC(ctx, vpcID); err != nil {
			return fmt.Errorf("vpc.securityGroups[%d] vpc %q: %w", i, vpcID, err)
		}
		groupID := strings.TrimSpace(g.ID)
		if groupID == "" {
			id, err := newSeedEC2ID("sg-")
			if err != nil {
				return fmt.Errorf("vpc.securityGroups[%d]: generate id: %w", i, err)
			}
			groupID = id
		}
		if _, err := store.GetSecurityGroup(ctx, groupID); err == nil {
			return fmt.Errorf("vpc.securityGroups[%d] %q already exists", i, groupID)
		} else if !errors.Is(err, state.ErrEC2SecurityGroupNotFound) {
			return fmt.Errorf("vpc.securityGroups[%d] %q: %w", i, groupID, err)
		}
		sg := state.StoredEC2SecurityGroup{
			GroupID:     groupID,
			VPCID:       vpcID,
			GroupName:   name,
			Description: g.Description,
			Tags:        g.Tags,
			CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		}
		if err := store.CreateSecurityGroup(ctx, sg); err != nil {
			return fmt.Errorf("vpc.securityGroups[%d] %q: %w", i, groupID, err)
		}
		ingress, err := seedSecurityGroupRules(groupID, g.IngressRules, false)
		if err != nil {
			return fmt.Errorf("vpc.securityGroups[%d] %q ingress: %w", i, groupID, err)
		}
		if len(ingress) > 0 {
			if err := store.AddSecurityGroupRules(ctx, groupID, ingress); err != nil {
				return fmt.Errorf("vpc.securityGroups[%d] %q ingress: %w", i, groupID, err)
			}
		}
		egress, err := seedSecurityGroupRules(groupID, g.EgressRules, true)
		if err != nil {
			return fmt.Errorf("vpc.securityGroups[%d] %q egress: %w", i, groupID, err)
		}
		if len(egress) > 0 {
			if err := store.AddSecurityGroupRules(ctx, groupID, egress); err != nil {
				return fmt.Errorf("vpc.securityGroups[%d] %q egress: %w", i, groupID, err)
			}
		}
	}

	return nil
}

func seedSecurityGroupRules(groupID string, rules []VPCSecurityGroupRuleFixture, egress bool) ([]state.StoredEC2SecurityGroupRule, error) {
	var out []state.StoredEC2SecurityGroupRule
	for j, r := range rules {
		proto := strings.TrimSpace(r.IPProtocol)
		if proto == "" {
			proto = "tcp"
		}
		from, to := r.FromPort, r.ToPort
		if proto == "-1" {
			from, to = -1, -1
		}
		ruleID, err := newSeedRuleID()
		if err != nil {
			return nil, fmt.Errorf("rule[%d]: %w", j, err)
		}
		out = append(out, state.StoredEC2SecurityGroupRule{
			RuleID:        ruleID,
			GroupID:       groupID,
			IsEgress:      egress,
			IPProtocol:    proto,
			FromPort:      from,
			ToPort:        to,
			CIDRIPv4:      r.CIDRIPv4,
			SourceGroupID: r.SourceGroupID,
			Description:   r.Description,
		})
	}
	return out, nil
}

func newSeedEC2ID(prefix string) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

func newSeedRuleID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "sgr-" + hex.EncodeToString(b), nil
}
