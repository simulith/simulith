package iam

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	minIAMMaxSessionDuration = 3600
	maxIAMMaxSessionDuration = 43200
)

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func (h *Handler) createRole(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("RoleName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	doc := strings.TrimSpace(values.Get("AssumeRolePolicyDocument"))
	if doc == "" {
		writeIAMFault(w, "MissingParameter", "AssumeRolePolicyDocument is required")
		return
	}
	path := normalizePath(values.Get("Path"))
	roleID, err := newRoleID()
	if err != nil {
		writeIAMFault(w, "ServiceFailure", "failed to generate role id")
		return
	}
	now := nowISO()
	maxSession, err := parseMaxSessionDuration(values)
	if err != nil {
		writeIAMFault(w, "InvalidInput", err.Error())
		return
	}
	role := state.StoredIAMRole{
		Name:                name,
		Path:                path,
		RoleID:              roleID,
		ARN:                 roleARN(h.AccountID, path, name),
		AssumeRolePolicyDoc: doc,
		Description:         strings.TrimSpace(values.Get("Description")),
		MaxSessionDuration:    maxSession,
		CreatedAt:           now,
	}
	if err := h.Store.CreateRole(context.Background(), role); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMCreateRole(w, role)
}

func (h *Handler) getRole(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("RoleName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	role, err := h.Store.GetRole(context.Background(), name)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMGetRole(w, *role)
}

func (h *Handler) updateRole(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("RoleName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	updates := state.IAMRoleUpdates{}
	if v := strings.TrimSpace(values.Get("MaxSessionDuration")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || !validMaxSessionDuration(n) {
			writeIAMFault(w, "InvalidInput", "MaxSessionDuration must be an integer between 3600 and 43200")
			return
		}
		updates.MaxSessionDuration = &n
	}
	if _, ok := values["Description"]; ok {
		desc := strings.TrimSpace(values.Get("Description"))
		updates.Description = &desc
	}
	if doc := strings.TrimSpace(values.Get("AssumeRolePolicyDocument")); doc != "" {
		updates.AssumeRolePolicyDoc = &doc
	}
	role, err := h.Store.UpdateRole(context.Background(), name, updates)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMUpdateRole(w, *role)
}

func (h *Handler) deleteRole(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("RoleName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	if err := h.Store.DeleteRole(context.Background(), name); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMDeleteRole(w)
}

func (h *Handler) createPolicy(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("PolicyName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "PolicyName is required")
		return
	}
	doc := strings.TrimSpace(values.Get("PolicyDocument"))
	if doc == "" {
		writeIAMFault(w, "MissingParameter", "PolicyDocument is required")
		return
	}
	path := normalizePath(values.Get("Path"))
	policyID, err := newPolicyID()
	if err != nil {
		writeIAMFault(w, "ServiceFailure", "failed to generate policy id")
		return
	}
	now := nowISO()
	policy := state.StoredIAMPolicy{
		Name:             name,
		Path:             path,
		PolicyID:         policyID,
		ARN:              policyARN(h.AccountID, path, name),
		Document:         doc,
		Description:      strings.TrimSpace(values.Get("Description")),
		DefaultVersionID: "v1",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := h.Store.CreatePolicy(context.Background(), policy); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMCreatePolicy(w, policy)
}

func (h *Handler) getPolicy(w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("PolicyArn"))
	if arn == "" {
		writeIAMFault(w, "MissingParameter", "PolicyArn is required")
		return
	}
	policy, err := h.Store.GetPolicyByARN(context.Background(), arn)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMGetPolicy(w, *policy)
}

func (h *Handler) getPolicyVersion(w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("PolicyArn"))
	if arn == "" {
		writeIAMFault(w, "MissingParameter", "PolicyArn is required")
		return
	}
	policy, err := h.Store.GetPolicyByARN(context.Background(), arn)
	if err != nil {
		storeFault(w, err)
		return
	}
	versionID := strings.TrimSpace(values.Get("VersionId"))
	if versionID == "" {
		versionID = policy.DefaultVersionID
	}
	if versionID != policy.DefaultVersionID {
		writeIAMFault(w, "NoSuchEntity", "Policy version not found")
		return
	}
	queryresp.WriteIAMGetPolicyVersion(w, *policy)
}

func (h *Handler) listPolicyVersions(w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("PolicyArn"))
	if arn == "" {
		writeIAMFault(w, "MissingParameter", "PolicyArn is required")
		return
	}
	policy, err := h.Store.GetPolicyByARN(context.Background(), arn)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMListPolicyVersions(w, *policy)
}

func (h *Handler) deletePolicy(w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("PolicyArn"))
	if arn == "" {
		writeIAMFault(w, "MissingParameter", "PolicyArn is required")
		return
	}
	policy, err := h.Store.GetPolicyByARN(context.Background(), arn)
	if err != nil {
		storeFault(w, err)
		return
	}
	if err := h.Store.DeletePolicy(context.Background(), policy.Name); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMDeletePolicy(w)
}

func (h *Handler) attachRolePolicy(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	policyARN := strings.TrimSpace(values.Get("PolicyArn"))
	if roleName == "" || policyARN == "" {
		writeIAMFault(w, "MissingParameter", "RoleName and PolicyArn are required")
		return
	}
	ctx := context.Background()
	if _, err := h.Store.GetRole(ctx, roleName); err != nil {
		storeFault(w, err)
		return
	}
	if _, err := h.Store.GetPolicyByARN(ctx, policyARN); err != nil {
		storeFault(w, err)
		return
	}
	att := state.StoredIAMRolePolicyAttachment{RoleName: roleName, PolicyARN: policyARN}
	if err := h.Store.AttachRolePolicy(ctx, att); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMAttachRolePolicy(w)
}

func (h *Handler) detachRolePolicy(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	policyARN := strings.TrimSpace(values.Get("PolicyArn"))
	if roleName == "" || policyARN == "" {
		writeIAMFault(w, "MissingParameter", "RoleName and PolicyArn are required")
		return
	}
	if err := h.Store.DetachRolePolicy(context.Background(), roleName, policyARN); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMDetachRolePolicy(w)
}

func (h *Handler) listAttachedRolePolicies(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	if roleName == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	ctx := context.Background()
	if _, err := h.Store.GetRole(ctx, roleName); err != nil {
		storeFault(w, err)
		return
	}
	attachments, err := h.Store.ListAttachedRolePolicies(ctx, roleName)
	if err != nil {
		writeIAMFault(w, "ServiceFailure", "failed to list attachments")
		return
	}
	policies := make(map[string]state.StoredIAMPolicy)
	for _, att := range attachments {
		if p, err := h.Store.GetPolicyByARN(ctx, att.PolicyARN); err == nil {
			policies[att.PolicyARN] = *p
		}
	}
	queryresp.WriteIAMListAttachedRolePolicies(w, roleName, attachments, policies)
}

func (h *Handler) putRolePolicy(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	policyName := strings.TrimSpace(values.Get("PolicyName"))
	doc := strings.TrimSpace(values.Get("PolicyDocument"))
	if roleName == "" || policyName == "" || doc == "" {
		writeIAMFault(w, "MissingParameter", "RoleName, PolicyName, and PolicyDocument are required")
		return
	}
	ctx := context.Background()
	if _, err := h.Store.GetRole(ctx, roleName); err != nil {
		storeFault(w, err)
		return
	}
	policy := state.StoredIAMRoleInlinePolicy{
		RoleName:   roleName,
		PolicyName: policyName,
		Document:   decodeIAMPolicyDocument(doc),
	}
	if err := h.Store.PutRolePolicy(ctx, policy); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMPutRolePolicy(w)
}

func (h *Handler) getRolePolicy(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	policyName := strings.TrimSpace(values.Get("PolicyName"))
	if roleName == "" || policyName == "" {
		writeIAMFault(w, "MissingParameter", "RoleName and PolicyName are required")
		return
	}
	ctx := context.Background()
	if _, err := h.Store.GetRole(ctx, roleName); err != nil {
		storeFault(w, err)
		return
	}
	policy, err := h.Store.GetRolePolicy(ctx, roleName, policyName)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMGetRolePolicy(w, *policy)
}

func (h *Handler) deleteRolePolicy(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	policyName := strings.TrimSpace(values.Get("PolicyName"))
	if roleName == "" || policyName == "" {
		writeIAMFault(w, "MissingParameter", "RoleName and PolicyName are required")
		return
	}
	ctx := context.Background()
	if _, err := h.Store.GetRole(ctx, roleName); err != nil {
		storeFault(w, err)
		return
	}
	if err := h.Store.DeleteRolePolicy(ctx, roleName, policyName); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMDeleteRolePolicy(w)
}

func (h *Handler) listRolePolicies(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	if roleName == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	ctx := context.Background()
	if _, err := h.Store.GetRole(ctx, roleName); err != nil {
		storeFault(w, err)
		return
	}
	names, err := h.Store.ListRolePolicies(ctx, roleName)
	if err != nil {
		writeIAMFault(w, "ServiceFailure", "failed to list role policies")
		return
	}
	queryresp.WriteIAMListRolePolicies(w, names)
}

func (h *Handler) listInstanceProfilesForRole(w http.ResponseWriter, values url.Values) {
	roleName := strings.TrimSpace(values.Get("RoleName"))
	if roleName == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	if _, err := h.Store.GetRole(context.Background(), roleName); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMListInstanceProfilesForRole(w)
}

func writeIAMFault(w http.ResponseWriter, code, message string) {
	queryresp.WriteIAMError(w, queryresp.SenderFault(code, message))
}

func decodeIAMPolicyDocument(raw string) string {
	if !strings.Contains(raw, "%") {
		return raw
	}
	unesc, err := url.QueryUnescape(raw)
	if err != nil {
		return raw
	}
	return unesc
}

const listRolesMaxItemsCap = 1000

func (h *Handler) listRoles(w http.ResponseWriter, values url.Values) {
	pathPrefix := strings.TrimSpace(values.Get("PathPrefix"))
	if pathPrefix == "" {
		pathPrefix = "/"
	}
	maxItems := 100
	if raw := strings.TrimSpace(values.Get("MaxItems")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > listRolesMaxItemsCap {
			writeIAMFault(w, "ValidationError", "MaxItems must be between 1 and 1000")
			return
		}
		maxItems = n
	}
	offset := 0
	if raw := strings.TrimSpace(values.Get("Marker")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeIAMFault(w, "ValidationError", "Invalid Marker")
			return
		}
		offset = n
	}

	all, err := h.Store.ListRoles(context.Background(), nil)
	if err != nil {
		storeFault(w, err)
		return
	}
	filtered := make([]state.StoredIAMRole, 0, len(all))
	for _, role := range all {
		if strings.HasPrefix(role.Path, pathPrefix) {
			filtered = append(filtered, role)
		}
	}
	if offset > len(filtered) {
		offset = len(filtered)
	}
	end := offset + maxItems
	isTruncated := end < len(filtered)
	if end > len(filtered) {
		end = len(filtered)
	}
	page := filtered[offset:end]
	marker := ""
	if isTruncated {
		marker = strconv.Itoa(end)
	}
	queryresp.WriteIAMListRoles(w, page, isTruncated, marker)
}

