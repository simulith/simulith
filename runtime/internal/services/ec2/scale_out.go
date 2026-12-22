package ec2

import (
	"context"
	"errors"
	"strconv"

	"github.com/simulith/simulith/runtime/internal/state"
)

// LaunchSpec is the instance shape used by Auto Scaling reconciliation.
type LaunchSpec struct {
	ImageID          string
	InstanceType     string
	SubnetID         string
	SecurityGroupIDs []string
	KeyName          string
	UserData         string
	ExtraTags        map[string]string
	ASGName          string
}

// LaunchInstanceCount starts count instances and returns their instance IDs.
func (h *Handler) LaunchInstanceCount(ctx context.Context, spec LaunchSpec, count int) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	if spec.ImageID == "" {
		return nil, state.ErrEC2InvalidParameter
	}
	instanceType := spec.InstanceType
	if instanceType == "" {
		instanceType = "t3.micro"
	}
	subnetID := spec.SubnetID
	var vpcID, az, subnetCIDR string
	if subnetID != "" {
		subnet, err := h.Store.GetSubnet(ctx, subnetID)
		if err != nil {
			return nil, err
		}
		vpcID = subnet.VPCID
		az = subnet.AvailabilityZone
		subnetCIDR = subnet.CIDRBlock
	}
	if az == "" {
		zones := availabilityZonesForRegion(h.Region)
		if len(zones) > 0 {
			az = zones[0]
		}
	}
	sgIDs := append([]string(nil), spec.SecurityGroupIDs...)
	var publicKey string
	if spec.KeyName != "" {
		kp, err := h.Store.GetEC2KeyPair(ctx, spec.KeyName)
		if err != nil {
			return nil, err
		}
		publicKey = kp.PublicKeyOpenSSH
	}

	if usesDockerSidecar(h.Sidecar) && !DockerAvailable() {
		return nil, errors.New("docker is required for RunInstances SSH sidecar")
	}
	if err := sshIngressAllowed(ctx, h.Store, sgIDs); err != nil {
		return nil, err
	}
	amiSpec := ResolveAMISidecar(spec.ImageID)

	reservationID, err := newEC2ID("r-")
	if err != nil {
		return nil, err
	}

	subnetOffset := 0
	if subnetID != "" {
		existing, err := h.Store.ListEC2Instances(ctx, nil, []string{subnetID}, nil)
		if err != nil {
			return nil, err
		}
		subnetOffset = len(existing)
	}

	var instanceIDs []string
	var startedContainers []string
	for i := 0; i < count; i++ {
		instanceID, err := newEC2ID("i-")
		if err != nil {
			for _, c := range startedContainers {
				if h.Sidecar != nil {
					_ = h.Sidecar.Stop(ctx, c)
				}
			}
			return nil, err
		}
		privateIP := ""
		if subnetCIDR != "" {
			privateIP = stubIPv4(subnetCIDR, subnetOffset+i)
		}
		tags := cloneTags(spec.ExtraTags)
		if spec.ASGName != "" {
			tags["aws:autoscaling:groupName"] = spec.ASGName
		}
		hostPort := 0
		container := ""
		publicIP := ""
		if h.Sidecar != nil {
			hostPort, container, err = h.Sidecar.Start(ctx, StartOptions{
				InstanceID:       instanceID,
				ImageID:          spec.ImageID,
				PublicKey:        publicKey,
				UserData:         spec.UserData,
				DockerImage:      amiSpec.DockerImage,
				ContainerSSHPort: amiSpec.ContainerSSHPort,
			})
			if err != nil {
				for _, c := range startedContainers {
					_ = h.Sidecar.Stop(ctx, c)
				}
				return nil, err
			}
			startedContainers = append(startedContainers, container)
			publicIP = "127.0.0.1"
			tags["simulith:ssh-port"] = strconv.Itoa(hostPort)
			tags["simulith:ssh-user"] = sshUser()
			tags["simulith:sidecar-image"] = amiSpec.DockerImage
		}
		inst := state.StoredEC2Instance{
			InstanceID:       instanceID,
			ReservationID:    reservationID,
			ImageID:          spec.ImageID,
			InstanceType:     instanceType,
			State:            "running",
			SubnetID:         subnetID,
			VPCID:            vpcID,
			SecurityGroupIDs: sgIDs,
			PrivateIPAddress: privateIP,
			PublicIPAddress:  publicIP,
			AvailabilityZone: az,
			KeyName:          spec.KeyName,
			SidecarContainer: container,
			SSHHostPort:      hostPort,
			Tags:             tags,
			CreatedAt:        nowISO(),
		}
		if err := h.Store.CreateEC2Instance(ctx, inst); err != nil {
			if container != "" && h.Sidecar != nil {
				_ = h.Sidecar.Stop(ctx, container)
			}
			for _, c := range startedContainers {
				_ = h.Sidecar.Stop(ctx, c)
			}
			return nil, err
		}
		instanceIDs = append(instanceIDs, instanceID)
	}
	return instanceIDs, nil
}

// TerminateInstanceIDs stops sidecars and deletes instance rows.
func (h *Handler) TerminateInstanceIDs(ctx context.Context, instanceIDs []string) error {
	if len(instanceIDs) == 0 {
		return nil
	}
	existing, err := h.Store.ListEC2Instances(ctx, instanceIDs, nil, nil)
	if err != nil {
		return err
	}
	for _, inst := range existing {
		if inst.SidecarContainer != "" && h.Sidecar != nil {
			_ = h.Sidecar.Stop(ctx, inst.SidecarContainer)
		}
	}
	_, err = h.Store.DeleteEC2Instances(ctx, instanceIDs)
	return err
}