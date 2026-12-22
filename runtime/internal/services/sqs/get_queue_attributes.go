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

func (h *Handler) getQueueAttributes(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	if queueURL == "" {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", "QueueUrl is required"))
		return
	}

	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := context.Background()
	queue, err := h.Store.GetQueue(ctx, queueName)
	if err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue metadata"))
		return
	}

	counts, err := h.Store.GetQueueMessageCounts(ctx, queueName)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to count queue messages"))
		return
	}

	full := BuildQueueAttributes(queue, counts, h.Region, h.AccountID)
	filtered := FilterQueueAttributes(full, ParseGetQueueAttributeNames(values))
	entries := SortedAttributeEntries(filtered)
	queryresp.WriteGetQueueAttributes(w, entries)
}
