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

const sqsFaultPurgeQueueInProgress = "AWS.SimpleQueueService.PurgeQueueInProgress"

func (h *Handler) purgeQueue(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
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

	if err := h.Store.PurgeQueue(ctx, queueName); err != nil {
		if errors.Is(err, state.ErrPurgeQueueInProgress) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultPurgeQueueInProgress,
				"Only one PurgeQueue operation on "+queueName+" is allowed every 60 seconds."))
			return
		}
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to purge queue"))
		return
	}

	queryresp.WritePurgeQueue(w)
}
