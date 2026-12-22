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

func (h *Handler) createVolume(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	sizeRaw := strings.TrimSpace(values.Get("Size"))
	if sizeRaw == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter Size")
		return
	}
	size, err := strconv.Atoi(sizeRaw)
	if err != nil || size < 1 {
		writeEC2Fault(w, "InvalidParameterValue", "Invalid Size")
		return
	}
	az := strings.TrimSpace(values.Get("AvailabilityZone"))
	if az == "" {
		zones := availabilityZonesForRegion(h.Region)
		if len(zones) > 0 {
			az = zones[0]
		}
	}
	volType := strings.TrimSpace(values.Get("VolumeType"))
	if volType == "" {
		volType = "gp3"
	}
	snapshotID := strings.TrimSpace(values.Get("SnapshotId"))
	encrypted := strings.EqualFold(values.Get("Encrypted"), "true")

	volID, err := newEC2ID("vol-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate volume id")
		return
	}
	tagSpecs := parseTagSpecifications(values)
	tags := tagSpecs["volume"]
	if tags == nil {
		tags = map[string]string{}
	}

	vol := state.StoredEC2Volume{
		VolumeID:         volID,
		SizeGiB:          size,
		AvailabilityZone: az,
		VolumeType:       volType,
		State:            "available",
		SnapshotID:       snapshotID,
		Encrypted:        encrypted,
		Tags:             cloneTags(tags),
		CreatedAt:        nowISO(),
	}
	if err := h.Store.CreateEC2Volume(ctx, vol); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateVolume(w, storedVolumeToXML(vol))
}

func (h *Handler) describeVolumes(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	volumeIDs := memberValues(values, "VolumeId")
	if extra := filterIDs(parseFilters(values), "volume-id"); len(extra) > 0 {
		volumeIDs = append(volumeIDs, extra...)
	}
	vols, err := h.Store.ListEC2Volumes(ctx, volumeIDs)
	if err != nil {
		storeFault(w, err)
		return
	}
	xmlVols := make([]queryresp.EC2VolumeXML, 0, len(vols))
	for _, v := range vols {
		xmlVols = append(xmlVols, storedVolumeToXML(v))
	}
	queryresp.WriteEC2DescribeVolumes(w, xmlVols)
}

func (h *Handler) deleteVolume(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	volumeID := strings.TrimSpace(values.Get("VolumeId"))
	if volumeID == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter VolumeId")
		return
	}
	if err := h.Store.DeleteEC2Volume(ctx, volumeID); err != nil {
		if errors.Is(err, state.ErrEC2VolumeNotFound) {
			writeEC2Fault(w, "InvalidVolume.NotFound", "The volume does not exist")
			return
		}
		if errors.Is(err, state.ErrEC2VolumeInUse) {
			writeEC2Fault(w, "VolumeInUse", "Volume is currently attached to an instance")
			return
		}
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DeleteVolume(w)
}

func (h *Handler) attachVolume(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	volumeID := strings.TrimSpace(values.Get("VolumeId"))
	instanceID := strings.TrimSpace(values.Get("InstanceId"))
	if volumeID == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter VolumeId")
		return
	}
	if instanceID == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter InstanceId")
		return
	}
	device := strings.TrimSpace(values.Get("Device"))
	vol, err := h.Store.AttachEC2Volume(ctx, volumeID, instanceID, device)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrEC2VolumeNotFound):
			writeEC2Fault(w, "InvalidVolume.NotFound", "The volume does not exist")
		case errors.Is(err, state.ErrEC2InstanceNotFound):
			writeEC2Fault(w, "InvalidInstanceID.NotFound", "The instance ID does not exist")
		case errors.Is(err, state.ErrEC2VolumeAlreadyAttached):
			writeEC2Fault(w, "VolumeInUse", "Volume is already attached to an instance")
		default:
			storeFault(w, err)
		}
		return
	}
	queryresp.WriteEC2AttachVolume(w, volumeAttachmentToXML(*vol, "attached"))
}

func (h *Handler) detachVolume(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	volumeID := strings.TrimSpace(values.Get("VolumeId"))
	if volumeID == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter VolumeId")
		return
	}
	instanceID := strings.TrimSpace(values.Get("InstanceId"))
	before, err := h.Store.GetEC2Volume(ctx, volumeID)
	if err != nil {
		if errors.Is(err, state.ErrEC2VolumeNotFound) {
			writeEC2Fault(w, "InvalidVolume.NotFound", "The volume does not exist")
			return
		}
		storeFault(w, err)
		return
	}
	if _, err := h.Store.DetachEC2Volume(ctx, volumeID, instanceID); err != nil {
		switch {
		case errors.Is(err, state.ErrEC2VolumeNotAttached):
			writeEC2Fault(w, "AttachmentNotFound", "The specified attachment does not exist")
		default:
			storeFault(w, err)
		}
		return
	}
	queryresp.WriteEC2DetachVolume(w, queryresp.EC2VolumeAttachmentXML{
		VolumeID:   before.VolumeID,
		InstanceID: before.InstanceID,
		Device:     before.DeviceName,
		State:      "detached",
	})
}

func volumeAttachmentToXML(vol state.StoredEC2Volume, attachmentState string) queryresp.EC2VolumeAttachmentXML {
	return queryresp.EC2VolumeAttachmentXML{
		VolumeID:   vol.VolumeID,
		InstanceID: vol.InstanceID,
		Device:     vol.DeviceName,
		State:      attachmentState,
	}
}

func storedVolumeToXML(vol state.StoredEC2Volume) queryresp.EC2VolumeXML {
	x := queryresp.EC2VolumeXML{
		VolumeID:         vol.VolumeID,
		Size:             vol.SizeGiB,
		AvailabilityZone: vol.AvailabilityZone,
		VolumeType:       vol.VolumeType,
		State:            vol.State,
		SnapshotID:       vol.SnapshotID,
		Encrypted:        vol.Encrypted,
	}
	if vol.InstanceID != "" {
		x.Attachments = []queryresp.EC2VolumeAttachmentXML{{
			VolumeID:   vol.VolumeID,
			InstanceID: vol.InstanceID,
			Device:     vol.DeviceName,
			State:      "attached",
		}}
	}
	return x
}
