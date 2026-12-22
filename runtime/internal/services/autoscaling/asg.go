package autoscaling

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) createAutoScalingGroup(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	name := strings.TrimSpace(values.Get("AutoScalingGroupName"))
	if name == "" {
		writeFault(w, "ValidationError", "AutoScalingGroupName is required")
		return
	}
	minSize := intParam(values, "MinSize", 0)
	maxSize := intParam(values, "MaxSize", 0)
	desired := intParam(values, "DesiredCapacity", minSize)
	if desired < minSize || desired > maxSize {
		writeFault(w, "ValidationError", "DesiredCapacity must be between MinSize and MaxSize")
		return
	}
	ltID := strings.TrimSpace(values.Get("LaunchTemplate.LaunchTemplateId"))
	ltName := strings.TrimSpace(values.Get("LaunchTemplate.LaunchTemplateName"))
	ltVersion := strings.TrimSpace(values.Get("LaunchTemplate.Version"))
	if ltID == "" && ltName == "" {
		ltID = strings.TrimSpace(values.Get("LaunchTemplateId"))
		ltName = strings.TrimSpace(values.Get("LaunchTemplateName"))
	}
	if ltID == "" && ltName == "" {
		writeFault(w, "ValidationError", "At least one of LaunchTemplate, LaunchConfigurationName or MixedInstancesPolicy must be specified")
		return
	}
	vpcZone := strings.TrimSpace(values.Get("VPCZoneIdentifier"))
	subnetIDs := memberValues(values, "VPCZoneIdentifier")
	if vpcZone != "" && len(subnetIDs) == 0 {
		for _, part := range strings.Split(vpcZone, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				subnetIDs = append(subnetIDs, part)
			}
		}
	}
	azs := memberValues(values, "AvailabilityZones")

	g := state.StoredAutoScalingGroup{
		AutoScalingGroupName:   name,
		MinSize:                minSize,
		MaxSize:                maxSize,
		DesiredCapacity:        desired,
		LaunchTemplateID:       ltID,
		LaunchTemplateName:     ltName,
		LaunchTemplateVersion:  ltVersion,
		VPCZoneIdentifier:      vpcZone,
		SubnetIDs:              subnetIDs,
		AvailabilityZones:      azs,
		HealthCheckType:        strings.TrimSpace(values.Get("HealthCheckType")),
		HealthCheckGracePeriod: intParam(values, "HealthCheckGracePeriod", 0),
		DefaultCooldown:        intParam(values, "DefaultCooldown", 300),
		CreatedAt:              time.Now().UTC().Format(time.RFC3339),
	}
	if err := h.Store.CreateAutoScalingGroup(ctx, g); err != nil {
		if errors.Is(err, state.ErrAutoScalingGroupAlreadyExists) {
			writeFault(w, "AlreadyExists", "AutoScalingGroup by this name already exists")
			return
		}
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	if err := h.reconcileGroup(ctx, name); err != nil {
		writeFault(w, "InstanceFailure", err.Error())
		return
	}
	queryresp.WriteAutoscalingEmpty(w, "CreateAutoScalingGroup")
}

