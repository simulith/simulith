package ec2

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

// availabilityZonesForRegion returns static zone suffixes for common Simulith regions.
func availabilityZonesForRegion(region string) []string {
	switch strings.TrimSpace(region) {
	case "us-east-1":
		return []string{"us-east-1a", "us-east-1b", "us-east-1c", "us-east-1d", "us-east-1f"}
	case "us-west-2":
		return []string{"us-west-2a", "us-west-2b", "us-west-2c", "us-west-2d"}
	case "eu-west-1":
		return []string{"eu-west-1a", "eu-west-1b", "eu-west-1c"}
	default:
		base := strings.TrimSpace(region)
		if base == "" {
			base = "us-east-1"
		}
		return []string{base + "a", base + "b", base + "c"}
	}
}

func (h *Handler) describeAvailabilityZones(w http.ResponseWriter, _ url.Values) {
	zones := availabilityZonesForRegion(h.Region)
	queryresp.WriteEC2DescribeAvailabilityZones(w, h.Region, zones)
}

func (h *Handler) describeInstances(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	filters := parseFilters(values)
	instanceIDs := memberValues(values, "InstanceId")
	if extra := filterIDs(filters, "instance-id"); len(extra) > 0 {
		instanceIDs = append(instanceIDs, extra...)
	}
	subnetIDs := filterIDs(filters, "subnet-id")
	vpcIDs := filterIDs(filters, "vpc-id")

	instances, err := h.Store.ListEC2Instances(ctx, instanceIDs, subnetIDs, vpcIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DescribeInstances(w, instancesToReservations(instances))
}

func (h *Handler) runInstances(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	imageID := strings.TrimSpace(values.Get("ImageId"))
	if imageID == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter ImageId")
		return
	}
	instanceType := strings.TrimSpace(values.Get("InstanceType"))
	if instanceType == "" {
		instanceType = "t3.micro"
	}
	minCount := intQueryParam(values, "MinCount", 1)
	maxCount := intQueryParam(values, "MaxCount", 1)
	if minCount < 1 || maxCount < 1 || maxCount < minCount {
		writeEC2Fault(w, "InvalidParameterValue", "Invalid MinCount/MaxCount")
		return
	}
	count := maxCount

	subnetID := strings.TrimSpace(values.Get("SubnetId"))
	var vpcID, az, subnetCIDR string
	if subnetID != "" {
		subnet, err := h.Store.GetSubnet(ctx, subnetID)
		if err != nil {
			storeFault(w, err)
			return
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

	sgIDs := memberValues(values, "SecurityGroupId")
	for _, name := range memberValues(values, "SecurityGroup") {
		if name == "" {
			continue
		}
		groups, err := h.Store.ListSecurityGroups(ctx, nil, nil, []string{name})
		if err != nil {
			storeFault(w, err)
			return
		}
		for _, g := range groups {
			if vpcID != "" && g.VPCID != vpcID {
				writeEC2Fault(w, "InvalidGroup.NotFound", "Security group "+g.GroupID+" not found in VPC")
				return
			}
			sgIDs = append(sgIDs, g.GroupID)
		}
	}
	for _, sgID := range sgIDs {
		sg, err := h.Store.GetSecurityGroup(ctx, sgID)
		if err != nil {
			storeFault(w, err)
			return
		}
		if vpcID != "" && sg.VPCID != vpcID {
			writeEC2Fault(w, "InvalidGroup.NotFound", "Security group "+sgID+" not found in VPC")
			return
		}
		if vpcID == "" {
			vpcID = sg.VPCID
		}
	}

	keyName := strings.TrimSpace(values.Get("KeyName"))
	userDataScript := decodeUserData(values.Get("UserData"))
	var publicKey string
	if keyName != "" {
		kp, err := h.Store.GetEC2KeyPair(ctx, keyName)
		if err != nil {
			if errors.Is(err, state.ErrEC2KeyPairNotFound) {
				writeEC2Fault(w, "InvalidKeyPair.NotFound", "The key pair "+keyName+" does not exist")
				return
			}
			storeFault(w, err)
			return
		}
		publicKey = kp.PublicKeyOpenSSH
	}
	tagSpecs := parseTagSpecifications(values)
	instanceTags := tagSpecs["instance"]
	if instanceTags == nil {
		instanceTags = map[string]string{}
	}

	reservationID, err := newEC2ID("r-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate reservation id")
		return
	}

	if usesDockerSidecar(h.Sidecar) && !DockerAvailable() {
		writeEC2Fault(w, "InsufficientInstanceCapacity", "Docker is required on PATH for RunInstances (SSH sidecar)")
		return
	}
	if err := sshIngressAllowed(ctx, h.Store, sgIDs); err != nil {
		writeEC2Fault(w, "InvalidPermission", err.Error())
		return
	}
	amiSpec := ResolveAMISidecar(imageID)

	var created []state.StoredEC2Instance
	var startedContainers []string
	subnetOffset := 0
	if subnetID != "" {
		existing, err := h.Store.ListEC2Instances(ctx, nil, []string{subnetID}, nil)
		if err != nil {
			storeFault(w, err)
			return
		}
		subnetOffset = len(existing)
	}

	for i := 0; i < count; i++ {
		instanceID, err := newEC2ID("i-")
		if err != nil {
			writeEC2Fault(w, "InternalFailure", "failed to generate instance id")
			return
		}
		privateIP := ""
		if subnetCIDR != "" {
			privateIP = stubIPv4(subnetCIDR, subnetOffset+i)
		}
		tags := cloneTags(instanceTags)
		hostPort := 0
		container := ""
		publicIP := ""
		if h.Sidecar != nil {
			var err error
			hostPort, container, err = h.Sidecar.Start(ctx, StartOptions{
				InstanceID:       instanceID,
				ImageID:          imageID,
				PublicKey:        publicKey,
				UserData:         userDataScript,
				DockerImage:      amiSpec.DockerImage,
				ContainerSSHPort: amiSpec.ContainerSSHPort,
			})
			if err != nil {
				for _, c := range startedContainers {
					_ = h.Sidecar.Stop(ctx, c)
				}
				writeEC2Fault(w, "InternalFailure", "failed to start instance SSH sidecar: "+err.Error())
				return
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
			ImageID:          imageID,
			InstanceType:     instanceType,
			State:            "running",
			SubnetID:         subnetID,
			VPCID:            vpcID,
			SecurityGroupIDs: sgIDs,
			PrivateIPAddress: privateIP,
			PublicIPAddress:  publicIP,
			AvailabilityZone: az,
			KeyName:          keyName,
			SidecarContainer: container,
			SSHHostPort:      hostPort,
			Tags:             tags,
			CreatedAt:        nowISO(),
		}
		if err := h.Store.CreateEC2Instance(ctx, inst); err != nil {
			if container != "" {
				_ = h.Sidecar.Stop(ctx, container)
			}
			storeFault(w, err)
			return
		}
		created = append(created, inst)
	}

	queryresp.WriteEC2RunInstances(w, h.AccountID, reservationID, instancesToXML(created))
}

func (h *Handler) terminateInstances(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	instanceIDs := memberValues(values, "InstanceId")
	if len(instanceIDs) == 0 {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter InstanceId")
		return
	}
	existing, err := h.Store.ListEC2Instances(ctx, instanceIDs, nil, nil)
	if err != nil {
		storeFault(w, err)
		return
	}
	if len(existing) != len(instanceIDs) {
		writeEC2Fault(w, "InvalidInstanceID.NotFound", "The instance ID does not exist")
		return
	}
	for _, inst := range existing {
		if inst.SidecarContainer != "" && h.Sidecar != nil {
			_ = h.Sidecar.Stop(ctx, inst.SidecarContainer)
		}
	}
	deleted, err := h.Store.DeleteEC2Instances(ctx, instanceIDs)
	if err != nil {
		if errors.Is(err, state.ErrEC2InstanceNotFound) {
			writeEC2Fault(w, "InvalidInstanceID.NotFound", "The instance ID does not exist")
			return
		}
		storeFault(w, err)
		return
	}
	var changes []queryresp.EC2InstanceStateChangeXML
	for _, inst := range deleted {
		changes = append(changes, queryresp.EC2InstanceStateChangeXML{
			InstanceID:    inst.InstanceID,
			PreviousState: inst.State,
			CurrentState:  "shutting-down",
		})
	}
	queryresp.WriteEC2TerminateInstances(w, changes)
}

func intQueryParam(values url.Values, key string, def int) int {
	raw := strings.TrimSpace(values.Get(key))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

func cloneTags(in map[string]string) map[string]string {
	if len(in) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func instancesToXML(instances []state.StoredEC2Instance) []queryresp.EC2InstanceXML {
	out := make([]queryresp.EC2InstanceXML, 0, len(instances))
	for _, inst := range instances {
		out = append(out, storedInstanceToXML(inst))
	}
	return out
}

func storedInstanceToXML(inst state.StoredEC2Instance) queryresp.EC2InstanceXML {
	return queryresp.EC2InstanceXML{
		InstanceID:       inst.InstanceID,
		InstanceType:     inst.InstanceType,
		ImageID:          inst.ImageID,
		StateName:        inst.State,
		AvailabilityZone: inst.AvailabilityZone,
		PrivateIPAddress: inst.PrivateIPAddress,
		PublicIPAddress:  inst.PublicIPAddress,
		SubnetID:         inst.SubnetID,
		VPCID:            inst.VPCID,
		Tags:             inst.Tags,
	}
}

func instancesToReservations(instances []state.StoredEC2Instance) []queryresp.EC2ReservationXML {
	if len(instances) == 0 {
		return nil
	}
	byRes := map[string][]state.StoredEC2Instance{}
	var order []string
	for _, inst := range instances {
		if _, ok := byRes[inst.ReservationID]; !ok {
			order = append(order, inst.ReservationID)
		}
		byRes[inst.ReservationID] = append(byRes[inst.ReservationID], inst)
	}
	var reservations []queryresp.EC2ReservationXML
	for _, resID := range order {
		reservations = append(reservations, queryresp.EC2ReservationXML{
			ReservationID: resID,
			Instances:     instancesToXML(byRes[resID]),
		})
	}
	return reservations
}
