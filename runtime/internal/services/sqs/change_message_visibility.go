package sqs

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) changeMessageVisibility(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	receiptHandle := strings.TrimSpace(values.Get("ReceiptHandle"))
	if receiptHandle == "" {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", "ReceiptHandle is required"))
		return
	}

	rawTimeout := strings.TrimSpace(values.Get("VisibilityTimeout"))
	if rawTimeout == "" {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", "VisibilityTimeout is required"))
		return
	}
	visibilitySec, err := ParseVisibilityTimeout(rawTimeout)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := context.Background()
	if _, err := state.ActiveQueue(ctx, h.Store, queueName); err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue metadata"))
		return
	}

	if err := h.Store.ChangeMessageVisibility(ctx, queueName, receiptHandle, visibilitySec); err != nil {
		if errors.Is(err, state.ErrInvalidReceiptHandle) {
			queryresp.WriteError(w, op.APIVersion, queryresp.ReceiptHandleInvalidFault(
				"The receipt handle provided is not valid."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to change message visibility"))
		return
	}

	queryresp.WriteChangeMessageVisibility(w)
}
