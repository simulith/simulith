package sqs

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

// Handler serves SQS operations backed by local queue metadata storage.
type Handler struct {
	Store     state.SQSStore
	Region    string
	AccountID string
}

// NewHandler builds an SQS handler.
func NewHandler(store state.SQSStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Region: region, AccountID: accountID}
}

// ServeOperation handles a supported SQS Query operation.
func (h *Handler) ServeOperation(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) bool {
	switch op.Name {
	case "CreateQueue":
		h.createQueue(w, r, op, values)
		return true
	case "SendMessage":
		h.sendMessage(w, r, op, values)
		return true
	case "SendMessageBatch":
		h.sendMessageBatch(w, r, op, values)
		return true
	case "ReceiveMessage":
		h.receiveMessage(w, r, op, values)
		return true
	case "DeleteMessage":
		h.deleteMessage(w, r, op, values)
		return true
	case "DeleteMessageBatch":
		h.deleteMessageBatch(w, r, op, values)
		return true
	case "ChangeMessageVisibility":
		h.changeMessageVisibility(w, r, op, values)
		return true
	case "ChangeMessageVisibilityBatch":
		h.changeMessageVisibilityBatch(w, r, op, values)
		return true
	case "GetQueueAttributes":
		h.getQueueAttributes(w, r, op, values)
		return true
	case "GetQueueUrl":
		h.getQueueUrl(w, r, op, values)
		return true
	case "ListQueues":
		h.listQueues(w, r, op, values)
		return true
	case "DeleteQueue":
		h.deleteQueue(w, r, op, values)
		return true
	case "SetQueueAttributes":
		h.setQueueAttributes(w, r, op, values)
		return true
	case "PurgeQueue":
		h.purgeQueue(w, r, op, values)
		return true
	case "ListDeadLetterSourceQueues":
		h.listDeadLetterSourceQueues(w, r, op, values)
		return true
	case "StartMessageMoveTask":
		h.startMessageMoveTask(w, r, op, values)
		return true
	case "TagQueue":
		h.tagQueue(w, r, op, values)
		return true
	case "UntagQueue":
		h.untagQueue(w, r, op, values)
		return true
	case "ListQueueTags":
		h.listQueueTags(w, r, op, values)
		return true
	default:
		return false
	}
}

func (h *Handler) createQueue(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
	name := values.Get("QueueName")
	if err := ValidateQueueName(name); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	attrs := ParseAttributes(values)
	var normErr error
	attrs, normErr = NormalizeCreateQueueAttributes(name, attrs)
	if normErr != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", normErr.Error()))
		return
	}
	if err := RejectUnsupportedAttributes(attrs); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidAttributeValue", err.Error()))
		return
	}

	attrsJSON, err := AttributesJSON(attrs)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", "invalid queue attributes"))
		return
	}

	ctx := context.Background()
	existing, err := h.Store.GetQueue(ctx, name)
	if err != nil && !errors.Is(err, state.ErrQueueNotFound) {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue metadata"))
		return
	}
	if existing != nil {
		match, matchErr := AttributesMatchForCreate(attrs, existing.Attributes)
		if matchErr != nil {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", matchErr.Error()))
			return
		}
		if match {
			queryresp.WriteCreateQueue(w, existing.QueueURL)
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("QueueAlreadyExists",
			"A queue already exists with the same name: "+name))
		return
	}

	queueURL := BuildQueueURL(r, h.AccountID, name)
	if err := h.Store.PutQueue(ctx, name, queueURL, attrsJSON); err != nil {
		if errors.Is(err, state.ErrQueueExists) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("QueueAlreadyExists",
				"A queue already exists with the same name: "+name))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to store queue metadata"))
		return
	}

	queryresp.WriteCreateQueue(w, queueURL)
}

func (h *Handler) sendMessage(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	messageBody := values.Get("MessageBody")
	if err := ValidateMessageBody(messageBody); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	delaySeconds, err := ParseDelaySeconds(values)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := context.Background()
	queue, err := state.ActiveQueue(ctx, h.Store, queueName)
	if err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue metadata"))
		return
	}

	fifo := QueueIsFIFO(queue)
	groupID, dedupID, err := ValidateSendParamsForQueue(fifo, ContentBasedDeduplicationEnabled(queue), values)
	if err != nil {
		code := "InvalidParameterValue"
		var missing *MissingParameterError
		if errors.As(err, &missing) {
			code = "MissingParameter"
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(code, err.Error()))
		return
	}
	if err := ValidateFIFOPerMessageDelay(fifo, delaySeconds); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	attrs := ParseMessageAttributes(values)
	attrsJSON, err := MessageAttributesJSON(attrs)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", "invalid message attributes"))
		return
	}

	messageID, err := NewMessageID()
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to generate message id"))
		return
	}
	md5Body := MD5OfBody(messageBody)
	stored := state.StoredMessage{
		MessageID:    messageID,
		QueueName:    queueName,
		Body:         messageBody,
		Attributes:   attrsJSON,
		MD5Body:      md5Body,
		DelaySeconds: delaySeconds,
		VisibleAfter: VisibleAfterUTC(delaySeconds),
	}

	var sequenceNumber string
	if fifo {
		stored.MessageGroupID = groupID
		var deduped bool
		messageID, sequenceNumber, deduped, err = h.Store.PutFIFOMessage(ctx, stored, dedupID)
		if err != nil {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to store message"))
			return
		}
		_ = deduped
	} else if err := h.Store.PutMessage(ctx, stored); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to store message"))
		return
	}

	queryresp.WriteSendMessage(w, messageID, md5Body, sequenceNumber)
}

func (h *Handler) receiveMessage(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	maxMessages, err := ParseMaxNumberOfMessages(values.Get("MaxNumberOfMessages"))
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	visibilitySec, err := ParseVisibilityTimeout(values.Get("VisibilityTimeout"))
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := r.Context()
	queue, err := state.ActiveQueue(ctx, h.Store, queueName)
	if err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue metadata"))
		return
	}

	waitSec, err := ResolveEffectiveWaitSeconds(values, queue)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	msgs, err := ReceiveMessagesWithWait(ctx, h.Store, queueName, maxMessages, visibilitySec, waitSec, QueueIsFIFO(queue))
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to receive messages"))
		return
	}

	sysNames := CollectSystemAttributeNames(values)
	msgNames := CollectMessageAttributeNames(values)
	payloads := buildReceivedPayloads(msgs, sysNames, msgNames)
	queryresp.WriteReceiveMessage(w, payloads)
}
