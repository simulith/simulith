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

func (h *Handler) deleteMessageBatch(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	entries, batchErr := ParseDeleteMessageBatchEntries(values)
	if batchErr != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(batchErr.Code, batchErr.Message))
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

	var successful []queryresp.DeleteMessageBatchResultEntry
	var failed []queryresp.BatchResultErrorEntry

	for _, entry := range entries {
		if entry.ReceiptHandle == "" {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InvalidParameterValue", SenderFault: true,
				Message: "ReceiptHandle is required",
			})
			continue
		}

		deleted, err := h.Store.DeleteMessage(ctx, queueName, entry.ReceiptHandle)
		if err != nil {
			if errors.Is(err, state.ErrInvalidReceiptHandle) {
				failed = append(failed, queryresp.BatchResultErrorEntry{
					ID: entry.ID, Code: "ReceiptHandleIsInvalid", SenderFault: true,
					Message: "The receipt handle provided is not valid.",
				})
				continue
			}
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InternalError", SenderFault: false,
				Message: "failed to delete message",
			})
			continue
		}
		_ = deleted // stale handle: no-op delete still reports success (parity)
		successful = append(successful, queryresp.DeleteMessageBatchResultEntry{ID: entry.ID})
	}

	queryresp.WriteDeleteMessageBatch(w, successful, failed)
}
