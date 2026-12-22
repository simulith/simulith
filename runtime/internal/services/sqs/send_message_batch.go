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

func (h *Handler) sendMessageBatch(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) {
	queueURL := values.Get("QueueUrl")
	queueName, err := ParseQueueNameFromURL(queueURL)
	if err != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InvalidParameterValue", err.Error()))
		return
	}

	entries, batchErr := ParseSendMessageBatchEntries(values)
	if batchErr != nil {
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(batchErr.Code, batchErr.Message))
		return
	}

	ctx := context.Background()
	queue, err := state.ActiveQueue(ctx, h.Store, queueName)
	if err != nil {
		if errors.Is(err, state.ErrQueueNotFound) {
			queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault(sqsFaultQueueDoesNotExist,
				"The specified queue does not exist."))
			return
		}
		queryresp.WriteError(w, op.APIVersion, queryresp.SenderFault("InternalError", "failed to load queue metadata"))
		return
	}
	fifo := QueueIsFIFO(queue)
	contentBasedDedup := ContentBasedDeduplicationEnabled(queue)

	byIdx := parseIndexedBatchFields(values, "SendMessageBatchRequestEntry")
	indices := sortedBatchIndices(byIdx)
	var successful []queryresp.SendMessageBatchResultEntry
	var failed []queryresp.BatchResultErrorEntry

	for i, entry := range entries {
		fields := byIdx[indices[i]]
		groupID, dedupID, err := ValidateSendBatchEntryForQueue(fifo, contentBasedDedup, fields)
		if err != nil {
			code := "InvalidParameterValue"
			var missing *MissingParameterError
			if errors.As(err, &missing) {
				code = "MissingParameter"
			}
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: code, SenderFault: true, Message: err.Error(),
			})
			continue
		}
		if err := ValidateFIFOPerMessageDelay(fifo, entry.DelaySeconds); err != nil {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InvalidParameterValue", SenderFault: true, Message: err.Error(),
			})
			continue
		}
		if err := parseEntryDelaySeconds(entry.DelaySeconds); err != nil {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InvalidParameterValue", SenderFault: true, Message: err.Error(),
			})
			continue
		}
		if err := ValidateMessageBody(entry.MessageBody); err != nil {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InvalidParameterValue", SenderFault: true, Message: err.Error(),
			})
			continue
		}

		messageID, err := NewMessageID()
		if err != nil {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InternalError", SenderFault: false, Message: "failed to generate message id",
			})
			continue
		}
		md5Body := MD5OfBody(entry.MessageBody)
		stored := state.StoredMessage{
			MessageID:    messageID,
			QueueName:    queueName,
			Body:         entry.MessageBody,
			MD5Body:      md5Body,
			DelaySeconds: entry.DelaySeconds,
			VisibleAfter: VisibleAfterUTC(entry.DelaySeconds),
		}

		var sequenceNumber string
		if fifo {
			stored.MessageGroupID = groupID
			messageID, sequenceNumber, _, err = h.Store.PutFIFOMessage(ctx, stored, dedupID)
		} else {
			err = h.Store.PutMessage(ctx, stored)
		}
		if err != nil {
			failed = append(failed, queryresp.BatchResultErrorEntry{
				ID: entry.ID, Code: "InternalError", SenderFault: false, Message: "failed to store message",
			})
			continue
		}
		successful = append(successful, queryresp.SendMessageBatchResultEntry{
			ID: entry.ID, MessageID: messageID, MD5OfMessageBody: md5Body, SequenceNumber: sequenceNumber,
		})
	}

	queryresp.WriteSendMessageBatch(w, successful, failed)
}
