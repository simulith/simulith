package ec2

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/autoscaling"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/smithy-go"
)

const createCallTimeout = 3 * time.Minute

func (env *env) createCallCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(env.ctx), createCallTimeout)
}

func (env *env) scenarioCancelled() error {
	return env.ctx.Err()
}

func (env *env) failIfScenarioCancelled() error {
	if err := env.ctx.Err(); err != nil {
		return err
	}
	return nil
}

func (env *env) appendCleanupFailed(label string) {
	if label == "" {
		return
	}
	for _, existing := range env.cleanupFailed {
		if existing == label {
			return
		}
	}
	env.cleanupFailed = append(env.cleanupFailed, label)
}

func (env *env) registerSimVPC(id string) {
	if id == "" {
		return
	}
	for _, existing := range env.simVPCs {
		if existing == id {
			return
		}
	}
	env.simVPCs = append(env.simVPCs, id)
}

func (env *env) untrackSimVPC(id string) {
	out := env.simVPCs[:0]
	for _, existing := range env.simVPCs {
		if existing != id {
			out = append(out, existing)
		}
	}
	env.simVPCs = out
}

func (env *env) registerSimInstance(id string) {
	if id == "" {
		return
	}
	for _, existing := range env.simInstances {
		if existing == id {
			return
		}
	}
	env.simInstances = append(env.simInstances, id)
}

func (env *env) untrackSimInstance(id string) {
	out := env.simInstances[:0]
	for _, existing := range env.simInstances {
		if existing != id {
			out = append(out, existing)
		}
	}
	env.simInstances = out
}

func (env *env) registerSimVolume(volumeID, instanceID string) {
	if volumeID == "" {
		return
	}
	for _, v := range env.simVolumes {
		if v.volumeID == volumeID {
			return
		}
	}
	env.simVolumes = append(env.simVolumes, awsVolumeTrack{volumeID: volumeID, instanceID: instanceID})
}

func (env *env) untrackSimVolume(volumeID string) {
	out := env.simVolumes[:0]
	for _, v := range env.simVolumes {
		if v.volumeID != volumeID {
			out = append(out, v)
		}
	}
	env.simVolumes = out
}

func (env *env) registerSimLaunchTemplate(name string) {
	if name == "" {
		return
	}
	for _, n := range env.simLaunchTemplates {
		if n == name {
			return
		}
	}
	env.simLaunchTemplates = append(env.simLaunchTemplates, name)
}

func (env *env) untrackSimLaunchTemplate(name string) {
	out := env.simLaunchTemplates[:0]
	for _, n := range env.simLaunchTemplates {
		if n != name {
			out = append(out, n)
		}
	}
	env.simLaunchTemplates = out
}

func (env *env) registerSimASG(name string) {
	if name == "" {
		return
	}
	for _, n := range env.simASGs {
		if n == name {
			return
		}
	}
	env.simASGs = append(env.simASGs, name)
}

func (env *env) untrackSimASG(name string) {
	out := env.simASGs[:0]
	for _, n := range env.simASGs {
		if n != name {
			out = append(out, n)
		}
	}
	env.simASGs = out
}

func (env *env) registerSimKeyPair(name string) {
	if name == "" {
		return
	}
	for _, n := range env.simKeyPairs {
		if n == name {
			return
		}
	}
	env.simKeyPairs = append(env.simKeyPairs, name)
}

func (env *env) untrackSimKeyPair(name string) {
	out := env.simKeyPairs[:0]
	for _, n := range env.simKeyPairs {
		if n != name {
			out = append(out, n)
		}
	}
	env.simKeyPairs = out
}

func waitSubnetAvailable(ctx context.Context, client *awsec2.Client, subnetID string) error {
	if subnetID == "" {
		return nil
	}
	in := &awsec2.DescribeSubnetsInput{SubnetIds: []string{subnetID}}
	if err := awsec2.NewSubnetAvailableWaiter(client).Wait(ctx, in, awsCleanupTimeout); err != nil {
		return err
	}
	return nil
}

func (env *env) runInstancesAfterSubnet(client *awsec2.Client, in *awsec2.RunInstancesInput) (*awsec2.RunInstancesOutput, error) {
	createCtx, cancel := env.createCallCtx()
	defer cancel()
	out, err := client.RunInstances(createCtx, in)
	if err == nil {
		return out, nil
	}
	if env.isAWSClient(client) && isInvalidSubnetNotFound(err) {
		subnetID := aws.ToString(in.SubnetId)
		if waitErr := waitSubnetAvailable(env.ctx, client, subnetID); waitErr != nil {
			return nil, fmt.Errorf("wait subnet %q: %w", subnetID, waitErr)
		}
		retryCtx, retryCancel := env.createCallCtx()
		defer retryCancel()
		return client.RunInstances(retryCtx, in)
	}
	return nil, err
}

