package ec2

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/smithy-go"
)

const awsCleanupTimeout = 10 * time.Minute

func isInstanceGone(err error) bool {
	var api smithy.APIError
	return errors.As(err, &api) && (api.ErrorCode() == "InvalidInstanceID.NotFound" || api.ErrorCode() == "InvalidInstanceID.Malformed")
}

func retryCleanup(ctx context.Context, fn func() error, gone, transient string) error {
	for {
		err := fn()
		if err == nil {
			return nil
		}
		var api smithy.APIError
		if !errors.As(err, &api) {
			return err
		}
		switch api.ErrorCode() {
		case gone:
			return nil
		case transient:
		default:
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("cleanup gave up: %w", err)
		case <-time.After(5 * time.Second):
		}
	}
}

func teardownSim(parent context.Context, client *awsec2.Client, instanceID, vpcID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), awsCleanupTimeout)
	defer cancel()
	if instanceID != "" {
		if _, err := client.TerminateInstances(ctx, &awsec2.TerminateInstancesInput{InstanceIds: []string{instanceID}}); err != nil && !isInstanceGone(err) {
			return fmt.Errorf("terminate %s: %w", instanceID, err)
		}
		deadline := time.Now().Add(2 * time.Minute)
		for time.Now().Before(deadline) {
			desc, err := client.DescribeInstances(ctx, &awsec2.DescribeInstancesInput{InstanceIds: []string{instanceID}})
			if err != nil {
				return fmt.Errorf("describe instance %s after terminate: %w", instanceID, err)
			}
			inst := firstTerminatedInstance(desc)
			if inst == nil {
				break
			}
			state := string(inst.State.Name)
			if state == "terminated" || state == "shutting-down" {
				break
			}
			time.Sleep(2 * time.Second)
		}
	}
	return deleteVPCAWS(ctx, client, vpcID)
}

func firstTerminatedInstance(out *awsec2.DescribeInstancesOutput) *types.Instance {
	if out == nil {
		return nil
	}
	for _, res := range out.Reservations {
		for i := range res.Instances {
			return &res.Instances[i]
		}
	}
	return nil
}

func teardownAWS(parent context.Context, client *awsec2.Client, instanceID, vpcID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), awsCleanupTimeout)
	defer cancel()
	if instanceID != "" {
		ids := &awsec2.DescribeInstancesInput{InstanceIds: []string{instanceID}}
		if err := awsec2.NewInstanceExistsWaiter(client).Wait(ctx, ids, awsCleanupTimeout); err != nil {
			return fmt.Errorf("wait instance %s visible: %w", instanceID, err)
		}
		if _, err := client.TerminateInstances(ctx, &awsec2.TerminateInstancesInput{InstanceIds: []string{instanceID}}); err != nil && !isInstanceGone(err) {
			return fmt.Errorf("terminate %s: %w", instanceID, err)
		}
		if err := awsec2.NewInstanceTerminatedWaiter(client).Wait(ctx, ids, awsCleanupTimeout); err != nil {
			return fmt.Errorf("wait instance %s terminated: %w", instanceID, err)
		}
	}
	return deleteVPCAWS(ctx, client, vpcID)
}

func deleteVPCAWS(ctx context.Context, client *awsec2.Client, vpcID string) error {
	if vpcID == "" {
		return nil
	}
	byVPC := []types.Filter{{Name: aws.String("vpc-id"), Values: []string{vpcID}}}
	sgs, err := client.DescribeSecurityGroups(ctx, &awsec2.DescribeSecurityGroupsInput{Filters: byVPC})
	if err != nil {
		return fmt.Errorf("list security groups: %w", err)
	}
	for _, sg := range sgs.SecurityGroups {
		if aws.ToString(sg.GroupName) == "default" {
			continue
		}
		sgID := aws.ToString(sg.GroupId)
		if err := retryCleanup(ctx, func() error {
			_, err := client.DeleteSecurityGroup(ctx, &awsec2.DeleteSecurityGroupInput{GroupId: aws.String(sgID)})
			return err
		}, "InvalidGroup.NotFound", "DependencyViolation"); err != nil {
			return fmt.Errorf("delete security group %s: %w", sgID, err)
		}
	}
	subnets, err := client.DescribeSubnets(ctx, &awsec2.DescribeSubnetsInput{Filters: byVPC})
	if err != nil {
		return fmt.Errorf("list subnets: %w", err)
	}
	for _, sn := range subnets.Subnets {
		subnetID := aws.ToString(sn.SubnetId)
		if err := retryCleanup(ctx, func() error {
			_, err := client.DeleteSubnet(ctx, &awsec2.DeleteSubnetInput{SubnetId: aws.String(subnetID)})
			return err
		}, "InvalidSubnetID.NotFound", "DependencyViolation"); err != nil {
			return fmt.Errorf("delete subnet %s: %w", subnetID, err)
		}
	}
	return retryCleanup(ctx, func() error {
		_, err := client.DeleteVpc(ctx, &awsec2.DeleteVpcInput{VpcId: aws.String(vpcID)})
		return err
	}, "InvalidVpcID.NotFound", "DependencyViolation")
}

// deleteVPC tears down a Simulith-emulated VPC (best-effort, no retries).
func deleteVPC(ctx context.Context, client *awsec2.Client, vpcID string) error {
	return deleteVPCAWS(ctx, client, vpcID)
}
