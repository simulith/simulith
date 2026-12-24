package ec2

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/autoscaling"
	autoscalingtypes "github.com/aws/aws-sdk-go-v2/service/autoscaling/types"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

func scenarioAutoscalingLaunchTemplateGroup(env *env) error {
	asg, err := NewSimulithAutoScalingClient(env.ctx, env.region, env.simEndpoint)
	if err != nil {
		return err
	}
	net, err := env.launchNetworkWithSSH(env.sim)
	if err != nil {
		return fmt.Errorf("network: %w", err)
	}
	defer net.cleanup()

	ltName := env.resourceName("lt")
	createCtx, createCancel := env.createCallCtx()
	ltOut, err := env.sim.CreateLaunchTemplate(createCtx, &awsec2.CreateLaunchTemplateInput{
		LaunchTemplateName: aws.String(ltName),
		LaunchTemplateData: &types.RequestLaunchTemplateData{
			ImageId:          aws.String(simOnlyAMI),
			InstanceType:     types.InstanceType(verifyInstanceType),
			SecurityGroupIds: []string{net.sgID},
		},
	})
	createCancel()
	env.registerSimLaunchTemplate(ltName)
	if err != nil {
		return fmt.Errorf("simulith create launch template: %w", err)
	}
	defer func() {
		parent := env.cleanupParentCtx()
		ctx, cancel := context.WithTimeout(parent, awsCleanupTimeout)
		defer cancel()
		_, _ = env.sim.DeleteLaunchTemplate(ctx, &awsec2.DeleteLaunchTemplateInput{LaunchTemplateName: aws.String(ltName)})
		env.untrackSimLaunchTemplate(ltName)
	}()

	if err := env.failIfScenarioCancelled(); err != nil {
		return err
	}

	groupName := env.resourceName("asg")
	asgCreateCtx, asgCancel := env.createCallCtx()
	_, err = asg.CreateAutoScalingGroup(asgCreateCtx, &autoscaling.CreateAutoScalingGroupInput{
		AutoScalingGroupName: aws.String(groupName),
		LaunchTemplate: &autoscalingtypes.LaunchTemplateSpecification{
			LaunchTemplateName: aws.String(ltName),
			Version:            aws.String("$Latest"),
		},
		MinSize:           aws.Int32(1),
		MaxSize:           aws.Int32(2),
		DesiredCapacity:   aws.Int32(1),
		VPCZoneIdentifier: aws.String(net.subnetID),
	})
	asgCancel()
	env.registerSimASG(groupName)
	if err != nil {
		return fmt.Errorf("simulith create asg: %w", err)
	}
	defer func() {
		_ = env.deleteSimASG(asg, groupName)
	}()

	if err := env.failIfScenarioCancelled(); err != nil {
		return err
	}

	desc, err := asg.DescribeAutoScalingGroups(env.ctx, &autoscaling.DescribeAutoScalingGroupsInput{
		AutoScalingGroupNames: []string{groupName},
	})
	if err != nil {
		return fmt.Errorf("describe asg: %w", err)
	}
	if len(desc.AutoScalingGroups) != 1 {
		return fmt.Errorf("expected 1 asg, got %d", len(desc.AutoScalingGroups))
	}
	g := desc.AutoScalingGroups[0]
	if aws.ToInt32(g.DesiredCapacity) != 1 {
		return fmt.Errorf("desired capacity %d want 1", aws.ToInt32(g.DesiredCapacity))
	}
	if len(g.Instances) < 1 {
		return fmt.Errorf("expected at least 1 instance in asg, got %d (is Docker available?)", len(g.Instances))
	}

	instOut, err := asg.DescribeAutoScalingInstances(env.ctx, &autoscaling.DescribeAutoScalingInstancesInput{})
	if err != nil {
		return fmt.Errorf("describe asg instances: %w", err)
	}
	if len(instOut.AutoScalingInstances) < 1 {
		return fmt.Errorf("describe asg instances: expected >=1, got %d", len(instOut.AutoScalingInstances))
	}

	actOut, err := asg.DescribeScalingActivities(env.ctx, &autoscaling.DescribeScalingActivitiesInput{
		AutoScalingGroupName: aws.String(groupName),
	})
	if err != nil {
		return fmt.Errorf("describe scaling activities: %w", err)
	}
	if actOut.Activities == nil {
		return fmt.Errorf("describe scaling activities: nil Activities slice")
	}

	_ = ltOut
	return nil
}

