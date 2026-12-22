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

func (h *Handler) deleteMessage(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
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

	if _, err := h.Store.DeleteMessage(ctx, queueName, receiptHandle); err != nil {
		if errors.Is(err, state.ErrInvalidReceiptHandle) {
			queryresp.WriteError(w, op.APIVersion, queryresp.ReceiptHandleInvalidFault(
				"The receipt handle provided is not valid."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to delete message"))
		return
	}

	queryresp.WriteDeleteMessage(w)
}
