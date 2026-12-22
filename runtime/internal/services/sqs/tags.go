package sqs

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

// ParseTagMap extracts Tag.N.Key / Tag.N.Value pairs from Query form values.
func ParseTagMap(values url.Values) map[string]string {
	type pair struct {
		key, val string
	}
	byIndex := map[int]*pair{}
	for key := range values {
		if !strings.HasPrefix(key, "Tag.") {
			continue
		}
		parts := strings.Split(key, ".")
		if len(parts) != 3 {
			continue
		}
		idx, err := strconv.Atoi(parts[1])
		if err != nil || idx < 1 {
			continue
		}
		if byIndex[idx] == nil {
			byIndex[idx] = &pair{}
		}
		switch parts[2] {
		case "Key":
			byIndex[idx].key = values.Get(key)
		case "Value":
			byIndex[idx].val = values.Get(key)
		}
	}
	if len(byIndex) == 0 {
		return nil
	}
	indices := make([]int, 0, len(byIndex))
	for i := range byIndex {
		indices = append(indices, i)
	}
	sort.Ints(indices)
	out := make(map[string]string)
	for _, i := range indices {
		p := byIndex[i]
		key := strings.TrimSpace(p.key)
		if key == "" {
			continue
		}
		out[key] = p.val
	}
	return out
}

// ParseTagKeys extracts TagKey.N members from Query form values.
func ParseTagKeys(values url.Values) []string {
	var keys []string
	for key := range values {
		if !strings.HasPrefix(key, "TagKey.") {
			continue
		}
		parts := strings.Split(key, ".")
		if len(parts) != 2 {
			continue
		}
		if v := strings.TrimSpace(values.Get(key)); v != "" {
			keys = append(keys, v)
		}
	}
	sort.Strings(keys)
	return keys
}

func (h *Handler) tagQueue(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := strings.TrimSpace(values.Get("QueueUrl"))
	if queueURL == "" {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", "QueueUrl is required"))
		return
	}
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	incoming := ParseTagMap(values)
	if len(incoming) == 0 {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", "Tags are required"))
		return
	}

	ctx := context.Background()
	if err := h.Store.MergeQueueTags(ctx, queueName, incoming); err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		if errors.Is(err, state.ErrTooManyQueueTags) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue",
				"Cannot add more than 50 tags to a queue"))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to update queue tags"))
		return
	}
	queryresp.WriteTagQueue(w)
}

func (h *Handler) untagQueue(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := strings.TrimSpace(values.Get("QueueUrl"))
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
	if err := h.Store.RemoveQueueTagKeys(ctx, queueName, ParseTagKeys(values)); err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to update queue tags"))
		return
	}
	queryresp.WriteUntagQueue(w)
}

func (h *Handler) listQueueTags(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := strings.TrimSpace(values.Get("QueueUrl"))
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
	tags, err := h.Store.GetQueueTags(ctx, queueName)
	if err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue tags"))
		return
	}
	queryresp.WriteListQueueTags(w, sortedTagEntries(tags))
}

func sortedTagEntries(tags map[string]string) []queryresp.TagEntry {
	if len(tags) == 0 {
		return nil
	}
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]queryresp.TagEntry, 0, len(keys))
	for _, k := range keys {
		out = append(out, queryresp.TagEntry{Key: k, Value: tags[k]})
	}
	return out
}
