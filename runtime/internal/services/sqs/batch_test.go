package sqs

import (
	"fmt"
	"net/url"
	"testing"
)

func TestParseSendMessageBatchEntries_success(t *testing.T) {
	t.Parallel()

	values := url.Values{}
	values.Set("SendMessageBatchRequestEntry.1.Id", "a")
	values.Set("SendMessageBatchRequestEntry.1.MessageBody", "one")
	values.Set("SendMessageBatchRequestEntry.2.Id", "b")
	values.Set("SendMessageBatchRequestEntry.2.MessageBody", "two")
	values.Set("SendMessageBatchRequestEntry.2.DelaySeconds", "5")

	entries, err := ParseSendMessageBatchEntries(values)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 2 || entries[0].ID != "a" || entries[1].DelaySeconds != 5 {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestParseSendMessageBatchEntries_empty(t *testing.T) {
	t.Parallel()

	_, err := ParseSendMessageBatchEntries(url.Values{})
	if err == nil || err.Code != "EmptyBatchRequest" {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSendMessageBatchEntries_tooMany(t *testing.T) {
	t.Parallel()

	values := url.Values{}
	for i := 1; i <= 11; i++ {
		values.Set(fmt.Sprintf("SendMessageBatchRequestEntry.%d.Id", i), fmt.Sprintf("id%d", i))
		values.Set(fmt.Sprintf("SendMessageBatchRequestEntry.%d.MessageBody", i), "x")
	}
	_, err := ParseSendMessageBatchEntries(values)
	if err == nil || err.Code != "TooManyEntriesInBatchRequest" {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSendMessageBatchEntries_duplicateIds(t *testing.T) {
	t.Parallel()

	values := url.Values{}
	values.Set("SendMessageBatchRequestEntry.1.Id", "dup")
	values.Set("SendMessageBatchRequestEntry.1.MessageBody", "a")
	values.Set("SendMessageBatchRequestEntry.2.Id", "dup")
	values.Set("SendMessageBatchRequestEntry.2.MessageBody", "b")

	_, err := ParseSendMessageBatchEntries(values)
	if err == nil || err.Code != "BatchEntryIdsNotDistinct" {
		t.Fatalf("err = %v", err)
	}
}

func TestParseDeleteMessageBatchEntries_success(t *testing.T) {
	t.Parallel()

	values := url.Values{}
	values.Set("DeleteMessageBatchRequestEntry.1.Id", "d1")
	values.Set("DeleteMessageBatchRequestEntry.1.ReceiptHandle", "handle-1")

	entries, err := ParseDeleteMessageBatchEntries(values)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 || entries[0].ReceiptHandle != "handle-1" {
		t.Fatalf("entries = %+v", entries)
	}
}