func (h *Handler) tagRole(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("RoleName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	tags := parseIAMTags(values)
	if len(tags) == 0 {
		writeIAMFault(w, "InvalidInput", "At least one tag is required")
		return
	}
	if err := h.Store.TagRole(context.Background(), name, tags); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMTagRole(w)
}

func (h *Handler) listRoleTags(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("RoleName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	tags, err := h.Store.ListRoleTags(context.Background(), name)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMListRoleTags(w, tags)
}

func (h *Handler) untagRole(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("RoleName"))
	if name == "" {
		writeIAMFault(w, "MissingParameter", "RoleName is required")
		return
	}
	keys := parseIAMTagKeys(values)
	if len(keys) == 0 {
		writeIAMFault(w, "InvalidInput", "At least one tag key is required")
		return
	}
	if err := h.Store.UntagRole(context.Background(), name, keys); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMUntagRole(w)
}

func (h *Handler) tagPolicy(w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("PolicyArn"))
	if arn == "" {
		writeIAMFault(w, "MissingParameter", "PolicyArn is required")
		return
	}
	tags := parseIAMTags(values)
	if len(tags) == 0 {
		writeIAMFault(w, "InvalidInput", "At least one tag is required")
		return
	}
	if err := h.Store.TagPolicy(context.Background(), arn, tags); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMTagPolicy(w)
}

