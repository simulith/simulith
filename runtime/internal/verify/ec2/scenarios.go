package ec2

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	awsssm "github.com/aws/aws-sdk-go-v2/service/ssm"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "describe-availability-zones", run: scenarioDescribeAvailabilityZones},
	{name: "instance-metadata-lifecycle", run: scenarioInstanceMetadataLifecycle},
	{name: "instance-ssh-sidecar", run: scenarioInstanceSSHSidecar},
	{name: "ec2-ssm-session-control", run: scenarioEC2SSMSessionControl},
	{name: "ec2-ssm-data-channel-handshake", run: scenarioEC2SSMDataChannelHandshake},
	{name: "ec2-ssm-plugin-streaming", run: scenarioEC2SSMPluginStreaming},
	{name: "autoscaling-launch-template-group", run: scenarioAutoscalingLaunchTemplateGroup},
	{name: "ebs-volume-attach-lifecycle", run: scenarioEBSVolumeAttachLifecycle},
	{name: "ec2-keypair-lifecycle", run: scenarioEC2KeyPairLifecycle},
	{name: "ec2-describe-images", run: scenarioEC2DescribeImages},
	{name: "ec2-launch-template-lifecycle", run: scenarioEC2LaunchTemplateLifecycle},
}

const verifyCIDR = "10.44.0.0/16"
const verifySubnetCIDR = "10.44.1.0/24"
const verifyInstanceType = "t3.micro"
const simOnlyAMI = "ami-0123456789abcdef0"

func scenarioDescribeAvailabilityZones(env *env) error {
	simOut, err := env.sim.DescribeAvailabilityZones(env.ctx, &awsec2.DescribeAvailabilityZonesInput{})
	if err != nil {
		return fmt.Errorf("simulith describe availability zones: %w", err)
	}
	if len(simOut.AvailabilityZones) == 0 {
		return fmt.Errorf("simulith: expected at least one availability zone")
	}
	for _, z := range simOut.AvailabilityZones {
		if string(z.State) != "available" {
			return fmt.Errorf("simulith: zone %q state %q", aws.ToString(z.ZoneName), z.State)
		}
		if aws.ToString(z.RegionName) != env.region {
			return fmt.Errorf("simulith: zone %q region %q want %q", aws.ToString(z.ZoneName), aws.ToString(z.RegionName), env.region)
		}
	}

	if env.skipAWS {
		return nil
	}

	awsOut, err := env.aws.DescribeAvailabilityZones(env.ctx, &awsec2.DescribeAvailabilityZonesInput{})
	if err != nil {
		return fmt.Errorf("aws describe availability zones: %w", err)
	}
	awsByName := map[string]types.AvailabilityZone{}
	for _, z := range awsOut.AvailabilityZones {
		awsByName[aws.ToString(z.ZoneName)] = z
	}
	for _, z := range simOut.AvailabilityZones {
		name := aws.ToString(z.ZoneName)
		awsZ, ok := awsByName[name]
		if !ok {
			return fmt.Errorf("simulith zone %q not found in AWS", name)
		}
		if string(awsZ.State) != "available" {
			return fmt.Errorf("aws zone %q not available", name)
		}
	}
	return nil
}

