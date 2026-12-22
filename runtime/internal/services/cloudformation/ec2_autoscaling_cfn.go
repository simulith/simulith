package cloudformation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/state"
)

// ASGReconciler scales an Auto Scaling group after create/update (optional for CFN).
type ASGReconciler interface {
	ReconcileAutoScalingGroup(ctx context.Context, name string) error
}

func (e *Engine) createEC2LaunchTemplate(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	if e.EC2 == nil {
		return "", nil, fmt.Errorf("ec2 store not configured")
	}
	name := stringProp(props, "LaunchTemplateName")
	if name == "" {
		name = logicalID
	}
	data, _ := props["LaunchTemplateData"].(map[string]any)
	imageID := stringProp(data, "ImageId")
	if imageID == "" {
		return "", nil, fmt.Errorf("LaunchTemplateData.ImageId is required")
	}
	instanceType := stringProp(data, "InstanceType")
	if instanceType == "" {
		instanceType = "t3.micro"
	}
	keyName := stringProp(data, "KeyName")
	sgIDs := stringSliceProp(data, "SecurityGroupIds")
	userData := stringProp(data, "UserData")

	ltID, err := ec2.GenerateID("lt-")
	if err != nil {
		return "", nil, err
	}
	lt := state.StoredEC2LaunchTemplate{
		LaunchTemplateID:   ltID,
		LaunchTemplateName: name,
		DefaultVersion:     1,
		LatestVersion:      1,
		ImageID:            imageID,
		InstanceType:       instanceType,
		KeyName:            keyName,
		SecurityGroupIDs:   sgIDs,
		UserData:           userData,
		CreatedAt:          time.Now().UTC().Format(time.RFC3339),
	}
	if err := e.EC2.CreateEC2LaunchTemplate(ctx, lt); err != nil {
		if existing, getErr := e.EC2.GetEC2LaunchTemplate(ctx, "", name); getErr == nil && existing != nil {
			attrs := map[string]string{
				"LaunchTemplateId":     existing.LaunchTemplateID,
				"LatestVersionNumber":  fmt.Sprint(existing.LatestVersion),
				"DefaultVersionNumber": fmt.Sprint(existing.DefaultVersion),
				"LaunchTemplateName":   existing.LaunchTemplateName,
			}
			return existing.LaunchTemplateID, attrs, nil
		}
		return "", nil, err
	}
	attrs := map[string]string{
		"LaunchTemplateId":        ltID,
		"LatestVersionNumber":     "1",
		"DefaultVersionNumber":    "1",
		"LaunchTemplateName":      name,
	}
	return ltID, attrs, nil
}

func (e *Engine) createAutoScalingGroup(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	if e.EC2 == nil {
		return "", nil, fmt.Errorf("ec2 store not configured")
	}
	name := stringProp(props, "AutoScalingGroupName")
	if name == "" {
		return "", nil, fmt.Errorf("AutoScalingGroupName is required")
	}
	minSize := intPropAllowZero(props, "MinSize", 0)
	maxSize := intPropAllowZero(props, "MaxSize", minSize)
	if maxSize < minSize {
		maxSize = minSize
	}
	desired := intPropAllowZero(props, "DesiredCapacity", minSize)
	if desired < minSize {
		desired = minSize
	}
	if desired > maxSize {
		desired = maxSize
	}

	ltID, ltName, ltVersion := launchTemplateFromASGProps(props)
	if ltID == "" && ltName == "" {
		return "", nil, fmt.Errorf("LaunchTemplate is required for AWS::AutoScaling::AutoScalingGroup")
	}

	subnetIDs := stringSliceProp(props, "VPCZoneIdentifier")
	vpcZone := strings.Join(subnetIDs, ",")
	if vpcZone == "" {
		if s := stringProp(props, "VPCZoneIdentifier"); s != "" {
			for _, part := range strings.Split(s, ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					subnetIDs = append(subnetIDs, part)
				}
			}
			vpcZone = strings.Join(subnetIDs, ",")
		}
	}

	g := state.StoredAutoScalingGroup{
		AutoScalingGroupName:  name,
		MinSize:               minSize,
		MaxSize:               maxSize,
		DesiredCapacity:       desired,
		LaunchTemplateID:      ltID,
		LaunchTemplateName:    ltName,
		LaunchTemplateVersion: ltVersion,
		VPCZoneIdentifier:     vpcZone,
		SubnetIDs:             subnetIDs,
		HealthCheckType:       stringProp(props, "HealthCheckType"),
		HealthCheckGracePeriod: intPropAllowZero(props, "HealthCheckGracePeriod", 0),
		DefaultCooldown:        intPropAllowZero(props, "DefaultCooldown", 300),
		CreatedAt:             time.Now().UTC().Format(time.RFC3339),
	}
	if err := e.EC2.CreateAutoScalingGroup(ctx, g); err != nil {
		if errors.Is(err, state.ErrAutoScalingGroupAlreadyExists) {
			arn := fmt.Sprintf("arn:aws:autoscaling:%s:%s:autoScalingGroup:%s:autoScalingGroupName/%s",
				e.Region, e.AccountID, name, name)
			return name, map[string]string{"Arn": arn}, nil
		}
		return "", nil, err
	}
	if e.ASG != nil {
		if err := e.ASG.ReconcileAutoScalingGroup(ctx, name); err != nil {
			return "", nil, err
		}
	}
	arn := fmt.Sprintf("arn:aws:autoscaling:%s:%s:autoScalingGroup:%s:autoScalingGroupName/%s",
		e.Region, e.AccountID, name, name)
	return name, map[string]string{"Arn": arn}, nil
}

func launchTemplateFromASGProps(props map[string]any) (id, name, version string) {
	ltBlock, _ := props["LaunchTemplate"].(map[string]any)
	if ltBlock == nil {
		return stringProp(props, "LaunchTemplateId"), stringProp(props, "LaunchTemplateName"), normalizeLTVersion(stringProp(props, "LaunchTemplateVersion"))
	}
	id = stringProp(ltBlock, "LaunchTemplateId")
	name = stringProp(ltBlock, "LaunchTemplateName")
	version = normalizeLTVersion(stringProp(ltBlock, "Version"))
	return id, name, version
}

func normalizeLTVersion(v string) string {
	v = strings.TrimSpace(v)
	switch v {
	case "", "$Default", "$Latest":
		return "1"
	default:
		return v
	}
}

func (e *Engine) deleteAutoScalingGroupCFN(ctx context.Context, physicalID string) error {
	if e.EC2 == nil || physicalID == "" {
		return nil
	}
	g, err := e.EC2.GetAutoScalingGroup(ctx, physicalID)
	if err != nil {
		if errors.Is(err, state.ErrAutoScalingGroupNotFound) {
			return nil
		}
		return err
	}
	if len(g.InstanceIDs) > 0 {
		_, _ = e.EC2.DeleteEC2Instances(ctx, g.InstanceIDs)
	}
	return e.EC2.DeleteAutoScalingGroup(ctx, physicalID)
}

func (e *Engine) deleteEC2LaunchTemplateCFN(ctx context.Context, physicalID string) error {
	if e.EC2 == nil || physicalID == "" {
		return nil
	}
	return e.EC2.DeleteEC2LaunchTemplate(ctx, physicalID, "")
}

func stringSliceProp(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			out = append(out, strings.TrimSpace(fmt.Sprint(item)))
		}
		return out
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		parts := strings.Split(t, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	default:
		return nil
	}
}

func intPropAllowZero(m map[string]any, key string, def int) int {
	s := stringProp(m, key)
	if s == "" {
		return def
	}
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return def
	}
	return n
}