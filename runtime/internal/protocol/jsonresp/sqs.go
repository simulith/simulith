package jsonresp

import (
	"encoding/json"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
)

// WriteCreateQueue writes a CreateQueue AWS JSON 1.0 success response.
func WriteCreateQueue(w http.ResponseWriter, protocol contracts.JSONProtocol, queueURL string) {
	writeJSON(w, protocol, map[string]string{"QueueUrl": queueURL})
}

// WriteGetQueueUrl writes a GetQueueUrl AWS JSON 1.0 success response.
func WriteGetQueueUrl(w http.ResponseWriter, protocol contracts.JSONProtocol, queueURL string) {
	writeJSON(w, protocol, map[string]string{"QueueUrl": queueURL})
}

// WriteSendMessage writes a SendMessage AWS JSON 1.0 success response.
func WriteSendMessage(w http.ResponseWriter, protocol contracts.JSONProtocol, messageID, md5Body, sequenceNumber string) {
	out := map[string]string{
		"MessageId":        messageID,
		"MD5OfMessageBody": md5Body,
	}
	if sequenceNumber != "" {
		out["SequenceNumber"] = sequenceNumber
	}
	writeJSON(w, protocol, out)
}

// WriteReceiveMessage writes a ReceiveMessage AWS JSON 1.0 success response.
func WriteReceiveMessage(w http.ResponseWriter, protocol contracts.JSONProtocol, messages []queryresp.ReceivedMessagePayload) {
	writeJSON(w, protocol, map[string]any{"Messages": receiveMessageJSON(messages)})
}

// WriteGetQueueAttributes writes a GetQueueAttributes AWS JSON 1.0 success response.
func WriteGetQueueAttributes(w http.ResponseWriter, protocol contracts.JSONProtocol, attributes map[string]string) {
	if attributes == nil {
		attributes = map[string]string{}
	}
	writeJSON(w, protocol, map[string]any{"Attributes": attributes})
}

// WriteListDeadLetterSourceQueues writes a ListDeadLetterSourceQueues AWS JSON 1.0 success response.
func WriteListDeadLetterSourceQueues(w http.ResponseWriter, protocol contracts.JSONProtocol, queueURLs []string, nextToken string) {
	// Smithy member name is queueUrls (unlike ListQueues which uses QueueUrls).
	payload := map[string]any{"queueUrls": queueURLs}
	if nextToken != "" {
		payload["NextToken"] = nextToken
	}
	writeJSON(w, protocol, payload)
}

// WriteStartMessageMoveTask writes a StartMessageMoveTask AWS JSON 1.0 success response.
func WriteStartMessageMoveTask(w http.ResponseWriter, protocol contracts.JSONProtocol, taskHandle string) {
	writeJSON(w, protocol, map[string]string{"TaskHandle": taskHandle})
}

// WriteListQueues writes a ListQueues AWS JSON 1.0 success response.
func WriteListQueues(w http.ResponseWriter, protocol contracts.JSONProtocol, queueURLs []string, nextToken string) {
	payload := map[string]any{"QueueUrls": queueURLs}
	if nextToken != "" {
		payload["NextToken"] = nextToken
	}
	writeJSON(w, protocol, payload)
}

// WriteDeleteMessage writes a DeleteMessage AWS JSON 1.0 success response.
func WriteDeleteMessage(w http.ResponseWriter, protocol contracts.JSONProtocol) {
	writeJSON(w, protocol, map[string]any{})
}

// WriteSetQueueAttributes writes a SetQueueAttributes AWS JSON 1.0 success response.
func WriteSetQueueAttributes(w http.ResponseWriter, protocol contracts.JSONProtocol) {
	writeJSON(w, protocol, map[string]any{})
}

// WritePurgeQueue writes a PurgeQueue AWS JSON 1.0 success response.
func WritePurgeQueue(w http.ResponseWriter, protocol contracts.JSONProtocol) {
	writeJSON(w, protocol, map[string]any{})
}

