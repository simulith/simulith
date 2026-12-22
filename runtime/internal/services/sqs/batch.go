package sqs

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const maxBatchEntries = 10

// SendMessageBatchEntry is one SendMessageBatch request entry.
type SendMessageBatchEntry struct {
	ID           string
	MessageBody  string
	DelaySeconds int
}

// DeleteMessageBatchEntry is one DeleteMessageBatch request entry.
type DeleteMessageBatchEntry struct {
	ID            string
	ReceiptHandle string
}

// ChangeMessageVisibilityBatchEntry is one ChangeMessageVisibilityBatch request entry.
type ChangeMessageVisibilityBatchEntry struct {
	ID                string
	ReceiptHandle     string
	VisibilityTimeout *string
}

// BatchRequestError is a whole-request batch validation failure.
type BatchRequestError struct {
	Code    string
	Message string
}

func (e *BatchRequestError) Error() string {
	return e.Message
}

func parseIndexedBatchFields(values url.Values, entryPrefix string) map[int]map[string]string {
	prefixDot := entryPrefix + "."
	byIdx := make(map[int]map[string]string)
	for key, vals := range values {
		if !strings.HasPrefix(key, prefixDot) {
			continue
		}
		rest := strings.TrimPrefix(key, prefixDot)
		potIdx, field, ok := strings.Cut(rest, ".")
		if !ok || field == "" {
			continue
		}
		idx, err := strconv.Atoi(potIdx)
		if err != nil || idx < 1 {
			continue
		}
		if byIdx[idx] == nil {
			byIdx[idx] = make(map[string]string)
		}
		if len(vals) > 0 {
			byIdx[idx][field] = vals[0]
		}
	}
	return byIdx
}

func sortedBatchIndices(byIdx map[int]map[string]string) []int {
	indices := make([]int, 0, len(byIdx))
	for idx := range byIdx {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	return indices
}

func validateBatchIds(ids []string) *BatchRequestError {
	if len(ids) == 0 {
		return &BatchRequestError{
			Code:    "EmptyBatchRequest",
			Message: "The batch request cannot be empty.",
		}
	}
	if len(ids) > maxBatchEntries {
		return &BatchRequestError{
			Code:    "TooManyEntriesInBatchRequest",
			Message: "Maximum number of entries per request are 10.",
		}
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return &BatchRequestError{
				Code:    "InvalidBatchEntryId",
				Message: "A batch entry id must be non-empty.",
			}
		}
		if _, dup := seen[id]; dup {
			return &BatchRequestError{
				Code:    "BatchEntryIdsNotDistinct",
				Message: "Two or more batch entries have the same Id.",
			}
		}
		seen[id] = struct{}{}
	}
	return nil
}

// ParseSendMessageBatchEntries parses Query/JSON-flattened SendMessageBatch entries.
func ParseSendMessageBatchEntries(values url.Values) ([]SendMessageBatchEntry, *BatchRequestError) {
	byIdx := parseIndexedBatchFields(values, "SendMessageBatchRequestEntry")
	indices := sortedBatchIndices(byIdx)
	ids := make([]string, 0, len(indices))
	for _, idx := range indices {
		ids = append(ids, strings.TrimSpace(byIdx[idx]["Id"]))
	}
	if err := validateBatchIds(ids); err != nil {
		return nil, err
	}

	out := make([]SendMessageBatchEntry, 0, len(indices))
	for _, idx := range indices {
		fields := byIdx[idx]
		entry := SendMessageBatchEntry{
			ID:          strings.TrimSpace(fields["Id"]),
			MessageBody: fields["MessageBody"],
		}
		if raw := strings.TrimSpace(fields["DelaySeconds"]); raw != "" {
			n, convErr := strconv.Atoi(raw)
			if convErr != nil {
				return nil, &BatchRequestError{
					Code:    "InvalidParameterValue",
					Message: "DelaySeconds must be an integer",
				}
			}
			entry.DelaySeconds = n
		}
		out = append(out, entry)
	}
	return out, nil
}

// ParseDeleteMessageBatchEntries parses Query/JSON-flattened DeleteMessageBatch entries.
func ParseDeleteMessageBatchEntries(values url.Values) ([]DeleteMessageBatchEntry, *BatchRequestError) {
	byIdx := parseIndexedBatchFields(values, "DeleteMessageBatchRequestEntry")
	indices := sortedBatchIndices(byIdx)
	ids := make([]string, 0, len(indices))
	for _, idx := range indices {
		ids = append(ids, strings.TrimSpace(byIdx[idx]["Id"]))
	}
	if err := validateBatchIds(ids); err != nil {
		return nil, err
	}

	out := make([]DeleteMessageBatchEntry, 0, len(indices))
	for _, idx := range indices {
		fields := byIdx[idx]
		out = append(out, DeleteMessageBatchEntry{
			ID:            strings.TrimSpace(fields["Id"]),
			ReceiptHandle: strings.TrimSpace(fields["ReceiptHandle"]),
		})
	}
	return out, nil
}

// ParseChangeMessageVisibilityBatchEntries parses Query/JSON-flattened ChangeMessageVisibilityBatch entries.
func ParseChangeMessageVisibilityBatchEntries(values url.Values) ([]ChangeMessageVisibilityBatchEntry, *BatchRequestError) {
	byIdx := parseIndexedBatchFields(values, "ChangeMessageVisibilityBatchRequestEntry")
	indices := sortedBatchIndices(byIdx)
	ids := make([]string, 0, len(indices))
	for _, idx := range indices {
		ids = append(ids, strings.TrimSpace(byIdx[idx]["Id"]))
	}
	if err := validateBatchIds(ids); err != nil {
		return nil, err
	}

	out := make([]ChangeMessageVisibilityBatchEntry, 0, len(indices))
	for _, idx := range indices {
		fields := byIdx[idx]
		entry := ChangeMessageVisibilityBatchEntry{
			ID:            strings.TrimSpace(fields["Id"]),
			ReceiptHandle: strings.TrimSpace(fields["ReceiptHandle"]),
		}
		if raw := strings.TrimSpace(fields["VisibilityTimeout"]); raw != "" {
			entry.VisibilityTimeout = &raw
		}
		out = append(out, entry)
	}
	return out, nil
}

func parseEntryDelaySeconds(delay int) error {
	if delay < 0 || delay > maxDelaySeconds {
		return fmt.Errorf("DelaySeconds must be between 0 and 900")
	}
	return nil
}
