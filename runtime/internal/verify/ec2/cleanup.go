package ec2

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type awsVolumeTrack struct {
	volumeID   string
	instanceID string
}

func (env *env) registerAWSVolume(volumeID, instanceID string) {
	if env.skipAWS || env.skipAWSCleanup || volumeID == "" {
		return
	}
	for _, v := range env.awsVolumes {
		if v.volumeID == volumeID {
			return
		}
	}
	env.awsVolumes = append(env.awsVolumes, awsVolumeTrack{volumeID: volumeID, instanceID: instanceID})
}

func (env *env) setAWSVolumeInstance(volumeID, instanceID string) {
	for i := range env.awsVolumes {
		if env.awsVolumes[i].volumeID == volumeID {
			env.awsVolumes[i].instanceID = instanceID
			return
		}
	}
}

func (env *env) untrackAWSVolume(volumeID string) {
	out := env.awsVolumes[:0]
	for _, v := range env.awsVolumes {
		if v.volumeID != volumeID {
			out = append(out, v)
		}
	}
	env.awsVolumes = out
}

func (env *env) cleanupParentCtx() context.Context {
	if env.cleanupCtx != nil {
		return env.cleanupCtx
	}
	return context.WithoutCancel(env.ctx)
}

func (env *env) cleanupAWSVolume(volumeID, instanceID string) error {
	if env.skipAWS || env.aws == nil || volumeID == "" {
		return nil
	}
	err := deleteVolumeAWS(env.cleanupParentCtx(), env.aws, volumeID, instanceID)
	if err != nil {
		return err
	}
	env.untrackAWSVolume(volumeID)
	return nil
}

func (env *env) cleanupVolume(client *awsec2.Client, volumeID, instanceID string) error {
	if volumeID == "" {
		return nil
	}
	if env.isAWSClient(client) {
		return env.cleanupAWSVolume(volumeID, instanceID)
	}
	parent := env.cleanupParentCtx()
	ctx, cancel := context.WithTimeout(parent, awsCleanupTimeout)
	defer cancel()
	if instanceID != "" {
		_, _ = client.DetachVolume(ctx, &awsec2.DetachVolumeInput{
			VolumeId:   aws.String(volumeID),
			InstanceId: aws.String(instanceID),
			Force:      aws.Bool(true),
		})
	}
	_, err := client.DeleteVolume(ctx, &awsec2.DeleteVolumeInput{VolumeId: aws.String(volumeID)})
	if err != nil {
		return err
	}
	env.untrackSimVolume(volumeID)
	return nil
}

func deleteVolumeAWS(parent context.Context, client *awsec2.Client, volumeID, instanceID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), awsCleanupTimeout)
	defer cancel()
	if instanceID != "" {
		_, _ = client.DetachVolume(ctx, &awsec2.DetachVolumeInput{
			VolumeId:   aws.String(volumeID),
			InstanceId: aws.String(instanceID),
			Force:      aws.Bool(true),
		})
		volWait := &awsec2.DescribeVolumesInput{VolumeIds: []string{volumeID}}
		_ = awsec2.NewVolumeAvailableWaiter(client).Wait(ctx, volWait, awsCleanupTimeout)
	}
	return retryCleanup(ctx, func() error {
		_, err := client.DeleteVolume(ctx, &awsec2.DeleteVolumeInput{VolumeId: aws.String(volumeID)})
		return err
	}, "InvalidVolume.NotFound", "VolumeInUse")
}

func (env *env) pickSubnetAZ(client *awsec2.Client) (string, error) {
	if !env.isAWSClient(client) {
		return env.region + "a", nil
	}
	out, err := client.DescribeInstanceTypeOfferings(env.ctx, &awsec2.DescribeInstanceTypeOfferingsInput{
		LocationType: types.LocationTypeAvailabilityZone,
		Filters: []types.Filter{
			{Name: aws.String("instance-type"), Values: []string{verifyInstanceType}},
		},
	})
	if err != nil {
		return "", fmt.Errorf("describe instance type offerings: %w", err)
	}
	for _, off := range out.InstanceTypeOfferings {
		if az := aws.ToString(off.Location); az != "" {
			return az, nil
		}
	}
	return "", fmt.Errorf("no availability zone offers %s", verifyInstanceType)
}