func isInvalidSubnetNotFound(err error) bool {
	var api smithy.APIError
	return errors.As(err, &api) && api.ErrorCode() == "InvalidSubnetID.NotFound"
}

func (env *env) deleteSimLaunchTemplate(ltName string) error {
	if ltName == "" || env.sim == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(env.cleanupParentCtx(), awsCleanupTimeout)
	defer cancel()
	_, err := env.sim.DeleteLaunchTemplate(ctx, &awsec2.DeleteLaunchTemplateInput{
		LaunchTemplateName: aws.String(ltName),
	})
	if err != nil {
		return err
	}
	env.untrackSimLaunchTemplate(ltName)
	return nil
}

func (env *env) deleteSimASG(asgClient *autoscaling.Client, groupName string) error {
	if groupName == "" || asgClient == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(env.cleanupParentCtx(), awsCleanupTimeout)
	defer cancel()
	_, err := asgClient.DeleteAutoScalingGroup(ctx, &autoscaling.DeleteAutoScalingGroupInput{
		AutoScalingGroupName: aws.String(groupName),
		ForceDelete:          aws.Bool(true),
	})
	if err != nil {
		return err
	}
	env.untrackSimASG(groupName)
	return nil
}

func (env *env) cleanupRemainingSim() {
	if env.sim == nil {
		return
	}
	parent := env.cleanupParentCtx()
	if len(env.simVolumes) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith volume(s)...\n", len(env.simVolumes))
	}
	for _, vol := range append([]awsVolumeTrack(nil), env.simVolumes...) {
		if err := env.cleanupVolume(env.sim, vol.volumeID, vol.instanceID); err != nil {
			fmt.Fprintf(env.output, "  warn: could not delete Simulith volume %q: %v\n", vol.volumeID, err)
			env.appendCleanupFailed("simulith:volume:" + vol.volumeID)
			continue
		}
		env.untrackSimVolume(vol.volumeID)
	}
	if len(env.simASGs) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith ASG(s)...\n", len(env.simASGs))
	}
	if asgClient, err := NewSimulithAutoScalingClient(parent, env.region, env.simEndpoint); err == nil {
		for _, name := range append([]string(nil), env.simASGs...) {
			if err := env.deleteSimASG(asgClient, name); err != nil {
				fmt.Fprintf(env.output, "  warn: could not delete Simulith ASG %q: %v\n", name, err)
				env.appendCleanupFailed("simulith:asg:" + name)
			}
		}
	}
	if len(env.simInstances) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith instance(s)...\n", len(env.simInstances))
	}
	for _, id := range append([]string(nil), env.simInstances...) {
		if err := teardownSim(parent, env.sim, id, ""); err != nil {
			fmt.Fprintf(env.output, "  warn: could not terminate Simulith instance %q: %v\n", id, err)
			env.appendCleanupFailed("simulith:instance:" + id)
			continue
		}
		env.untrackSimInstance(id)
	}
	if len(env.simLaunchTemplates) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith launch template(s)...\n", len(env.simLaunchTemplates))
	}
	for _, lt := range append([]string(nil), env.simLaunchTemplates...) {
		if err := env.deleteSimLaunchTemplate(lt); err != nil {
			fmt.Fprintf(env.output, "  warn: could not delete Simulith launch template %q: %v\n", lt, err)
			env.appendCleanupFailed("simulith:launch-template:" + lt)
		}
	}
	if len(env.simKeyPairs) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith key pair(s)...\n", len(env.simKeyPairs))
	}
	for _, kp := range append([]string(nil), env.simKeyPairs...) {
		ctx, cancel := context.WithTimeout(parent, awsCleanupTimeout)
		_, err := env.sim.DeleteKeyPair(ctx, &awsec2.DeleteKeyPairInput{KeyName: aws.String(kp)})
		cancel()
		if err != nil {
			fmt.Fprintf(env.output, "  warn: could not delete Simulith key pair %q: %v\n", kp, err)
			env.appendCleanupFailed("simulith:key-pair:" + kp)
			continue
		}
		env.untrackSimKeyPair(kp)
	}
	if len(env.simVPCs) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining Simulith VPC(s)...\n", len(env.simVPCs))
	}
	for _, vpcID := range append([]string(nil), env.simVPCs...) {
		if err := teardownSim(parent, env.sim, "", vpcID); err != nil {
			fmt.Fprintf(env.output, "  warn: could not delete Simulith VPC %q: %v\n", vpcID, err)
			env.appendCleanupFailed("simulith:vpc:" + vpcID)
			continue
		}
		env.untrackSimVPC(vpcID)
	}
}
