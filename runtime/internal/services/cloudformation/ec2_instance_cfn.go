package cloudformation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (e *Engine) createEC2Instance(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	if e.EC2 == nil {
		return "", nil, fmt.Errorf("ec2 store not configured")
	}
	imageID := stringProp(props, "ImageId")
	if imageID == "" {
		return "", nil, fmt.Errorf("ImageId is required for AWS::EC2::Instance")
	}
	instanceType := stringProp(props, "InstanceType")
	if instanceType == "" {
		instanceType = "t3.micro"
	}
	subnetID := stringProp(props, "SubnetId")
	keyName := stringProp(props, "KeyName")
	sgIDs := stringSliceProp(props, "SecurityGroupIds")
	if len(sgIDs) == 0 {
		sgIDs = stringSliceProp(props, "SecurityGroups")
	}
	tags := cfnTagsProp(props)

	reservationID, err := ec2.GenerateID("r-")
	if err != nil {
		return "", nil, err
	}
	instanceID, err := ec2.GenerateID("i-")
	if err != nil {
		return "", nil, err
	}
	az := ""
	vpcID := ""
	if subnetID != "" {
		subnet, err := e.EC2.GetSubnet(ctx, subnetID)
		if err != nil {
			return "", nil, err
		}
		vpcID = subnet.VPCID
		az = subnet.AvailabilityZone
	}
	inst := state.StoredEC2Instance{
		InstanceID:       instanceID,
		ReservationID:    reservationID,
		ImageID:          imageID,
		InstanceType:     instanceType,
		State:            "running",
		SubnetID:         subnetID,
		VPCID:            vpcID,
		SecurityGroupIDs: sgIDs,
		AvailabilityZone: az,
		KeyName:          keyName,
		Tags:             tags,
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
	}
	if err := e.EC2.CreateEC2Instance(ctx, inst); err != nil {
		return "", nil, err
	}
	attrs := map[string]string{
		"InstanceId": instanceID,
	}
	if logicalID != "" {
		attrs["LogicalId"] = logicalID
	}
	return instanceID, attrs, nil
}

func (e *Engine) deleteEC2InstanceCFN(ctx context.Context, physicalID string) error {
	if e.EC2 == nil || physicalID == "" {
		return nil
	}
	_, err := e.EC2.DeleteEC2Instances(ctx, []string{physicalID})
	if err != nil {
		if errors.Is(err, state.ErrEC2InstanceNotFound) {
			return nil
		}
		return err
	}
	return nil
}

func cfnTagsProp(props map[string]any) map[string]string {
	raw, ok := props["Tags"]
	if !ok || raw == nil {
		return nil
	}
	out := map[string]string{}
	switch list := raw.(type) {
	case []any:
		for _, item := range list {
			m, _ := item.(map[string]any)
			k := stringProp(m, "Key")
			if k == "" {
				continue
			}
			out[k] = stringProp(m, "Value")
		}
	}
	return out
}