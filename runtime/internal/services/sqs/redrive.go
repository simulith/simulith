package sqs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

type redrivePolicy struct {
	DeadLetterTargetArn string `json:"deadLetterTargetArn"`
	MaxReceiveCount     int    `json:"maxReceiveCount"`
}

// ParseQueueNameFromARN extracts the queue name from an SQS queue ARN.
func ParseQueueNameFromARN(arn string) (string, error) {
	arn = strings.TrimSpace(arn)
	if !strings.HasPrefix(arn, "arn:aws:sqs:") {
		return "", fmt.Errorf("invalid queue ARN")
	}
	parts := strings.Split(arn, ":")
	if len(parts) < 6 || parts[5] == "" {
		return "", fmt.Errorf("invalid queue ARN")
	}
	return parts[5], nil
}

func (h *Handler) listDeadLetterSourceQueues(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := strings.TrimSpace(values.Get("QueueUrl"))
	if queueURL == "" {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("MissingParameter", "QueueUrl is required"))
		return
	}
	dlqName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := context.Background()
	dlq, err := state.ActiveQueue(ctx, h.Store, dlqName)
	if err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("AWS.SimpleQueueService.NonExistentQueue", "The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue"))
		return
	}

	dlqArn := BuildQueueArn(h.Region, h.AccountID, dlq.Name)
	sourceURLs, err := h.deadLetterSourceQueueURLs(ctx, dlqArn)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to list source queues"))
		return
	}

	filter, err := parseListQueuesFilter(values)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}
	page := paginateStringSlice(sourceURLs, filter.MaxResults, filter.Offset)
	queryresp.WriteListDeadLetterSourceQueues(w, page.items, page.nextToken)
}

func (h *Handler) startMessageMoveTask(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) {
	sourceArn := strings.TrimSpace(values.Get("SourceArn"))
	if sourceArn == "" {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("MissingParameter", "SourceArn is required"))
		return
	}
	sourceName, err := ParseQueueNameFromARN(sourceArn)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	ctx := context.Background()
	if _, err := state.ActiveQueue(ctx, h.Store, sourceName); err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("AWS.SimpleQueueService.NonExistentQueue", "The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load source queue"))
		return
	}

	sourceArnNorm := BuildQueueArn(h.Region, h.AccountID, sourceName)
	sourceURLs, err := h.deadLetterSourceQueueURLs(ctx, sourceArnNorm)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to resolve DLQ sources"))
		return
	}
	if len(sourceURLs) == 0 {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue",
			"SourceArn must be the ARN of a dead-letter queue that has at least one source queue"))
		return
	}

	destName, err := h.resolveRedriveDestination(values.Get("DestinationArn"), sourceURLs)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}
	if _, err := state.ActiveQueue(ctx, h.Store, destName); err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("AWS.SimpleQueueService.NonExistentQueue", "The specified destination queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load destination queue"))
		return
	}

	if !sourceQueueTargetsDLQ(ctx, h.Store, destName, sourceArnNorm, h.Region, h.AccountID) {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue",
			"DestinationArn must be a source queue configured to use this dead-letter queue"))
		return
	}

	if _, err := h.Store.MoveVisibleMessages(ctx, sourceName, destName); err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to move messages"))
		return
	}

	taskID, err := uuid.NewRandom()
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to create task handle"))
		return
	}
	queryresp.WriteStartMessageMoveTask(w, taskID.String())
}

func (h *Handler) deadLetterSourceQueueURLs(ctx context.Context, dlqArn string) ([]string, error) {
	page, err := h.Store.ListQueues(ctx, state.ListQueuesFilter{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, queueURL := range page.QueueURLs {
		name, err := ParseQueueNameFromURL(queueURL)
		if err != nil {
			continue
		}
		q, err := state.ActiveQueue(ctx, h.Store, name)
		if err != nil {
			continue
		}
		policy, ok := parseStoredRedrivePolicy(q.Attributes)
		if !ok || policy.DeadLetterTargetArn != dlqArn {
			continue
		}
		out = append(out, queueURL)
	}
	return out, nil
}

func parseStoredRedrivePolicy(attrsJSON []byte) (redrivePolicy, bool) {
	if len(attrsJSON) == 0 {
		return redrivePolicy{}, false
	}
	var stored map[string]string
	if err := json.Unmarshal(attrsJSON, &stored); err != nil {
		return redrivePolicy{}, false
	}
	raw := strings.TrimSpace(stored["RedrivePolicy"])
	if raw == "" {
		return redrivePolicy{}, false
	}
	var policy redrivePolicy
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
		return redrivePolicy{}, false
	}
	if policy.DeadLetterTargetArn == "" {
		return redrivePolicy{}, false
	}
	return policy, true
}

func sourceQueueTargetsDLQ(ctx context.Context, store state.SQSStore, sourceName, dlqArn, region, accountID string) bool {
	q, err := state.ActiveQueue(ctx, store, sourceName)
	if err != nil {
		return false
	}
	policy, ok := parseStoredRedrivePolicy(q.Attributes)
	if !ok {
		return false
	}
	return policy.DeadLetterTargetArn == dlqArn
}

func (h *Handler) resolveRedriveDestination(destArn string, sourceURLs []string) (string, error) {
	destArn = strings.TrimSpace(destArn)
	if destArn != "" {
		return ParseQueueNameFromARN(destArn)
	}
	if len(sourceURLs) != 1 {
		return "", fmt.Errorf("DestinationArn is required when more than one source queue uses this dead-letter queue")
	}
	return ParseQueueNameFromURL(sourceURLs[0])
}

type stringPage struct {
	items     []string
	nextToken string
}

func paginateStringSlice(all []string, maxResults, offset int) stringPage {
	if maxResults <= 0 {
		maxResults = len(all)
	}
	if maxResults > listQueuesMaxResultsCap {
		maxResults = listQueuesMaxResultsCap
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= len(all) {
		return stringPage{items: nil}
	}
	end := offset + maxResults
	if end > len(all) {
		end = len(all)
	}
	items := all[offset:end]
	next := ""
	if end < len(all) {
		next = strconv.Itoa(end)
	}
	return stringPage{items: items, nextToken: next}
}