// WriteTagQueue writes a TagQueue AWS JSON 1.0 success response.
func WriteTagQueue(w http.ResponseWriter, protocol contracts.JSONProtocol) {
	writeJSON(w, protocol, map[string]any{})
}

// WriteUntagQueue writes an UntagQueue AWS JSON 1.0 success response.
func WriteUntagQueue(w http.ResponseWriter, protocol contracts.JSONProtocol) {
	writeJSON(w, protocol, map[string]any{})
}

// WriteListQueueTags writes a ListQueueTags AWS JSON 1.0 success response.
func WriteListQueueTags(w http.ResponseWriter, protocol contracts.JSONProtocol, tags map[string]string) {
	if tags == nil {
		tags = map[string]string{}
	}
	writeJSON(w, protocol, map[string]any{"Tags": tags})
}

// WriteChangeMessageVisibility writes a ChangeMessageVisibility AWS JSON 1.0 success response.
func WriteChangeMessageVisibility(w http.ResponseWriter, protocol contracts.JSONProtocol) {
	writeJSON(w, protocol, map[string]any{})
}

// WriteChangeMessageVisibilityBatch writes a ChangeMessageVisibilityBatch AWS JSON 1.0 success response.
func WriteChangeMessageVisibilityBatch(w http.ResponseWriter, protocol contracts.JSONProtocol, successful []queryresp.ChangeMessageVisibilityBatchResultEntry, failed []queryresp.BatchResultErrorEntry) {
	writeJSON(w, protocol, map[string]any{
		"Successful": batchSuccessChangeVisibilityJSON(successful),
		"Failed":     batchFailedJSON(failed),
	})
}

func batchSuccessChangeVisibilityJSON(entries []queryresp.ChangeMessageVisibilityBatchResultEntry) []map[string]string {
	out := make([]map[string]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]string{"Id": e.ID})
	}
	return out
}

// WriteDeleteQueue writes a DeleteQueue AWS JSON 1.0 success response.
func WriteDeleteQueue(w http.ResponseWriter, protocol contracts.JSONProtocol) {
	writeJSON(w, protocol, map[string]any{})
}

// WriteSendMessageBatch writes a SendMessageBatch AWS JSON 1.0 success response.
func WriteSendMessageBatch(w http.ResponseWriter, protocol contracts.JSONProtocol, successful []queryresp.SendMessageBatchResultEntry, failed []queryresp.BatchResultErrorEntry) {
	writeJSON(w, protocol, map[string]any{
		"Successful": batchSuccessSendJSON(successful),
		"Failed":     batchFailedJSON(failed),
	})
}

// WriteDeleteMessageBatch writes a DeleteMessageBatch AWS JSON 1.0 success response.
func WriteDeleteMessageBatch(w http.ResponseWriter, protocol contracts.JSONProtocol, successful []queryresp.DeleteMessageBatchResultEntry, failed []queryresp.BatchResultErrorEntry) {
	writeJSON(w, protocol, map[string]any{
		"Successful": batchSuccessDeleteJSON(successful),
		"Failed":     batchFailedJSON(failed),
	})
}

func batchSuccessSendJSON(entries []queryresp.SendMessageBatchResultEntry) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		row := map[string]any{
			"Id":               e.ID,
			"MessageId":        e.MessageID,
			"MD5OfMessageBody": e.MD5OfMessageBody,
		}
		if e.SequenceNumber != "" {
			row["SequenceNumber"] = e.SequenceNumber
		}
		out = append(out, row)
	}
	return out
}

func batchSuccessDeleteJSON(entries []queryresp.DeleteMessageBatchResultEntry) []map[string]string {
	out := make([]map[string]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]string{"Id": e.ID})
	}
	return out
}

func batchFailedJSON(entries []queryresp.BatchResultErrorEntry) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		item := map[string]any{
			"Id":          e.ID,
			"Code":        e.Code,
			"SenderFault": e.SenderFault,
		}
		if e.Message != "" {
			item["Message"] = e.Message
		}
		out = append(out, item)
	}
	return out
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