type networkStack struct {
	vpcID    string
	subnetID string
	sgID     string
	cleanup  func()
}

func (env *env) launchNetworkWithSSH(client *awsec2.Client) (*networkStack, error) {
	createCtx, createCancel := env.createCallCtx()
	vpcOut, err := client.CreateVpc(createCtx, &awsec2.CreateVpcInput{
		CidrBlock:         aws.String(verifyCIDR),
		TagSpecifications: env.verifyTagSpecs(types.ResourceTypeVpc, "asg"),
	})
	createCancel()
	vpcID := ""
	if vpcOut != nil && vpcOut.Vpc != nil {
		vpcID = aws.ToString(vpcOut.Vpc.VpcId)
	}
	if vpcID != "" {
		if env.isAWSClient(client) {
			env.registerAWSVPC(vpcID)
		} else {
			env.registerSimVPC(vpcID)
		}
	}
	if err != nil {
		if vpcID != "" {
			env.teardownStack(client, "", vpcID)
		}
		return nil, fmt.Errorf("create vpc: %w", err)
	}
	if err := env.failIfScenarioCancelled(); err != nil {
		env.teardownStack(client, "", vpcID)
		return nil, err
	}

	subCreateCtx, subCancel := env.createCallCtx()
	subOut, err := client.CreateSubnet(subCreateCtx, &awsec2.CreateSubnetInput{
		VpcId:             aws.String(vpcID),
		CidrBlock:         aws.String(verifySubnetCIDR),
		TagSpecifications: env.verifyTagSpecs(types.ResourceTypeSubnet, "asg"),
	})
	subCancel()
	if err != nil {
		env.teardownStack(client, "", vpcID)
		return nil, fmt.Errorf("create subnet: %w", err)
	}
	subnetID := aws.ToString(subOut.Subnet.SubnetId)
	if err := waitSubnetAvailable(env.ctx, client, subnetID); err != nil {
		env.teardownStack(client, "", vpcID)
		return nil, fmt.Errorf("wait subnet available: %w", err)
	}

	sgCreateCtx, sgCancel := env.createCallCtx()
	sgOut, err := client.CreateSecurityGroup(sgCreateCtx, &awsec2.CreateSecurityGroupInput{
		GroupName:         aws.String(env.resourceName("asg-sg")),
		Description:       aws.String("verify asg ssh"),
		VpcId:             aws.String(vpcID),
		TagSpecifications: env.verifyTagSpecs(types.ResourceTypeSecurityGroup, "asg-sg"),
	})
	sgCancel()
	if err != nil {
		env.teardownStack(client, "", vpcID)
		return nil, fmt.Errorf("create sg: %w", err)
	}
	sgID := aws.ToString(sgOut.GroupId)
	_, err = client.AuthorizeSecurityGroupIngress(env.ctx, &awsec2.AuthorizeSecurityGroupIngressInput{
		GroupId: aws.String(sgID),
		IpPermissions: []types.IpPermission{{
			IpProtocol: aws.String("tcp"),
			FromPort:   aws.Int32(22),
			ToPort:     aws.Int32(22),
			IpRanges:   []types.IpRange{{CidrIp: aws.String("0.0.0.0/0")}},
		}},
	})
	if err != nil {
		env.teardownStack(client, "", vpcID)
		return nil, fmt.Errorf("authorize sg: %w", err)
	}

	return &networkStack{
		vpcID: vpcID, subnetID: subnetID, sgID: sgID,
		cleanup: func() { env.teardownStack(client, "", vpcID) },
	}, nil
}