func scenarioEBSVolumeAttachLifecycle(env *env) error {
	ami := simOnlyAMI
	if !env.skipAWS {
		var err error
		ami, err = env.resolveAMI()
		if err != nil {
			return err
		}
	}

	simStack, err := env.launchInstance(env.sim, ami, "sim-ebs")
	if err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	defer simStack.cleanup()

	if err := env.ebsVolumeAttachLifecycle(env.sim, simStack); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	awsStack, err := env.launchInstance(env.aws, ami, "aws-ebs")
	if err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	defer awsStack.cleanup()

	if err := env.ebsVolumeAttachLifecycle(env.aws, awsStack); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func (env *env) ebsVolumeAttachLifecycle(client *awsec2.Client, stack *instanceStack) error {
	inst, err := env.describeOneInstance(client, stack.instanceID)
	if err != nil {
		return err
	}
	az := aws.ToString(inst.Placement.AvailabilityZone)
	if az == "" {
		az = env.region + "a"
	}

	createCtx, createCancel := env.createCallCtx()
	defer createCancel()
	volOut, err := client.CreateVolume(createCtx, &awsec2.CreateVolumeInput{
		AvailabilityZone:  aws.String(az),
		Size:              aws.Int32(8),
		VolumeType:        types.VolumeTypeGp3,
		TagSpecifications: env.verifyTagSpecs(types.ResourceTypeVolume, "ebs"),
	})
	volID := ""
	if volOut != nil {
		volID = aws.ToString(volOut.VolumeId)
	}
	if volID != "" {
		if env.isAWSClient(client) {
			env.registerAWSVolume(volID, "")
		} else {
			env.registerSimVolume(volID, "")
		}
	}
	if err != nil {
		if volID != "" {
			_ = env.cleanupVolume(client, volID, "")
		}
		return fmt.Errorf("create volume: %w", err)
	}
	if volID == "" {
		return fmt.Errorf("create volume: missing volume id")
	}
	if err := env.failIfScenarioCancelled(); err != nil {
		_ = env.cleanupVolume(client, volID, "")
		return err
	}
	defer func() {
		_ = env.cleanupVolume(client, volID, stack.instanceID)
	}()
	volWait := &awsec2.DescribeVolumesInput{VolumeIds: []string{volID}}
	if err := awsec2.NewVolumeAvailableWaiter(client).Wait(env.ctx, volWait, awsCleanupTimeout); err != nil {
		_ = env.cleanupVolume(client, volID, "")
		return fmt.Errorf("wait volume available: %w", err)
	}

	_, err = client.AttachVolume(env.ctx, &awsec2.AttachVolumeInput{
		VolumeId:   aws.String(volID),
		InstanceId: aws.String(stack.instanceID),
		Device:     aws.String("/dev/sdf"),
	})
	if err != nil {
		_ = env.cleanupVolume(client, volID, "")
		return fmt.Errorf("attach volume: %w", err)
	}
	if env.isAWSClient(client) {
		env.setAWSVolumeInstance(volID, stack.instanceID)
	}

	desc, err := client.DescribeVolumes(env.ctx, &awsec2.DescribeVolumesInput{
		VolumeIds: []string{volID},
	})
	if err != nil {
		_ = env.cleanupVolume(client, volID, stack.instanceID)
		return fmt.Errorf("describe volumes: %w", err)
	}
	vol := firstVolume(desc)
	if vol == nil {
		return fmt.Errorf("describe volumes: %q not found", volID)
	}
	if string(vol.State) != string(types.VolumeStateInUse) && string(vol.State) != "in-use" {
		return fmt.Errorf("volume state %q want in-use", vol.State)
	}
	if len(vol.Attachments) == 0 || aws.ToString(vol.Attachments[0].InstanceId) != stack.instanceID {
		return fmt.Errorf("volume missing attachment to %s", stack.instanceID)
	}

	if _, err := client.DetachVolume(env.ctx, &awsec2.DetachVolumeInput{
		VolumeId:   aws.String(volID),
		InstanceId: aws.String(stack.instanceID),
	}); err != nil {
		return fmt.Errorf("detach volume: %w", err)
	}
	if err := awsec2.NewVolumeAvailableWaiter(client).Wait(env.ctx, volWait, awsCleanupTimeout); err != nil {
		return fmt.Errorf("wait volume after detach: %w", err)
	}
	if err := env.cleanupVolume(client, volID, stack.instanceID); err != nil {
		return fmt.Errorf("delete volume: %w", err)
	}
	return nil
}

func firstVolume(out *awsec2.DescribeVolumesOutput) *types.Volume {
	if out == nil {
		return nil
	}
	for _, v := range out.Volumes {
		return &v
	}
	return nil
}

func scenarioInstanceSSHSidecar(env *env) error {
	ami := simOnlyAMI
	simStack, err := env.launchInstance(env.sim, ami, "sim-ssh")
	if err != nil {
		if isSidecarStartError(err) {
			return nil
		}
		return fmt.Errorf("simulith: %w", err)
	}
	defer simStack.cleanup()

	inst, err := env.describeOneInstance(env.sim, simStack.instanceID)
	if err != nil {
		return fmt.Errorf("simulith describe: %w", err)
	}
	port := ""
	for _, tag := range inst.Tags {
		if aws.ToString(tag.Key) == "simulith:ssh-port" {
			port = aws.ToString(tag.Value)
			break
		}
	}
	if port == "" {
		return fmt.Errorf("simulith: missing simulith:ssh-port tag (is Docker available on the Simulith host?)")
	}
	if pip := aws.ToString(inst.PublicIpAddress); pip != "" && pip != "127.0.0.1" {
		return fmt.Errorf("simulith: want public IP 127.0.0.1 for SSH, got %q", pip)
	}
	addr := net.JoinHostPort("127.0.0.1", port)
	var lastBanner string
	for attempt := 0; attempt < 20; attempt++ {
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		buf := make([]byte, 64)
		n, _ := conn.Read(buf)
		_ = conn.Close()
		lastBanner = string(buf[:n])
		if strings.Contains(lastBanner, "SSH") {
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("simulith: expected SSH banner on port %s, got %q", port, lastBanner)
}

func isSidecarStartError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sidecar") ||
		strings.Contains(msg, "docker") ||
		strings.Contains(msg, "insufficientinstancecapacity")
}

func scenarioInstanceMetadataLifecycle(env *env) error {
	ami, err := env.resolveAMI()
	if err != nil {
		return err
	}

	simStack, err := env.launchInstance(env.sim, ami, "sim")
	if err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	defer simStack.cleanup()

	if env.skipAWS {
		if err := env.finishInstanceLifecycle(env.sim, simStack.instanceID); err != nil {
			return fmt.Errorf("simulith: %w", err)
		}
		return nil
	}

	awsStack, err := env.launchInstance(env.aws, ami, "aws")
	if err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	defer awsStack.cleanup()

	simInst, err := env.describeOneInstance(env.sim, simStack.instanceID)
	if err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	awsInst, err := env.describeOneInstance(env.aws, awsStack.instanceID)
	if err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	if string(simInst.InstanceType) != verifyInstanceType || string(awsInst.InstanceType) != verifyInstanceType {
		return fmt.Errorf("unexpected instance type")
	}
	if aws.ToString(simInst.ImageId) != ami || aws.ToString(awsInst.ImageId) != ami {
		return fmt.Errorf("unexpected image id")
	}
	if !strings.EqualFold(string(simInst.State.Name), "running") {
		return fmt.Errorf("simulith instance not running")
	}
	if !strings.EqualFold(string(awsInst.State.Name), "running") {
		return fmt.Errorf("aws instance not running")
	}

	if err := env.finishInstanceLifecycle(env.sim, simStack.instanceID); err != nil {
		return fmt.Errorf("simulith terminate: %w", err)
	}
	if err := env.finishInstanceLifecycle(env.aws, awsStack.instanceID); err != nil {
		return fmt.Errorf("aws terminate: %w", err)
	}
	return nil
}

type instanceStack struct {
	instanceID string
	vpcID      string
	cleanup    func()
}

func (env *env) launchInstance(client *awsec2.Client, ami, tag string) (*instanceStack, error) {
	createCtx, createCancel := env.createCallCtx()
	defer createCancel()
	vpcOut, err := client.CreateVpc(createCtx, &awsec2.CreateVpcInput{
		CidrBlock:         aws.String(verifyCIDR),
		TagSpecifications: env.verifyTagSpecs(types.ResourceTypeVpc, tag),
	})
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

	az, err := env.pickSubnetAZ(client)
	if err != nil {
		env.teardownStack(client, "", vpcID)
		return nil, err
	}
	subCreateCtx, subCancel := env.createCallCtx()
	subOut, err := client.CreateSubnet(subCreateCtx, &awsec2.CreateSubnetInput{
		VpcId:             aws.String(vpcID),
		CidrBlock:         aws.String(verifySubnetCIDR),
		AvailabilityZone:  aws.String(az),
		TagSpecifications: env.verifyTagSpecs(types.ResourceTypeSubnet, tag),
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
	if err := env.failIfScenarioCancelled(); err != nil {
		env.teardownStack(client, "", vpcID)
		return nil, err
	}

	runOut, err := env.runInstancesAfterSubnet(client, &awsec2.RunInstancesInput{
		ImageId:           aws.String(ami),
		InstanceType:      types.InstanceType(verifyInstanceType),
		MinCount:          aws.Int32(1),
		MaxCount:          aws.Int32(1),
		SubnetId:          aws.String(subnetID),
		TagSpecifications: env.verifyTagSpecs(types.ResourceTypeInstance, tag),
	})
	instanceID := ""
	if runOut != nil {
		if inst := firstRunInstance(runOut); inst != nil {
			instanceID = aws.ToString(inst.InstanceId)
		}
	}
	if instanceID != "" {
		if env.isAWSClient(client) {
			env.registerAWSInstance(instanceID)
		} else {
			env.registerSimInstance(instanceID)
		}
	}
	if err != nil {
		env.teardownStack(client, instanceID, vpcID)
		return nil, fmt.Errorf("run instances: %w", err)
	}
	if instanceID == "" {
		env.teardownStack(client, "", vpcID)
		return nil, fmt.Errorf("run instances: missing instance id")
	}
	if err := env.failIfScenarioCancelled(); err != nil {
		env.teardownStack(client, instanceID, vpcID)
		return nil, err
	}
	existIn := &awsec2.DescribeInstancesInput{InstanceIds: []string{instanceID}}
	if err := awsec2.NewInstanceExistsWaiter(client).Wait(env.ctx, existIn, awsCleanupTimeout); err != nil {
		env.teardownStack(client, instanceID, vpcID)
		return nil, fmt.Errorf("wait instance exists: %w", err)
	}
	if env.isAWSClient(client) {
		if err := awsec2.NewInstanceRunningWaiter(client).Wait(env.ctx, existIn, awsCleanupTimeout); err != nil {
			env.teardownStack(client, instanceID, vpcID)
			return nil, fmt.Errorf("wait instance running: %w", err)
		}
	}
	stack := &instanceStack{
		instanceID: instanceID,
		vpcID:      vpcID,
		cleanup: func() {
			env.teardownStack(client, instanceID, vpcID)
		},
	}
	return stack, nil
}

func (env *env) verifyTagSpecs(resourceType types.ResourceType, suffix string) []types.TagSpecification {
	return []types.TagSpecification{{
		ResourceType: resourceType,
		Tags:         []types.Tag{{Key: aws.String("Name"), Value: aws.String(env.resourceName(suffix))}},
	}}
}

func (env *env) isAWSClient(client *awsec2.Client) bool {
	return env.aws != nil && client == env.aws && !env.skipAWS
}

func (env *env) teardownStack(client *awsec2.Client, instanceID, vpcID string) {
	parent := env.cleanupParentCtx()
	if env.isAWSClient(client) {
		if err := teardownAWS(parent, client, instanceID, vpcID); err != nil {
			fmt.Fprintf(env.output, "  warn: AWS teardown failed (instance=%s vpc=%s): %v\n", instanceID, vpcID, err)
			if instanceID != "" {
				env.appendCleanupFailed("aws:instance:" + instanceID)
			}
			if vpcID != "" {
				env.appendCleanupFailed("aws:vpc:" + vpcID)
			}
			return
		}
		if vpcID != "" {
			env.untrackAWSVPC(vpcID)
		}
		if instanceID != "" {
			env.untrackAWSInstance(instanceID)
		}
		return
	}
	if err := teardownSim(parent, client, instanceID, vpcID); err != nil {
		fmt.Fprintf(env.output, "  warn: Simulith teardown failed (instance=%s vpc=%s): %v\n", instanceID, vpcID, err)
		if instanceID != "" {
			env.appendCleanupFailed("simulith:instance:" + instanceID)
		}
		if vpcID != "" {
			env.appendCleanupFailed("simulith:vpc:" + vpcID)
		}
		return
	}
	if vpcID != "" {
		env.untrackSimVPC(vpcID)
	}
	if instanceID != "" {
		env.untrackSimInstance(instanceID)
	}
}

func (env *env) describeOneInstance(client *awsec2.Client, instanceID string) (*types.Instance, error) {
	desc, err := client.DescribeInstances(env.ctx, &awsec2.DescribeInstancesInput{
		InstanceIds: []string{instanceID},
	})
	if err != nil {
		return nil, fmt.Errorf("describe instances: %w", err)
	}
	inst := firstInstance(desc)
	if inst == nil {
		return nil, fmt.Errorf("instance %q not found", instanceID)
	}
	return inst, nil
}

func (env *env) finishInstanceLifecycle(client *awsec2.Client, instanceID string) error {
	if _, err := client.TerminateInstances(env.ctx, &awsec2.TerminateInstancesInput{
		InstanceIds: []string{instanceID},
	}); err != nil {
		return fmt.Errorf("terminate instances: %w", err)
	}
	if env.isAWSClient(client) {
		ids := &awsec2.DescribeInstancesInput{InstanceIds: []string{instanceID}}
		if err := awsec2.NewInstanceTerminatedWaiter(client).Wait(env.ctx, ids, awsCleanupTimeout); err != nil {
			return fmt.Errorf("wait instance terminated: %w", err)
		}
		return nil
	}
	descAfter, err := client.DescribeInstances(env.ctx, &awsec2.DescribeInstancesInput{
		InstanceIds: []string{instanceID},
	})
	if err != nil {
		return fmt.Errorf("describe after terminate: %w", err)
	}
	if len(descAfter.Reservations) == 0 || len(descAfter.Reservations[0].Instances) == 0 {
		return nil
	}
	state := string(descAfter.Reservations[0].Instances[0].State.Name)
	if state != "terminated" && state != "shutting-down" {
		return fmt.Errorf("expected terminated state, got %q", state)
	}
	return nil
}

func (env *env) resolveAMI() (string, error) {
	if env.skipAWS {
		return simOnlyAMI, nil
	}
	if env.awsSSM == nil {
		return "", fmt.Errorf("aws ssm client required for AMI resolution")
	}
	const param = "/aws/service/ami-amazon-linux-latest/amzn2-ami-hvm-x86_64-gp2"
	out, err := env.awsSSM.GetParameter(env.ctx, &awsssm.GetParameterInput{Name: aws.String(param)})
	if err != nil {
		return "", fmt.Errorf("resolve ami via ssm: %w", err)
	}
	ami := aws.ToString(out.Parameter.Value)
	if !strings.HasPrefix(ami, "ami-") {
		return "", fmt.Errorf("unexpected ami value %q", ami)
	}
	return ami, nil
}

func firstRunInstance(out *awsec2.RunInstancesOutput) *types.Instance {
	if out == nil || len(out.Instances) == 0 {
		return nil
	}
	return &out.Instances[0]
}

func firstInstance(out *awsec2.DescribeInstancesOutput) *types.Instance {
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

func (env *env) registerAWSVPC(id string) {
	if env.skipAWS || env.skipAWSCleanup || id == "" {
		return
	}
	for _, existing := range env.awsVPCs {
		if existing == id {
			return
		}
	}
	env.awsVPCs = append(env.awsVPCs, id)
}

func (env *env) untrackAWSVPC(id string) {
	out := env.awsVPCs[:0]
	for _, existing := range env.awsVPCs {
		if existing != id {
			out = append(out, existing)
		}
	}
	env.awsVPCs = out
}

func (env *env) registerAWSInstance(id string) {
	if env.skipAWS || env.skipAWSCleanup || id == "" {
		return
	}
	for _, existing := range env.awsInstances {
		if existing == id {
			return
		}
	}
	env.awsInstances = append(env.awsInstances, id)
}

func (env *env) untrackAWSInstance(id string) {
	out := env.awsInstances[:0]
	for _, existing := range env.awsInstances {
		if existing != id {
			out = append(out, existing)
		}
	}
	env.awsInstances = out
}

func (env *env) cleanupRemainingAWS() {
	if env.skipAWS || env.aws == nil {
		return
	}
	parent := env.cleanupParentCtx()
	if len(env.awsVolumes) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining AWS volume(s)...\n", len(env.awsVolumes))
	}
	for _, vol := range append([]awsVolumeTrack(nil), env.awsVolumes...) {
		if err := env.cleanupAWSVolume(vol.volumeID, vol.instanceID); err != nil {
			fmt.Fprintf(env.output, "  warn: could not delete AWS volume %q: %v\n", vol.volumeID, err)
		}
	}
	if len(env.awsInstances) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining AWS instance(s)...\n", len(env.awsInstances))
	}
	for _, id := range append([]string(nil), env.awsInstances...) {
		if err := teardownAWS(parent, env.aws, id, ""); err != nil {
			fmt.Fprintf(env.output, "  warn: could not terminate AWS instance %q: %v\n", id, err)
			continue
		}
		env.untrackAWSInstance(id)
	}
	if len(env.awsVPCs) > 0 {
		fmt.Fprintf(env.output, "\nCleaning up %d remaining AWS VPC(s)...\n", len(env.awsVPCs))
	}
	for _, vpcID := range append([]string(nil), env.awsVPCs...) {
		if err := teardownAWS(parent, env.aws, "", vpcID); err != nil {
			fmt.Fprintf(env.output, "  warn: could not delete AWS VPC %q: %v\n", vpcID, err)
			continue
		}
		env.untrackAWSVPC(vpcID)
	}
}
