package queryresp

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const iamXMLNS = "https://iam.amazonaws.com/doc/2010-05-08/"

// WriteIAMError writes an IAM Query error response.
func WriteIAMError(w http.ResponseWriter, fault Fault) {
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
		iamXMLNS, escapeXML(fault.Type), escapeXML(fault.Code), escapeXML(fault.Message), newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

// WriteIAMCreateRole writes CreateRoleResult.
func WriteIAMCreateRole(w http.ResponseWriter, role state.StoredIAMRole) {
	// AWS CreateRole omits Description and MaxSessionDuration; GetRole returns both.
	role.Description = ""
	inner := fmt.Sprintf("  <CreateRoleResult>\n%s  </CreateRoleResult>\n", roleBody(role, false))
	writeIAM(w, "CreateRole", inner)
}

// WriteIAMGetRole writes GetRoleResult.
func WriteIAMGetRole(w http.ResponseWriter, role state.StoredIAMRole) {
	inner := fmt.Sprintf("  <GetRoleResult>\n%s  </GetRoleResult>\n", roleXML(role))
	writeIAM(w, "GetRole", inner)
}

// WriteIAMUpdateRole writes UpdateRoleResult.
func WriteIAMUpdateRole(w http.ResponseWriter, role state.StoredIAMRole) {
	inner := fmt.Sprintf("  <UpdateRoleResult>\n%s  </UpdateRoleResult>\n", roleXML(role))
	writeIAM(w, "UpdateRole", inner)
}

// WriteIAMDeleteRole writes DeleteRoleResult.
func WriteIAMDeleteRole(w http.ResponseWriter) {
	writeIAM(w, "DeleteRole", "  <DeleteRoleResult/>\n")
}

// WriteIAMCreatePolicy writes CreatePolicyResult.
func WriteIAMCreatePolicy(w http.ResponseWriter, policy state.StoredIAMPolicy) {
	// AWS CreatePolicy omits Description; GetPolicy returns it.
	policy.Description = ""
	inner := fmt.Sprintf("  <CreatePolicyResult>\n%s  </CreatePolicyResult>\n", policyMetaXML(policy))
	writeIAM(w, "CreatePolicy", inner)
}

// WriteIAMGetPolicy writes GetPolicyResult with default version document.
func WriteIAMGetPolicy(w http.ResponseWriter, policy state.StoredIAMPolicy) {
	var b strings.Builder
	b.WriteString("  <GetPolicyResult>\n")
	b.WriteString(policyMetaXML(policy))
	b.WriteString("    <PolicyVersion>\n")
	b.WriteString(fmt.Sprintf("      <Document>%s</Document>\n", escapeXML(policy.Document)))
	b.WriteString(fmt.Sprintf("      <VersionId>%s</VersionId>\n", escapeXML(policy.DefaultVersionID)))
	b.WriteString("      <IsDefaultVersion>true</IsDefaultVersion>\n")
	b.WriteString(fmt.Sprintf("      <CreateDate>%s</CreateDate>\n", escapeXML(iamDate(policy.CreatedAt))))
	b.WriteString("    </PolicyVersion>\n")
	b.WriteString("  </GetPolicyResult>\n")
	writeIAM(w, "GetPolicy", b.String())
}

// WriteIAMGetPolicyVersion writes GetPolicyVersionResult.
func WriteIAMGetPolicyVersion(w http.ResponseWriter, policy state.StoredIAMPolicy) {
	var b strings.Builder
	b.WriteString("  <GetPolicyVersionResult>\n")
	b.WriteString("    <PolicyVersion>\n")
	b.WriteString(fmt.Sprintf("      <Document>%s</Document>\n", escapeXML(policy.Document)))
	b.WriteString(fmt.Sprintf("      <VersionId>%s</VersionId>\n", escapeXML(policy.DefaultVersionID)))
	b.WriteString("      <IsDefaultVersion>true</IsDefaultVersion>\n")
	b.WriteString(fmt.Sprintf("      <CreateDate>%s</CreateDate>\n", escapeXML(iamDate(policy.CreatedAt))))
	b.WriteString("    </PolicyVersion>\n")
	b.WriteString("  </GetPolicyVersionResult>\n")
	writeIAM(w, "GetPolicyVersion", b.String())
}

// WriteIAMListPolicyVersions writes a single default policy version.
func WriteIAMListPolicyVersions(w http.ResponseWriter, policy state.StoredIAMPolicy) {
	var b strings.Builder
	b.WriteString("  <ListPolicyVersionsResult>\n")
	b.WriteString("    <Versions>\n")
	b.WriteString("      <member>\n")
	b.WriteString(fmt.Sprintf("        <VersionId>%s</VersionId>\n", escapeXML(policy.DefaultVersionID)))
	b.WriteString("        <IsDefaultVersion>true</IsDefaultVersion>\n")
	b.WriteString(fmt.Sprintf("        <CreateDate>%s</CreateDate>\n", escapeXML(iamDate(policy.CreatedAt))))
	b.WriteString("      </member>\n")
	b.WriteString("    </Versions>\n")
	b.WriteString("    <IsTruncated>false</IsTruncated>\n")
	b.WriteString("  </ListPolicyVersionsResult>\n")
	writeIAM(w, "ListPolicyVersions", b.String())
}

// WriteIAMDeletePolicy writes DeletePolicyResult.
func WriteIAMDeletePolicy(w http.ResponseWriter) {
	writeIAM(w, "DeletePolicy", "  <DeletePolicyResult/>\n")
}

// WriteIAMAttachRolePolicy writes AttachRolePolicyResult.
func WriteIAMAttachRolePolicy(w http.ResponseWriter) {
	writeIAM(w, "AttachRolePolicy", "  <AttachRolePolicyResult/>\n")
}

// WriteIAMDetachRolePolicy writes DetachRolePolicyResult.
func WriteIAMDetachRolePolicy(w http.ResponseWriter) {
	writeIAM(w, "DetachRolePolicy", "  <DetachRolePolicyResult/>\n")
}

// WriteIAMListAttachedRolePolicies writes ListAttachedRolePoliciesResult.
func WriteIAMListAttachedRolePolicies(w http.ResponseWriter, roleName string, attachments []state.StoredIAMRolePolicyAttachment, policies map[string]state.StoredIAMPolicy) {
	var b strings.Builder
	b.WriteString("  <ListAttachedRolePoliciesResult>\n")
	b.WriteString("    <AttachedPolicies>\n")
	for _, att := range attachments {
		name := att.PolicyARN
		if p, ok := policies[att.PolicyARN]; ok {
			name = p.Name
		}
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <PolicyName>%s</PolicyName>\n", escapeXML(name)))
		b.WriteString(fmt.Sprintf("        <PolicyArn>%s</PolicyArn>\n", escapeXML(att.PolicyARN)))
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </AttachedPolicies>\n")
	b.WriteString(fmt.Sprintf("    <IsTruncated>false</IsTruncated>\n"))
	b.WriteString("  </ListAttachedRolePoliciesResult>\n")
	writeIAM(w, "ListAttachedRolePolicies", b.String())
}

// WriteIAMPutRolePolicy writes PutRolePolicyResult.
func WriteIAMPutRolePolicy(w http.ResponseWriter) {
	writeIAM(w, "PutRolePolicy", "  <PutRolePolicyResult/>\n")
}

// WriteIAMGetRolePolicy writes GetRolePolicyResult with a URL-encoded document.
func WriteIAMGetRolePolicy(w http.ResponseWriter, policy state.StoredIAMRoleInlinePolicy) {
	var b strings.Builder
	b.WriteString("  <GetRolePolicyResult>\n")
	b.WriteString(fmt.Sprintf("    <RoleName>%s</RoleName>\n", escapeXML(policy.RoleName)))
	b.WriteString(fmt.Sprintf("    <PolicyName>%s</PolicyName>\n", escapeXML(policy.PolicyName)))
	b.WriteString(fmt.Sprintf("    <PolicyDocument>%s</PolicyDocument>\n", escapeXML(encodeIAMPolicyDocument(policy.Document))))
	b.WriteString("  </GetRolePolicyResult>\n")
	writeIAM(w, "GetRolePolicy", b.String())
}

// WriteIAMDeleteRolePolicy writes DeleteRolePolicyResult.
func WriteIAMDeleteRolePolicy(w http.ResponseWriter) {
	writeIAM(w, "DeleteRolePolicy", "  <DeleteRolePolicyResult/>\n")
}

// WriteIAMListRolePolicies writes inline policy names.
func WriteIAMListRolePolicies(w http.ResponseWriter, names []string) {
	var b strings.Builder
	b.WriteString("  <ListRolePoliciesResult>\n")
	if len(names) == 0 {
		b.WriteString("    <PolicyNames/>\n")
	} else {
		b.WriteString("    <PolicyNames>\n")
		for _, name := range names {
			b.WriteString(fmt.Sprintf("      <member>%s</member>\n", escapeXML(name)))
		}
		b.WriteString("    </PolicyNames>\n")
	}
	b.WriteString("    <IsTruncated>false</IsTruncated>\n")
	b.WriteString("  </ListRolePoliciesResult>\n")
	writeIAM(w, "ListRolePolicies", b.String())
}

func encodeIAMPolicyDocument(doc string) string {
	return strings.ReplaceAll(url.QueryEscape(doc), "+", "%20")
}

// WriteIAMListRoles writes ListRolesResult.
func WriteIAMListRoles(w http.ResponseWriter, roles []state.StoredIAMRole, isTruncated bool, marker string) {
	var b strings.Builder
	b.WriteString("  <ListRolesResult>\n")
	b.WriteString("    <Roles>\n")
	for _, role := range roles {
		member := roleXML(role)
		member = strings.Replace(member, "<Role>", "<member>", 1)
		member = strings.Replace(member, "</Role>", "</member>", 1)
		b.WriteString(member)
	}
	b.WriteString("    </Roles>\n")
	if isTruncated {
		b.WriteString("    <IsTruncated>true</IsTruncated>\n")
		b.WriteString(fmt.Sprintf("    <Marker>%s</Marker>\n", escapeXML(marker)))
	} else {
		b.WriteString("    <IsTruncated>false</IsTruncated>\n")
	}
	b.WriteString("  </ListRolesResult>\n")
	writeIAM(w, "ListRoles", b.String())
}

// WriteIAMListInstanceProfilesForRole writes an empty instance-profile list.
func WriteIAMListInstanceProfilesForRole(w http.ResponseWriter) {
	inner := "  <ListInstanceProfilesForRoleResult>\n    <InstanceProfiles/>\n    <IsTruncated>false</IsTruncated>\n  </ListInstanceProfilesForRoleResult>\n"
	writeIAM(w, "ListInstanceProfilesForRole", inner)
}

// WriteIAMTagRole writes TagRoleResult.
func WriteIAMTagRole(w http.ResponseWriter) {
	writeIAM(w, "TagRole", "  <TagRoleResult/>\n")
}

// WriteIAMListRoleTags writes ListRoleTagsResult.
func WriteIAMListRoleTags(w http.ResponseWriter, tags map[string]string) {
	var b strings.Builder
	b.WriteString("  <ListRoleTagsResult>\n")
	if len(tags) == 0 {
		b.WriteString("    <Tags/>\n")
	} else {
		keys := make([]string, 0, len(tags))
		for k := range tags {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("    <Tags>\n")
		for _, k := range keys {
			b.WriteString("      <member>\n")
			b.WriteString(fmt.Sprintf("        <Key>%s</Key>\n", escapeXML(k)))
			b.WriteString(fmt.Sprintf("        <Value>%s</Value>\n", escapeXML(tags[k])))
			b.WriteString("      </member>\n")
		}
		b.WriteString("    </Tags>\n")
	}
	b.WriteString("  </ListRoleTagsResult>\n")
	writeIAM(w, "ListRoleTags", b.String())
}

// WriteIAMUntagRole writes UntagRoleResult.
func WriteIAMUntagRole(w http.ResponseWriter) {
	writeIAM(w, "UntagRole", "  <UntagRoleResult/>\n")
}

// WriteIAMTagPolicy writes TagPolicyResult.
func WriteIAMTagPolicy(w http.ResponseWriter) {
	writeIAM(w, "TagPolicy", "  <TagPolicyResult/>\n")
}

// WriteIAMListPolicyTags writes ListPolicyTagsResult.
func WriteIAMListPolicyTags(w http.ResponseWriter, tags map[string]string) {
	var b strings.Builder
	b.WriteString("  <ListPolicyTagsResult>\n")
	if len(tags) == 0 {
		b.WriteString("    <Tags/>\n")
	} else {
		keys := make([]string, 0, len(tags))
		for k := range tags {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("    <Tags>\n")
		for _, k := range keys {
			b.WriteString("      <member>\n")
			b.WriteString(fmt.Sprintf("        <Key>%s</Key>\n", escapeXML(k)))
			b.WriteString(fmt.Sprintf("        <Value>%s</Value>\n", escapeXML(tags[k])))
			b.WriteString("      </member>\n")
		}
		b.WriteString("    </Tags>\n")
	}
	b.WriteString("  </ListPolicyTagsResult>\n")
	writeIAM(w, "ListPolicyTags", b.String())
}

// WriteIAMUntagPolicy writes UntagPolicyResult.
func WriteIAMUntagPolicy(w http.ResponseWriter) {
	writeIAM(w, "UntagPolicy", "  <UntagPolicyResult/>\n")
}

func roleXML(role state.StoredIAMRole) string {
	return roleBody(role, true)
}

func roleBody(role state.StoredIAMRole, includeSession bool) string {
	var b strings.Builder
	b.WriteString("    <Role>\n")
	b.WriteString(fmt.Sprintf("      <Path>%s</Path>\n", escapeXML(role.Path)))
	b.WriteString(fmt.Sprintf("      <RoleName>%s</RoleName>\n", escapeXML(role.Name)))
	b.WriteString(fmt.Sprintf("      <RoleId>%s</RoleId>\n", escapeXML(role.RoleID)))
	b.WriteString(fmt.Sprintf("      <Arn>%s</Arn>\n", escapeXML(role.ARN)))
	b.WriteString(fmt.Sprintf("      <CreateDate>%s</CreateDate>\n", escapeXML(iamDate(role.CreatedAt))))
	if role.Description != "" {
		b.WriteString(fmt.Sprintf("      <Description>%s</Description>\n", escapeXML(role.Description)))
	}
	if includeSession {
		maxSession := role.MaxSessionDuration
		if maxSession <= 0 {
			maxSession = state.DefaultIAMMaxSessionDuration
		}
		b.WriteString(fmt.Sprintf("      <MaxSessionDuration>%d</MaxSessionDuration>\n", maxSession))
	}
	b.WriteString(fmt.Sprintf("      <AssumeRolePolicyDocument>%s</AssumeRolePolicyDocument>\n", escapeXML(encodeIAMPolicyDocument(role.AssumeRolePolicyDoc))))
	b.WriteString("    </Role>\n")
	return b.String()
}

func policyMetaXML(policy state.StoredIAMPolicy) string {
	var b strings.Builder
	b.WriteString("    <Policy>\n")
	b.WriteString(fmt.Sprintf("      <PolicyName>%s</PolicyName>\n", escapeXML(policy.Name)))
	b.WriteString(fmt.Sprintf("      <PolicyId>%s</PolicyId>\n", escapeXML(policy.PolicyID)))
	b.WriteString(fmt.Sprintf("      <Arn>%s</Arn>\n", escapeXML(policy.ARN)))
	b.WriteString(fmt.Sprintf("      <Path>%s</Path>\n", escapeXML(policy.Path)))
	b.WriteString(fmt.Sprintf("      <DefaultVersionId>%s</DefaultVersionId>\n", escapeXML(policy.DefaultVersionID)))
	b.WriteString(fmt.Sprintf("      <CreateDate>%s</CreateDate>\n", escapeXML(iamDate(policy.CreatedAt))))
	b.WriteString(fmt.Sprintf("      <UpdateDate>%s</UpdateDate>\n", escapeXML(iamDate(policy.UpdatedAt))))
	if policy.Description != "" {
		b.WriteString(fmt.Sprintf("      <Description>%s</Description>\n", escapeXML(policy.Description)))
	}
	b.WriteString("      <AttachmentCount>0</AttachmentCount>\n")
	b.WriteString("      <IsAttachable>true</IsAttachable>\n")
	b.WriteString("    </Policy>\n")
	return b.String()
}

func writeIAM(w http.ResponseWriter, action, resultXML string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<%[1]sResponse xmlns="%[2]s">`+"\n"+
		`%[3]s`+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%[4]s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</%[1]sResponse>`+"\n",
		action, iamXMLNS, resultXML, newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func iamDate(rfc3339 string) string {
	if rfc3339 == "" {
		return ""
	}
	// AWS IAM uses 2010-05-08T23:00:00Z format; RFC3339 is compatible when UTC.
	if strings.Contains(rfc3339, "T") {
		return rfc3339
	}
	return rfc3339
}
