package queryresp

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const cfnXMLNS = "http://cloudformation.amazonaws.com/doc/2010-05-15/"

// WriteCFNError writes a CloudFormation Query error response.
func WriteCFNError(w http.ResponseWriter, fault Fault) {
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
		cfnXMLNS, escapeXML(fault.Type), escapeXML(fault.Code), escapeXML(fault.Message), newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

// WriteCFNCreateStack writes CreateStackResult.
func WriteCFNCreateStack(w http.ResponseWriter, stackID string) {
	inner := fmt.Sprintf("  <CreateStackResult>\n    <StackId>%s</StackId>\n  </CreateStackResult>\n", escapeXML(stackID))
	writeCFN(w, "CreateStack", inner)
}

// WriteCFNUpdateStack writes UpdateStackResult.
func WriteCFNUpdateStack(w http.ResponseWriter, stackID string) {
	inner := fmt.Sprintf("  <UpdateStackResult>\n    <StackId>%s</StackId>\n  </UpdateStackResult>\n", escapeXML(stackID))
	writeCFN(w, "UpdateStack", inner)
}

// WriteCFNDeleteStack writes DeleteStackResult.
func WriteCFNDeleteStack(w http.ResponseWriter) {
	writeCFN(w, "DeleteStack", "  <DeleteStackResult/>\n")
}

// WriteCFNDescribeStacks writes DescribeStacksResult.
func WriteCFNDescribeStacks(w http.ResponseWriter, stacks []state.StoredCFNStack, formatDate func(string) string) {
	var b strings.Builder
	b.WriteString("  <DescribeStacksResult>\n")
	b.WriteString("    <Stacks>\n")
	for _, stack := range stacks {
		b.WriteString(stackSummaryXML(stack, formatDate))
	}
	b.WriteString("    </Stacks>\n")
	b.WriteString("  </DescribeStacksResult>\n")
	writeCFN(w, "DescribeStacks", b.String())
}

// WriteCFNDescribeStackEvents writes DescribeStackEventsResult.
func WriteCFNDescribeStackEvents(w http.ResponseWriter, events []state.StoredCFNStackEvent, formatDate func(string) string) {
	var b strings.Builder
	b.WriteString("  <DescribeStackEventsResult>\n")
	b.WriteString("    <StackEvents>\n")
	for _, ev := range events {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <EventId>%s</EventId>\n", escapeXML(ev.EventID)))
		b.WriteString(fmt.Sprintf("        <StackId>%s</StackId>\n", escapeXML(ev.StackID)))
		b.WriteString(fmt.Sprintf("        <StackName>%s</StackName>\n", escapeXML(ev.StackName)))
		b.WriteString(fmt.Sprintf("        <Timestamp>%s</Timestamp>\n", escapeXML(formatDate(ev.Timestamp))))
		b.WriteString(fmt.Sprintf("        <ResourceStatus>%s</ResourceStatus>\n", escapeXML(ev.ResourceStatus)))
		b.WriteString(fmt.Sprintf("        <ResourceType>%s</ResourceType>\n", escapeXML(ev.ResourceType)))
		b.WriteString(fmt.Sprintf("        <LogicalResourceId>%s</LogicalResourceId>\n", escapeXML(ev.LogicalResourceID)))
		if ev.PhysicalResourceID != "" {
			b.WriteString(fmt.Sprintf("        <PhysicalResourceId>%s</PhysicalResourceId>\n", escapeXML(ev.PhysicalResourceID)))
		}
		if ev.ResourceStatusReason != "" {
			b.WriteString(fmt.Sprintf("        <ResourceStatusReason>%s</ResourceStatusReason>\n", escapeXML(ev.ResourceStatusReason)))
		}
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </StackEvents>\n")
	b.WriteString("  </DescribeStackEventsResult>\n")
	writeCFN(w, "DescribeStackEvents", b.String())
}

// WriteCFNListStackResources writes ListStackResourcesResult.
func WriteCFNListStackResources(w http.ResponseWriter, resources []state.StoredCFNStackResource) {
	var b strings.Builder
	b.WriteString("  <ListStackResourcesResult>\n")
	b.WriteString("    <StackResourceSummaries>\n")
	for _, res := range resources {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <LogicalResourceId>%s</LogicalResourceId>\n", escapeXML(res.LogicalResourceID)))
		b.WriteString(fmt.Sprintf("        <PhysicalResourceId>%s</PhysicalResourceId>\n", escapeXML(res.PhysicalResourceID)))
		b.WriteString(fmt.Sprintf("        <ResourceType>%s</ResourceType>\n", escapeXML(res.ResourceType)))
		b.WriteString(fmt.Sprintf("        <ResourceStatus>%s</ResourceStatus>\n", escapeXML(res.Status)))
		if res.StatusReason != "" {
			b.WriteString(fmt.Sprintf("        <ResourceStatusReason>%s</ResourceStatusReason>\n", escapeXML(res.StatusReason)))
		}
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </StackResourceSummaries>\n")
	b.WriteString("  </ListStackResourcesResult>\n")
	writeCFN(w, "ListStackResources", b.String())
}

// WriteCFNDescribeStackResources writes DescribeStackResourcesResult.
func WriteCFNDescribeStackResources(w http.ResponseWriter, resources []state.StoredCFNStackResource) {
	var b strings.Builder
	b.WriteString("  <DescribeStackResourcesResult>\n")
	b.WriteString("    <StackResources>\n")
	for _, res := range resources {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <LogicalResourceId>%s</LogicalResourceId>\n", escapeXML(res.LogicalResourceID)))
		b.WriteString(fmt.Sprintf("        <PhysicalResourceId>%s</PhysicalResourceId>\n", escapeXML(res.PhysicalResourceID)))
		b.WriteString(fmt.Sprintf("        <ResourceType>%s</ResourceType>\n", escapeXML(res.ResourceType)))
		b.WriteString(fmt.Sprintf("        <ResourceStatus>%s</ResourceStatus>\n", escapeXML(res.Status)))
		if res.StatusReason != "" {
			b.WriteString(fmt.Sprintf("        <ResourceStatusReason>%s</ResourceStatusReason>\n", escapeXML(res.StatusReason)))
		}
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </StackResources>\n")
	b.WriteString("  </DescribeStackResourcesResult>\n")
	writeCFN(w, "DescribeStackResources", b.String())
}

// CFNValidateParameter is one Parameters entry in ValidateTemplateResult.
type CFNValidateParameter struct {
	Key         string
	Default     string
	Description string
	NoEcho      bool
}

// WriteCFNGetTemplate writes GetTemplateResult.
func WriteCFNGetTemplate(w http.ResponseWriter, templateBody string) {
	inner := fmt.Sprintf(
		"  <GetTemplateResult>\n    <TemplateBody>%s</TemplateBody>\n  </GetTemplateResult>\n",
		escapeXML(templateBody),
	)
	writeCFN(w, "GetTemplate", inner)
}

// WriteCFNValidateTemplate writes ValidateTemplateResult.
func WriteCFNValidateTemplate(w http.ResponseWriter, description string, parameters []CFNValidateParameter, capabilities []string, capabilitiesReason string) {
	var b strings.Builder
	b.WriteString("  <ValidateTemplateResult>\n")
	if description != "" {
		b.WriteString(fmt.Sprintf("    <Description>%s</Description>\n", escapeXML(description)))
	}
	if len(parameters) > 0 {
		b.WriteString("    <Parameters>\n")
		for _, p := range parameters {
			b.WriteString("      <member>\n")
			b.WriteString(fmt.Sprintf("        <ParameterKey>%s</ParameterKey>\n", escapeXML(p.Key)))
			if p.Default != "" {
				b.WriteString(fmt.Sprintf("        <DefaultValue>%s</DefaultValue>\n", escapeXML(p.Default)))
			}
			if p.Description != "" {
				b.WriteString(fmt.Sprintf("        <Description>%s</Description>\n", escapeXML(p.Description)))
			}
			b.WriteString(fmt.Sprintf("        <NoEcho>%t</NoEcho>\n", p.NoEcho))
			b.WriteString("      </member>\n")
		}
		b.WriteString("    </Parameters>\n")
	}
	if len(capabilities) > 0 {
		b.WriteString("    <Capabilities>\n")
		for _, cap := range capabilities {
			b.WriteString(fmt.Sprintf("      <member>%s</member>\n", escapeXML(cap)))
		}
		b.WriteString("    </Capabilities>\n")
	}
	if capabilitiesReason != "" {
		b.WriteString(fmt.Sprintf("    <CapabilitiesReason>%s</CapabilitiesReason>\n", escapeXML(capabilitiesReason)))
	}
	b.WriteString("  </ValidateTemplateResult>\n")
	writeCFN(w, "ValidateTemplate", b.String())
}

// WriteCFNDescribeStackResource writes DescribeStackResourceResult.
func WriteCFNDescribeStackResource(w http.ResponseWriter, res state.StoredCFNStackResource) {
	var b strings.Builder
	b.WriteString("  <DescribeStackResourceResult>\n")
	b.WriteString("    <StackResourceDetail>\n")
	b.WriteString(fmt.Sprintf("      <LogicalResourceId>%s</LogicalResourceId>\n", escapeXML(res.LogicalResourceID)))
	b.WriteString(fmt.Sprintf("      <PhysicalResourceId>%s</PhysicalResourceId>\n", escapeXML(res.PhysicalResourceID)))
	b.WriteString(fmt.Sprintf("      <ResourceType>%s</ResourceType>\n", escapeXML(res.ResourceType)))
	b.WriteString(fmt.Sprintf("      <ResourceStatus>%s</ResourceStatus>\n", escapeXML(res.Status)))
	if res.StatusReason != "" {
		b.WriteString(fmt.Sprintf("      <ResourceStatusReason>%s</ResourceStatusReason>\n", escapeXML(res.StatusReason)))
	}
	b.WriteString("    </StackResourceDetail>\n")
	b.WriteString("  </DescribeStackResourceResult>\n")
	writeCFN(w, "DescribeStackResource", b.String())
}

func stackSummaryXML(stack state.StoredCFNStack, formatDate func(string) string) string {
	var b strings.Builder
	b.WriteString("      <member>\n")
	b.WriteString(fmt.Sprintf("        <StackId>%s</StackId>\n", escapeXML(stack.StackARN)))
	b.WriteString(fmt.Sprintf("        <StackName>%s</StackName>\n", escapeXML(stack.StackName)))
	b.WriteString(fmt.Sprintf("        <CreationTime>%s</CreationTime>\n", escapeXML(formatDate(stack.CreationTime))))
	if stack.LastUpdatedTime != "" {
		b.WriteString(fmt.Sprintf("        <LastUpdatedTime>%s</LastUpdatedTime>\n", escapeXML(formatDate(stack.LastUpdatedTime))))
	}
	b.WriteString(fmt.Sprintf("        <StackStatus>%s</StackStatus>\n", escapeXML(stack.Status)))
	if stack.RootStackARN != "" {
		b.WriteString(fmt.Sprintf("        <RootId>%s</RootId>\n", escapeXML(stack.RootStackARN)))
	}
	if stack.ParentStackARN != "" {
		b.WriteString(fmt.Sprintf("        <ParentId>%s</ParentId>\n", escapeXML(stack.ParentStackARN)))
	}
	if stack.StatusReason != "" {
		b.WriteString(fmt.Sprintf("        <StackStatusReason>%s</StackStatusReason>\n", escapeXML(stack.StatusReason)))
	}
	b.WriteString(fmt.Sprintf("        <DisableRollback>%t</DisableRollback>\n", stack.DisableRollback))
	if len(stack.Parameters) > 0 {
		b.WriteString("        <Parameters>\n")
		for _, p := range stack.Parameters {
			b.WriteString("          <member>\n")
			b.WriteString(fmt.Sprintf("            <ParameterKey>%s</ParameterKey>\n", escapeXML(p.Key)))
			b.WriteString(fmt.Sprintf("            <ParameterValue>%s</ParameterValue>\n", escapeXML(p.Value)))
			b.WriteString("          </member>\n")
		}
		b.WriteString("        </Parameters>\n")
	}
	if len(stack.Capabilities) > 0 {
		b.WriteString("        <Capabilities>\n")
		for _, cap := range stack.Capabilities {
			b.WriteString(fmt.Sprintf("          <member>%s</member>\n", escapeXML(cap)))
		}
		b.WriteString("        </Capabilities>\n")
	}
	b.WriteString("      </member>\n")
	return b.String()
}

func writeCFN(w http.ResponseWriter, action, resultXML string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<%sResponse xmlns="%s">`+"\n"+
		`%s`+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</%sResponse>`+"\n",
		action, cfnXMLNS, resultXML, newRequestID(), action)
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
