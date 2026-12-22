package sns

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) getSubscriptionAttributes(ctx context.Context, w http.ResponseWriter, values url.Values) {
	subARN := strings.TrimSpace(values.Get("SubscriptionArn"))
	if subARN == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: SubscriptionArn")
		return
	}
	sub, err := h.Store.GetSubscription(ctx, subARN)
	if err != nil {
		if errors.Is(err, state.ErrSNSSubscriptionNotFound) {
			writeSNSFault(w, "NotFound", "Subscription does not exist")
			return
		}
		writeSNSFault(w, "InternalError", "failed to get subscription attributes")
		return
	}
	queryresp.WriteSNSGetSubscriptionAttributes(w, snsSubscriptionAttributes(sub))
}

func snsSubscriptionAttributes(sub *state.StoredSNSSubscription) map[string]string {
	pending := "false"
	confirmed := "true"
	if sub.Protocol != "sqs" && sub.Protocol != "lambda" {
		pending = "true"
		confirmed = "false"
	}
	return map[string]string{
		"SubscriptionArn":              sub.SubscriptionARN,
		"TopicArn":                     sub.TopicARN,
		"Owner":                        sub.Owner,
		"Protocol":                     sub.Protocol,
		"Endpoint":                     sub.Endpoint,
		"PendingConfirmation":          pending,
		"ConfirmationWasAuthenticated": confirmed,
		"RawMessageDelivery":           "false",
		"FilterPolicy":                 sub.FilterPolicy,
		"FilterPolicyScope":            "MessageAttributes",
	}
}
