package cloudfront

import (
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// Handler serves CloudFront REST/XML requests (/2020-05-31/*) and viewer requests
// matched by distribution Host (domain name or alias).
type Handler struct {
	Store     state.CloudFrontStore
	S3        state.S3Store
	Region    string
	AccountID string
}

// NewHandler builds a CloudFront handler.
func NewHandler(store state.CloudFrontStore, s3Store state.S3Store, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{Store: store, S3: s3Store, Region: region, AccountID: accountID}
}
