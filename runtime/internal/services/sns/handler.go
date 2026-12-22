package sns

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// Handler serves SNS Query operations.
type Handler struct {
	Store     state.SNSStore
	SQS       SQSMessageWriter
	Lambda    AsyncLambdaInvoker
	Region    string
	AccountID string
}

// NewHandler builds an SNS handler.
func NewHandler(store state.SNSStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}

// ServeOperation handles a supported SNS Query operation.
func (h *Handler) ServeOperation(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) bool {
	ctx := r.Context()
	switch op.Name {
	case "CreateTopic":
		h.createTopic(ctx, w, values)
	case "DeleteTopic":
		h.deleteTopic(ctx, w, values)
	case "ListTopics":
		h.listTopics(ctx, w)
	case "GetTopicAttributes":
		h.getTopicAttributes(ctx, w, values)
	case "SetTopicAttributes":
		h.setTopicAttributes(ctx, w, values)
	case "Publish":
		h.publish(ctx, w, values)
	case "GetSubscriptionAttributes":
		h.getSubscriptionAttributes(ctx, w, values)
	case "Subscribe":
		h.subscribe(ctx, w, values)
	case "Unsubscribe":
		h.unsubscribe(ctx, w, values)
	case "ListSubscriptionsByTopic":
		h.listSubscriptionsByTopic(ctx, w, values)
	default:
		return false
	}
	return true
}

func (h *Handler) createTopic(ctx context.Context, w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("Name"))
	if name == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: Name")
		return
	}
	fifo, contentBased, err := normalizeFIFOCreate(name, attributeMap(values))
	if err != nil {
		writeRequestError(w, err)
		return
	}
	arn := TopicARN(h.Region, h.AccountID, name)
	now := time.Now().UTC().Format(time.RFC3339)
	if existing, getErr := h.Store.GetTopicByARN(ctx, arn); getErr == nil {
		if existing.Fifo != fifo {
			writeSNSFault(w, "InvalidParameter", "Cannot change FIFO setting on an existing topic")
			return
		}
		queryresp.WriteSNSCreateTopic(w, arn)
		return
	} else if !errors.Is(getErr, state.ErrSNSTopicNotFound) {
		writeSNSFault(w, "InternalError", "failed to create topic")
		return
	}
	if err := h.Store.CreateTopic(ctx, name, arn, now); err != nil {
		writeSNSFault(w, "InternalError", "failed to create topic")
		return
	}
	if fifo || contentBased {
		if err := h.Store.UpdateTopicFIFO(ctx, arn, fifo, contentBased); err != nil {
			writeSNSFault(w, "InternalError", "failed to create topic")
			return
		}
	}
	queryresp.WriteSNSCreateTopic(w, arn)
}

func (h *Handler) deleteTopic(ctx context.Context, w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("TopicArn"))
	if arn == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: TopicArn")
		return
	}
	if err := h.Store.DeleteTopic(ctx, arn); err != nil {
		if errors.Is(err, state.ErrSNSTopicNotFound) {
			writeSNSFault(w, "NotFound", "Topic does not exist")
			return
		}
		writeSNSFault(w, "InternalError", "failed to delete topic")
		return
	}
	queryresp.WriteSNSEmpty(w, "DeleteTopic")
}

func (h *Handler) listTopics(ctx context.Context, w http.ResponseWriter) {
	topics, err := h.Store.ListTopics(ctx)
	if err != nil {
		writeSNSFault(w, "InternalError", "failed to list topics")
		return
	}
	arns := make([]string, 0, len(topics))
	for _, t := range topics {
		arns = append(arns, t.TopicARN)
	}
	queryresp.WriteSNSListTopics(w, arns)
}

func (h *Handler) getTopicAttributes(ctx context.Context, w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("TopicArn"))
	if arn == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: TopicArn")
		return
	}
	topic, err := h.Store.GetTopicByARN(ctx, arn)
	if err != nil {
		if errors.Is(err, state.ErrSNSTopicNotFound) {
			writeSNSFault(w, "NotFound", "Topic does not exist")
			return
		}
		writeSNSFault(w, "InternalError", "failed to get topic")
		return
	}
	attrs := snsTopicAttributes(topic, h.AccountID)
	if subs, listErr := h.Store.ListSubscriptionsByTopicARN(ctx, arn); listErr == nil {
		var confirmed, pending int
		for _, sub := range subs {
			if sub.SubscriptionARN == "PendingConfirmation" {
				pending++
			} else {
				confirmed++
			}
		}
		attrs["SubscriptionsConfirmed"] = strconv.Itoa(confirmed)
		attrs["SubscriptionsPending"] = strconv.Itoa(pending)
	}
	queryresp.WriteSNSGetTopicAttributes(w, attrs)
}

func (h *Handler) publish(ctx context.Context, w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("TopicArn"))
	message := values.Get("Message")
	if arn == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: TopicArn")
		return
	}
	if strings.TrimSpace(message) == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: Message")
		return
	}
	subject := strings.TrimSpace(values.Get("Subject"))
	messageID, err := h.publishMessage(ctx, arn, subject, message, values)
	if err != nil {
		if errors.Is(err, state.ErrSNSTopicNotFound) {
			writeSNSFault(w, "NotFound", "Topic does not exist")
			return
		}
		if writeRequestError(w, err) {
			return
		}
		writeSNSFault(w, "InternalError", "failed to publish")
		return
	}
	queryresp.WriteSNSPublish(w, messageID)
}

// PublishToTopicARN stores a message for an existing topic (used by HTTP Publish and alarm actions).
func (h *Handler) PublishToTopicARN(ctx context.Context, topicARN, subject, message string) (string, error) {
	return h.publishMessage(ctx, topicARN, subject, message, nil)
}

func (h *Handler) publishMessage(ctx context.Context, topicARN, subject, message string, values url.Values) (string, error) {
	topic, err := h.Store.GetTopicByARN(ctx, topicARN)
	if err != nil {
		return "", err
	}
	groupID, dedupID, attrs, err := validatePublish(topic, values)
	if err != nil {
		return "", err
	}
	if dedupID != "" {
		existing, found, err := h.Store.FindMessageIDByDedup(ctx, topicARN, dedupID)
		if err != nil {
			return "", err
		}
		if found {
			return existing, nil
		}
	}
	messageID := newMessageID()
	now := time.Now().UTC().Format(time.RFC3339)
	if err := h.Store.PublishTrackedMessage(ctx, topicARN, messageID, subject, message, now, groupID, dedupID); err != nil {
		return "", err
	}
	h.dispatchPublish(ctx, topicARN, messageID, subject, message, now, attrs)
	return messageID, nil
}

func writeRequestError(w http.ResponseWriter, err error) bool {
	var reqErr *RequestError
	if !errors.As(err, &reqErr) || reqErr == nil {
		return false
	}
	writeSNSFault(w, reqErr.Code, reqErr.Message)
	return true
}

// TopicARN builds a standard SNS topic ARN.
func TopicARN(region, accountID, topicName string) string {
	return "arn:aws:sns:" + region + ":" + accountID + ":" + topicName
}

func writeSNSFault(w http.ResponseWriter, code, message string) {
	queryresp.WriteSNSError(w, queryresp.SenderFault(code, message))
}

func newMessageID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "simulith-sns-message"
	}
	return hex.EncodeToString(b[:])
}