func (h *Handler) updateAutoScalingGroup(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	name := strings.TrimSpace(values.Get("AutoScalingGroupName"))
	if name == "" {
		writeFault(w, "ValidationError", "AutoScalingGroupName is required")
		return
	}
	g, err := h.Store.GetAutoScalingGroup(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrAutoScalingGroupNotFound) {
			writeFault(w, "ValidationError", "AutoScalingGroup not found")
			return
		}
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	if v := strings.TrimSpace(values.Get("MinSize")); v != "" {
		g.MinSize = intParam(values, "MinSize", g.MinSize)
	}
	if v := strings.TrimSpace(values.Get("MaxSize")); v != "" {
		g.MaxSize = intParam(values, "MaxSize", g.MaxSize)
	}
	if v := strings.TrimSpace(values.Get("DesiredCapacity")); v != "" {
		g.DesiredCapacity = intParam(values, "DesiredCapacity", g.DesiredCapacity)
	}
	if g.DesiredCapacity < g.MinSize || g.DesiredCapacity > g.MaxSize {
		writeFault(w, "ValidationError", "DesiredCapacity must be between MinSize and MaxSize")
		return
	}
	if err := h.Store.UpdateAutoScalingGroup(ctx, *g); err != nil {
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	if err := h.reconcileGroup(ctx, name); err != nil {
		writeFault(w, "InstanceFailure", err.Error())
		return
	}
	queryresp.WriteAutoscalingEmpty(w, "UpdateAutoScalingGroup")
}

func (h *Handler) deleteAutoScalingGroup(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	name := strings.TrimSpace(values.Get("AutoScalingGroupName"))
	if name == "" {
		writeFault(w, "ValidationError", "AutoScalingGroupName is required")
		return
	}
	g, err := h.Store.GetAutoScalingGroup(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrAutoScalingGroupNotFound) {
			writeFault(w, "ValidationError", "AutoScalingGroup not found")
			return
		}
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	if h.EC2 != nil && len(g.InstanceIDs) > 0 {
		_ = h.EC2.TerminateInstanceIDs(ctx, g.InstanceIDs)
	}
	if err := h.Store.DeleteAutoScalingGroup(ctx, name); err != nil {
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	queryresp.WriteAutoscalingEmpty(w, "DeleteAutoScalingGroup")
}

func (h *Handler) describeAutoScalingGroups(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	names := memberValues(values, "AutoScalingGroupNames")
	groups, err := h.Store.ListAutoScalingGroups(ctx, names)
	if err != nil {
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	queryresp.WriteAutoscalingDescribeAutoScalingGroups(w, groups)
}

func (h *Handler) setDesiredCapacity(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	name := strings.TrimSpace(values.Get("AutoScalingGroupName"))
	if name == "" {
		writeFault(w, "ValidationError", "AutoScalingGroupName is required")
		return
	}
	g, err := h.Store.GetAutoScalingGroup(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrAutoScalingGroupNotFound) {
			writeFault(w, "ValidationError", "AutoScalingGroup not found")
			return
		}
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	desired := intParam(values, "DesiredCapacity", g.DesiredCapacity)
	if desired < g.MinSize || desired > g.MaxSize {
		writeFault(w, "ValidationError", "DesiredCapacity must be between MinSize and MaxSize")
		return
	}
	g.DesiredCapacity = desired
	if err := h.Store.UpdateAutoScalingGroup(ctx, *g); err != nil {
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	if err := h.reconcileGroup(ctx, name); err != nil {
		writeFault(w, "InstanceFailure", err.Error())
		return
	}
	queryresp.WriteAutoscalingEmpty(w, "SetDesiredCapacity")
}

func (h *Handler) describeScalingActivities(w http.ResponseWriter, _ url.Values) {
	queryresp.WriteAutoscalingDescribeScalingActivities(w)
}

func (h *Handler) describeAutoScalingInstances(w http.ResponseWriter, values url.Values) {
	ctx := context.Background()
	names := memberValues(values, "InstanceIds")
	groups, err := h.Store.ListAutoScalingGroups(ctx, nil)
	if err != nil {
		writeFault(w, "InternalFailure", "internal error")
		return
	}
	if len(names) > 0 {
		filtered := groups[:0]
		want := map[string]struct{}{}
		for _, id := range names {
			want[id] = struct{}{}
		}
		for _, g := range groups {
			keep := g
			keep.InstanceIDs = nil
			for _, id := range g.InstanceIDs {
				if _, ok := want[id]; ok {
					keep.InstanceIDs = append(keep.InstanceIDs, id)
				}
			}
			if len(keep.InstanceIDs) > 0 {
				filtered = append(filtered, keep)
			}
		}
		groups = filtered
	}
	queryresp.WriteAutoscalingDescribeAutoScalingInstances(w, groups)
}

// ReconcileAutoScalingGroup adjusts instance count for an ASG to match DesiredCapacity.
func (h *Handler) ReconcileAutoScalingGroup(ctx context.Context, name string) error {
	return h.reconcileGroup(ctx, name)
}

func (h *Handler) reconcileGroup(ctx context.Context, name string) error {
	if h.EC2 == nil {
		return nil
	}
	g, err := h.Store.GetAutoScalingGroup(ctx, name)
	if err != nil {
		return err
	}
	current := len(g.InstanceIDs)
	desired := g.DesiredCapacity
	if desired > current {
		lt, err := h.Store.GetEC2LaunchTemplate(ctx, g.LaunchTemplateID, g.LaunchTemplateName)
		if err != nil {
			return err
		}
		subnetID := ""
		if len(g.SubnetIDs) > 0 {
			subnetID = g.SubnetIDs[0]
		}
		toAdd := desired - current
		spec := ec2.LaunchSpec{
			ImageID:          lt.ImageID,
			InstanceType:     lt.InstanceType,
			SubnetID:         subnetID,
			SecurityGroupIDs: lt.SecurityGroupIDs,
			KeyName:          lt.KeyName,
			UserData:         lt.UserData,
			ASGName:          name,
		}
		ids, err := h.EC2.LaunchInstanceCount(ctx, spec, toAdd)
		if err != nil {
			return err
		}
		g.InstanceIDs = append(g.InstanceIDs, ids...)
		return h.Store.SetAutoScalingGroupInstances(ctx, name, g.InstanceIDs)
	}
	if desired < current {
		toRemove := current - desired
		removeIDs := g.InstanceIDs[len(g.InstanceIDs)-toRemove:]
		keepIDs := g.InstanceIDs[:len(g.InstanceIDs)-toRemove]
		if err := h.EC2.TerminateInstanceIDs(ctx, removeIDs); err != nil {
			return err
		}
		return h.Store.SetAutoScalingGroupInstances(ctx, name, keepIDs)
	}
	return nil
}

func writeFault(w http.ResponseWriter, code, message string) {
	queryresp.WriteAutoscalingError(w, queryresp.SenderFault(code, message))
}