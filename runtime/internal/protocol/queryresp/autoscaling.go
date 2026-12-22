package queryresp

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const autoscalingXMLNS = "http://autoscaling.amazonaws.com/doc/2011-01-01/"

// WriteAutoscalingError writes an Auto Scaling Query error response.
func WriteAutoscalingError(w http.ResponseWriter, fault Fault) {
	if fault.Status == 0 {
		fault.Status = http.StatusBadRequest
	}
	if fault.Type == "" {
		fault.Type = "Sender"
	}
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ErrorResponse xmlns="%s">`+"\n"+
		`  <Error>`+"\n"+
		`    <Type>%s</Type>`+"\n"+
		`    <Code>%s</Code>`+"\n"+
		`    <Message>%s</Message>`+"\n"+
		`  </Error>`+"\n"+
		`  <RequestId>%s</RequestId>`+"\n"+
		`</ErrorResponse>`+"\n",
		autoscalingXMLNS, escapeXML(fault.Type), escapeXML(fault.Code), escapeXML(fault.Message), newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

// WriteAutoscalingEmpty writes a success response with no result body.
func WriteAutoscalingEmpty(w http.ResponseWriter, action string) {
	writeAutoscaling(w, action, "")
}

// WriteAutoscalingDescribeAutoScalingGroups writes DescribeAutoScalingGroups.
func WriteAutoscalingDescribeAutoScalingGroups(w http.ResponseWriter, groups []state.StoredAutoScalingGroup) {
	var b strings.Builder
	b.WriteString("  <AutoScalingGroups>\n")
	for _, g := range groups {
		b.WriteString(asgItemXML(g))
	}
	b.WriteString("  </AutoScalingGroups>\n")
	writeAutoscaling(w, "DescribeAutoScalingGroups", b.String())
}

// WriteAutoscalingDescribeScalingActivities writes DescribeScalingActivities (empty activities by default).
func WriteAutoscalingDescribeScalingActivities(w http.ResponseWriter) {
	inner := "  <Activities/>\n"
	writeAutoscaling(w, "DescribeScalingActivities", inner)
}

// WriteAutoscalingDescribeAutoScalingInstances writes DescribeAutoScalingInstances.
func WriteAutoscalingDescribeAutoScalingInstances(w http.ResponseWriter, groups []state.StoredAutoScalingGroup) {
	var b strings.Builder
	b.WriteString("  <AutoScalingInstances>\n")
	for _, g := range groups {
		for _, id := range g.InstanceIDs {
			b.WriteString("    <member>\n")
			b.WriteString(fmt.Sprintf("      <InstanceId>%s</InstanceId>\n", escapeXML(id)))
			b.WriteString(fmt.Sprintf("      <AutoScalingGroupName>%s</AutoScalingGroupName>\n", escapeXML(g.AutoScalingGroupName)))
			b.WriteString("      <HealthStatus>Healthy</HealthStatus>\n")
			b.WriteString("      <LifecycleState>InService</LifecycleState>\n")
			b.WriteString("      <ProtectedFromScaleIn>false</ProtectedFromScaleIn>\n")
			b.WriteString("    </member>\n")
		}
	}
	b.WriteString("  </AutoScalingInstances>\n")
	writeAutoscaling(w, "DescribeAutoScalingInstances", b.String())
}

func asgItemXML(g state.StoredAutoScalingGroup) string {
	var b strings.Builder
	b.WriteString("    <member>\n")
	b.WriteString(fmt.Sprintf("      <AutoScalingGroupName>%s</AutoScalingGroupName>\n", escapeXML(g.AutoScalingGroupName)))
	b.WriteString(fmt.Sprintf("      <AutoScalingGroupARN>arn:aws:autoscaling:us-east-1:000000000000:autoScalingGroup:%s:autoScalingGroupName/%s</AutoScalingGroupARN>\n",
		escapeXML(uuidish(g.AutoScalingGroupName)), escapeXML(g.AutoScalingGroupName)))
	b.WriteString(fmt.Sprintf("      <MinSize>%d</MinSize>\n", g.MinSize))
	b.WriteString(fmt.Sprintf("      <MaxSize>%d</MaxSize>\n", g.MaxSize))
	b.WriteString(fmt.Sprintf("      <DesiredCapacity>%d</DesiredCapacity>\n", g.DesiredCapacity))
	if g.LaunchTemplateID != "" || g.LaunchTemplateName != "" {
		b.WriteString("      <LaunchTemplate>\n")
		if g.LaunchTemplateID != "" {
			b.WriteString(fmt.Sprintf("        <LaunchTemplateId>%s</LaunchTemplateId>\n", escapeXML(g.LaunchTemplateID)))
		}
		if g.LaunchTemplateName != "" {
			b.WriteString(fmt.Sprintf("        <LaunchTemplateName>%s</LaunchTemplateName>\n", escapeXML(g.LaunchTemplateName)))
		}
		if g.LaunchTemplateVersion != "" {
			b.WriteString(fmt.Sprintf("        <Version>%s</Version>\n", escapeXML(g.LaunchTemplateVersion)))
		}
		b.WriteString("      </LaunchTemplate>\n")
	}
	if g.VPCZoneIdentifier != "" {
		b.WriteString(fmt.Sprintf("      <VPCZoneIdentifier>%s</VPCZoneIdentifier>\n", escapeXML(g.VPCZoneIdentifier)))
	}
	if len(g.AvailabilityZones) > 0 {
		b.WriteString("      <AvailabilityZones>\n")
		for _, az := range g.AvailabilityZones {
			b.WriteString(fmt.Sprintf("        <member>%s</member>\n", escapeXML(az)))
		}
		b.WriteString("      </AvailabilityZones>\n")
	}
	b.WriteString(fmt.Sprintf("      <HealthCheckType>%s</HealthCheckType>\n", escapeXML(g.HealthCheckType)))
	b.WriteString(fmt.Sprintf("      <HealthCheckGracePeriod>%d</HealthCheckGracePeriod>\n", g.HealthCheckGracePeriod))
	b.WriteString(fmt.Sprintf("      <DefaultCooldown>%d</DefaultCooldown>\n", g.DefaultCooldown))
	if len(g.InstanceIDs) > 0 {
		b.WriteString("      <Instances>\n")
		for _, id := range g.InstanceIDs {
			b.WriteString("        <member>\n")
			b.WriteString(fmt.Sprintf("          <InstanceId>%s</InstanceId>\n", escapeXML(id)))
			b.WriteString("          <HealthStatus>Healthy</HealthStatus>\n")
			b.WriteString("          <LifecycleState>InService</LifecycleState>\n")
			b.WriteString("          <ProtectedFromScaleIn>false</ProtectedFromScaleIn>\n")
			b.WriteString("        </member>\n")
		}
		b.WriteString("      </Instances>\n")
	}
	b.WriteString("      <CreatedTime>" + escapeXML(g.CreatedAt) + "</CreatedTime>\n")
	b.WriteString(autoscalingTagXML(g.Tags))
	b.WriteString("    </member>\n")
	return b.String()
}

func autoscalingTagXML(tags map[string]string) string {
	if len(tags) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("      <Tags>\n")
	for k, v := range tags {
		b.WriteString("        <member>\n")
		b.WriteString(fmt.Sprintf("          <Key>%s</Key>\n", escapeXML(k)))
		b.WriteString(fmt.Sprintf("          <Value>%s</Value>\n", escapeXML(v)))
		b.WriteString("          <ResourceId></ResourceId>\n")
		b.WriteString("          <ResourceType>auto-scaling-group</ResourceType>\n")
		b.WriteString("          <PropagateAtLaunch>true</PropagateAtLaunch>\n")
		b.WriteString("        </member>\n")
	}
	b.WriteString("      </Tags>\n")
	return b.String()
}

func uuidish(name string) string {
	if name == "" {
		return "00000000-0000-0000-0000-000000000000"
	}
	sum := 0
	for i := 0; i < len(name); i++ {
		sum = sum*31 + int(name[i])
	}
	return fmt.Sprintf("%08x-0000-0000-0000-%012x", sum&0xffffffff, sum&0xffffffffffff)
}

func writeAutoscaling(w http.ResponseWriter, action, inner string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<%[1]sResponse xmlns="%[3]s">`+"\n"+
		`  <%[1]sResult>`+"\n"+
		`%[2]s`+
		`  </%[1]sResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%[4]s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</%[1]sResponse>`+"\n",
		action, inner, autoscalingXMLNS, newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
