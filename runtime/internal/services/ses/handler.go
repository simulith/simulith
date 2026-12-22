package ses

import (
	"net/http"
	"net/url"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// Handler serves SES Classic Query operations.
type Handler struct {
	Store     state.SESStore
	Region    string
	AccountID string
}

// NewHandler builds an SES handler.
func NewHandler(store state.SESStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}

// ServeOperation handles a supported SES Query operation.
func (h *Handler) ServeOperation(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) bool {
	switch op.Name {
	case "VerifyEmailIdentity":
		h.verifyEmailIdentity(w, values)
	case "DeleteIdentity":
		h.deleteIdentity(w, values)
	case "ListIdentities":
		h.listIdentities(w)
	case "GetIdentityVerificationAttributes":
		h.getIdentityVerificationAttributes(w, values)
	case "CreateTemplate":
		h.createTemplate(w, values)
	case "GetTemplate":
		h.getTemplate(w, values)
	case "DeleteTemplate":
		h.deleteTemplate(w, values)
	case "UpdateTemplate":
		h.updateTemplate(w, values)
	case "ListTemplates":
		h.listTemplates(w)
	case "SendEmail":
		h.sendEmail(w, values)
	case "SendTemplatedEmail":
		h.sendTemplatedEmail(w, values)
	case "SendRawEmail":
		h.sendRawEmail(w, values)
	default:
		return false
	}
	return true
}

func writeSESFault(w http.ResponseWriter, code, message string) {
	queryresp.WriteSESError(w, queryresp.SenderFault(code, message))
}
