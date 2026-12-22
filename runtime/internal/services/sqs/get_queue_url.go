package sqs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) getQueueUrl(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	if err := h.validateQueueOwnerAccount(values); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	name := values.Get("QueueName")
	if err := ValidateQueueName(name); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := context.Background()
	queue, err := h.Store.GetQueue(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue metadata"))
		return
	}

	queryresp.WriteGetQueueUrl(w, queue.QueueURL)
}

func (h *Handler) validateQueueOwnerAccount(values url.Values) error {
	owner := strings.TrimSpace(values.Get("QueueOwnerAWSAccountId"))
	if owner == "" {
		return nil
	}
	if owner != h.AccountID {
		return fmt.Errorf("cross-account queue access is not supported in local MVP")
	}
	return nil
}
