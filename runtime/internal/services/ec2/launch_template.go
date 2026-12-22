package ec2

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) createLaunchTemplate(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	name := strings.TrimSpace(values.Get("LaunchTemplateName"))
	if name == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter LaunchTemplateName")
		return
	}
	imageID := strings.TrimSpace(values.Get("LaunchTemplateData.ImageId"))
	if imageID == "" {
		writeEC2Fault(w, "MissingParameter", "The request must contain the parameter ImageId")
		return
	}
	instanceType := strings.TrimSpace(values.Get("LaunchTemplateData.InstanceType"))
	if instanceType == "" {
		instanceType = "t3.micro"
	}
	keyName := strings.TrimSpace(values.Get("LaunchTemplateData.KeyName"))
	sgIDs := memberValues(values, "LaunchTemplateData.SecurityGroupId")
	userData := decodeUserData(values.Get("LaunchTemplateData.UserData"))
	tagSpecs := parseTagSpecifications(values)
	tags := tagSpecs["launch-template"]
	if tags == nil {
		tags = map[string]string{}
	}

	ltID, err := newEC2ID("lt-")
	if err != nil {
		writeEC2Fault(w, "InternalFailure", "failed to generate launch template id")
		return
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
		Tags:               tags,
		CreatedAt:          nowISO(),
	}
	if err := h.Store.CreateEC2LaunchTemplate(ctx, lt); err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			writeEC2Fault(w, "InvalidLaunchTemplateName.AlreadyExistsException", "Launch template "+name+" already exists")
			return
		}
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2CreateLaunchTemplate(w, lt)
}

func (h *Handler) describeLaunchTemplates(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	ids := memberValues(values, "LaunchTemplateId")
	names := memberValues(values, "LaunchTemplateName")
	lts, err := h.Store.ListEC2LaunchTemplates(ctx, ids, names)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DescribeLaunchTemplates(w, lts)
}

func (h *Handler) deleteLaunchTemplate(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	id := strings.TrimSpace(values.Get("LaunchTemplateId"))
	name := strings.TrimSpace(values.Get("LaunchTemplateName"))
	if id == "" && name == "" {
		writeEC2Fault(w, "MissingParameter", "LaunchTemplateId or LaunchTemplateName is required")
		return
	}
	err := h.Store.DeleteEC2LaunchTemplate(ctx, id, name)
	if err != nil {
		if errors.Is(err, state.ErrEC2LaunchTemplateNotFound) {
			writeEC2Fault(w, "InvalidLaunchTemplateId.NotFound", "Launch template not found")
			return
		}
		storeFault(w, err)
		return
	}
	queryresp.WriteEC2DeleteLaunchTemplate(w)
}