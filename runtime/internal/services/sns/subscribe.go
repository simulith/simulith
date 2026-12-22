package sns

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) subscribe(ctx context.Context, w http.ResponseWriter, values url.Values) {
	topicARN := strings.TrimSpace(values.Get("TopicArn"))
	protocol := strings.ToLower(strings.TrimSpace(values.Get("Protocol")))
	endpoint := strings.TrimSpace(values.Get("Endpoint"))
	if topicARN == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: TopicArn")
		return
	}
	if protocol == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: Protocol")
		return
	}
	if endpoint == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: Endpoint")
		return
	}
	if protocol != "lambda" && protocol != "sqs" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: Protocol")
		return
	}
	if err := validateSubscribeEndpoint(protocol, endpoint); err != nil {
		writeSNSFault(w, "InvalidParameter", err.Error())
		return
	}
	if _, err := h.Store.GetTopicByARN(ctx, topicARN); err != nil {
		if errors.Is(err, state.ErrSNSTopicNotFound) {
			writeSNSFault(w, "NotFound", "Topic does not exist")
			return
		}
		writeSNSFault(w, "InternalError", "failed to subscribe")
		return
	}
	policy, err := normalizeFilterPolicy(attributeMap(values)["FilterPolicy"])
	if err != nil {
		writeRequestError(w, err)
		return
	}
	subID := newSubscriptionID()
	subARN := subscriptionARN(topicARN, subID)
	now := time.Now().UTC().Format(time.RFC3339)
	sub := state.StoredSNSSubscription{
		SubscriptionARN: subARN,
		TopicARN:        topicARN,
		Protocol:        protocol,
		Endpoint:        endpoint,
		Owner:           h.AccountID,
		CreatedAt:       now,
		FilterPolicy:    policy,
	}
	if err := h.Store.CreateSubscription(ctx, sub); err != nil {
		writeSNSFault(w, "InternalError", "failed to subscribe")
		return
	}
	queryresp.WriteSNSSubscribe(w, subARN)
}

func (h *Handler) unsubscribe(ctx context.Context, w http.ResponseWriter, values url.Values) {
	subARN := strings.TrimSpace(values.Get("SubscriptionArn"))
	if subARN == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: SubscriptionArn")
		return
	}
	if err := h.Store.DeleteSubscription(ctx, subARN); err != nil {
		if errors.Is(err, state.ErrSNSSubscriptionNotFound) {
			writeSNSFault(w, "NotFound", "Subscription does not exist")
			return
		}
		writeSNSFault(w, "InternalError", "failed to unsubscribe")
		return
	}
	queryresp.WriteSNSEmpty(w, "Unsubscribe")
}

func (h *Handler) listSubscriptionsByTopic(ctx context.Context, w http.ResponseWriter, values url.Values) {
	topicARN := strings.TrimSpace(values.Get("TopicArn"))
	if topicARN == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: TopicArn")
		return
	}
	if _, err := h.Store.GetTopicByARN(ctx, topicARN); err != nil {
		if errors.Is(err, state.ErrSNSTopicNotFound) {
			writeSNSFault(w, "NotFound", "Topic does not exist")
			return
		}
		writeSNSFault(w, "InternalError", "failed to list subscriptions")
		return
	}
	subs, err := h.Store.ListSubscriptionsByTopicARN(ctx, topicARN)
	if err != nil {
		writeSNSFault(w, "InternalError", "failed to list subscriptions")
		return
	}
	queryresp.WriteSNSListSubscriptionsByTopic(w, subs)
}

func validateSubscribeEndpoint(protocol, endpoint string) error {
	switch protocol {
	case "lambda":
		if strings.Contains(endpoint, ":function:") || !strings.HasPrefix(endpoint, "arn:") {
			return nil
		}
		if strings.Contains(endpoint, " ") {
			return errors.New("Invalid parameter: Endpoint")
		}
		return nil
	case "sqs":
		if _, ok := parseSQSQueueNameFromARN(endpoint); ok {
			return nil
		}
		return errors.New("Invalid parameter: Endpoint")
	default:
		return errors.New("Invalid parameter: Protocol")
	}
}
