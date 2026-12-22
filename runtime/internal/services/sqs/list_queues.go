package sqs

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const listQueuesMaxResultsCap = 1000

func (h *Handler) listQueues(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	filter, err := parseListQueuesFilter(values)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := context.Background()
	page, err := h.Store.ListQueues(ctx, filter)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to list queues"))
		return
	}

	queryresp.WriteListQueues(w, page.QueueURLs, page.NextToken)
}

func parseListQueuesFilter(values url.Values) (state.ListQueuesFilter, error) {
	filter := state.ListQueuesFilter{
		NamePrefix: strings.TrimSpace(values.Get("QueueNamePrefix")),
	}

	if raw := strings.TrimSpace(values.Get("MaxResults")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > listQueuesMaxResultsCap {
			return filter, fmt.Errorf("MaxResults must be between 1 and %d", listQueuesMaxResultsCap)
		}
		filter.MaxResults = n
	}

	if raw := strings.TrimSpace(values.Get("NextToken")); raw != "" {
		offset, err := state.ParseListQueuesOffset(raw)
		if err != nil {
			return filter, err
		}
		filter.Offset = offset
	}

	return filter, nil
}
