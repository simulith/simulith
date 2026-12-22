package iam

import (
	"net/http"
	"net/url"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// Handler serves IAM Query operations.
type Handler struct {
	Store     state.IAMStore
	Region    string
	AccountID string
}

// NewHandler builds an IAM handler.
func NewHandler(store state.IAMStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}

// ServeOperation handles a supported IAM Query operation.
func (h *Handler) ServeOperation(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) bool {
	switch op.Name {
	case "CreateRole":
		h.createRole(w, values)
	case "GetRole":
		h.getRole(w, values)
	case "UpdateRole":
		h.updateRole(w, values)
	case "DeleteRole":
		h.deleteRole(w, values)
	case "CreatePolicy":
		h.createPolicy(w, values)
	case "GetPolicy":
		h.getPolicy(w, values)
	case "GetPolicyVersion":
		h.getPolicyVersion(w, values)
	case "ListPolicyVersions":
		h.listPolicyVersions(w, values)
	case "DeletePolicy":
		h.deletePolicy(w, values)
	case "AttachRolePolicy":
		h.attachRolePolicy(w, values)
	case "DetachRolePolicy":
		h.detachRolePolicy(w, values)
	case "ListAttachedRolePolicies":
		h.listAttachedRolePolicies(w, values)
	case "PutRolePolicy":
		h.putRolePolicy(w, values)
	case "GetRolePolicy":
		h.getRolePolicy(w, values)
	case "DeleteRolePolicy":
		h.deleteRolePolicy(w, values)
	case "ListRolePolicies":
		h.listRolePolicies(w, values)
	case "ListInstanceProfilesForRole":
		h.listInstanceProfilesForRole(w, values)
	case "ListRoles":
		h.listRoles(w, values)
	case "TagRole":
		h.tagRole(w, values)
	case "ListRoleTags":
		h.listRoleTags(w, values)
	case "UntagRole":
		h.untagRole(w, values)
	case "TagPolicy":
		h.tagPolicy(w, values)
	case "ListPolicyTags":
		h.listPolicyTags(w, values)
	case "UntagPolicy":
		h.untagPolicy(w, values)
	default:
		return false
	}
	return true
}
