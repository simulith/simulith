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

func (h *Handler) changeMessageVisibilityBatch(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	entries, batchErr := ParseChangeMessageVisibilityBatchEntries(values)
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

	var successful []queryresp.ChangeMessageVisibilityBatchResultEntry
	var failed []queryresp.BatchResultErrorEntry

	for _, entry := range entries {
		if entry.ReceiptHandle == "" {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InvalidParameterValue", SenderFault: true,
				Message: "ReceiptHandle is required",
			})
			continue
		}
		if entry.VisibilityTimeout == nil {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InvalidParameterValue", SenderFault: true,
				Message: "VisibilityTimeout is required",
			})
			continue
		}
		visibilitySec, parseErr := ParseVisibilityTimeout(strings.TrimSpace(*entry.VisibilityTimeout))
		if parseErr != nil {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InvalidParameterValue", SenderFault: true,
				Message: parseErr.Error(),
			})
			continue
		}

		if err := h.Store.ChangeMessageVisibility(ctx, queueName, entry.ReceiptHandle, visibilitySec); err != nil {
			if errors.Is(err, state.ErrInvalidReceiptHandle) {
				failed = append(failed, queryresp.BatchResultErrorEntry{
					ID: entry.ID, Code: "ReceiptHandleIsInvalid", SenderFault: true,
					Message: "The receipt handle provided is not valid.",
				})
				continue
			}
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InternalError", SenderFault: false,
				Message: "failed to change message visibility",
			})
			continue
		}
		successful = append(successful, queryresp.ChangeMessageVisibilityBatchResultEntry{ID: entry.ID})
	}

	queryresp.WriteChangeMessageVisibilityBatch(w, successful, failed)
}