func (h *Handler) listPolicyTags(w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("PolicyArn"))
	if arn == "" {
		writeIAMFault(w, "MissingParameter", "PolicyArn is required")
		return
	}
	tags, err := h.Store.ListPolicyTags(context.Background(), arn)
	if err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMListPolicyTags(w, tags)
}

func (h *Handler) untagPolicy(w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("PolicyArn"))
	if arn == "" {
		writeIAMFault(w, "MissingParameter", "PolicyArn is required")
		return
	}
	keys := parseIAMTagKeys(values)
	if len(keys) == 0 {
		writeIAMFault(w, "InvalidInput", "At least one tag key is required")
		return
	}
	if err := h.Store.UntagPolicy(context.Background(), arn, keys); err != nil {
		storeFault(w, err)
		return
	}
	queryresp.WriteIAMUntagPolicy(w)
}

func parseMaxSessionDuration(values url.Values) (int, error) {
	v := strings.TrimSpace(values.Get("MaxSessionDuration"))
	if v == "" {
		return state.DefaultIAMMaxSessionDuration, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || !validMaxSessionDuration(n) {
		return 0, errors.New("MaxSessionDuration must be an integer between 3600 and 43200")
	}
	return n, nil
}

func validMaxSessionDuration(n int) bool {
	return n >= minIAMMaxSessionDuration && n <= maxIAMMaxSessionDuration
}

func storeFault(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, state.ErrIAMRoleNotFound), errors.Is(err, state.ErrIAMPolicyNotFound), errors.Is(err, state.ErrIAMAttachmentNotFound), errors.Is(err, state.ErrIAMInlinePolicyNotFound):
		writeIAMFault(w, "NoSuchEntity", err.Error())
	case errors.Is(err, state.ErrIAMRoleAlreadyExists), errors.Is(err, state.ErrIAMPolicyAlreadyExists), errors.Is(err, state.ErrIAMAttachmentAlreadyExists):
		writeIAMFault(w, "EntityAlreadyExists", err.Error())
	case errors.Is(err, state.ErrIAMDeleteConflict):
		writeIAMFault(w, "DeleteConflict", "Cannot delete entity, must detach all policies first.")
	default:
		writeIAMFault(w, "ServiceFailure", err.Error())
	}
}
