package queryresp

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
)

const sqsXMLNS = "http://queue.amazonaws.com/doc/2012-11-05/"

// Fault is an AWS Query protocol error response.
type Fault struct {
	Code    string
	Message string
	Type    string
	Status  int
}

// SenderFault builds a Sender-type query fault.
func SenderFault(code, message string) Fault {
	return Fault{Code: code, Message: message, Type: "Sender", Status: http.StatusBadRequest}
}

// ReceiptHandleInvalidFault builds a ReceiptHandleIsInvalid query fault (404).
func ReceiptHandleInvalidFault(message string) Fault {
	return Fault{Code: "ReceiptHandleIsInvalid", Message: message, Type: "Sender", Status: http.StatusNotFound}
}

// WriteError serializes fault as an AWS Query XML error response.
func WriteError(w http.ResponseWriter, apiVersion string, fault Fault) {
	if fault.Status == 0 {
		fault.Status = http.StatusBadRequest
	}
	if fault.Type == "" {
		fault.Type = "Sender"
	}
	if apiVersion == "" {
		apiVersion = "2012-11-05"
	}
	xmlNS := fmt.Sprintf("http://queue.amazonaws.com/doc/%s/", apiVersion)
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ErrorResponse xmlns="%s">`+"\n"+
		`  <Error>`+"\n"+
		`    <Type>%s</Type>`+"\n"+
		`    <Code>%s</Code>`+"\n"+
		`    <Message>%s</Message>`+"\n"+
		`  </Error>`+"\n"+
		`  <RequestId>%s</RequestId>`+"\n"+
		`</ErrorResponse>`+"\n",
		xmlNS, escapeXML(fault.Type), escapeXML(fault.Code), escapeXML(fault.Message), newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

// NamedValue is an XML name/value pair for system attributes.
type NamedValue struct {
	Name  string
	Value string
}

// MessageAttributePayload is a message attribute for ReceiveMessage XML.
type MessageAttributePayload struct {
	Name     string
	Value    string
	DataType string
}

// ReceivedMessagePayload is one message in a ReceiveMessage response.
type ReceivedMessagePayload struct {
	MessageID     string
	ReceiptHandle string
	MD5OfBody     string
	Body          string
	SystemAttrs   []NamedValue
	MsgAttrs      []MessageAttributePayload
}

// WriteReceiveMessage writes a ReceiveMessage XML success response.
func WriteReceiveMessage(w http.ResponseWriter, messages []ReceivedMessagePayload) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<ReceiveMessageResponse xmlns="%s">`+"\n", sqsXMLNS))
	b.WriteString("  <ReceiveMessageResult>\n")
	for _, msg := range messages {
		writeMessageXML(&b, msg)
	}
	b.WriteString("  </ReceiveMessageResult>\n")
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString("</ReceiveMessageResponse>\n")

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

func writeMessageXML(b *strings.Builder, msg ReceivedMessagePayload) {
	b.WriteString("    <Message>\n")
	b.WriteString(fmt.Sprintf("      <MessageId>%s</MessageId>\n", escapeXML(msg.MessageID)))
	b.WriteString(fmt.Sprintf("      <ReceiptHandle>%s</ReceiptHandle>\n", escapeXML(msg.ReceiptHandle)))
	b.WriteString(fmt.Sprintf("      <MD5OfBody>%s</MD5OfBody>\n", escapeXML(msg.MD5OfBody)))
	b.WriteString(fmt.Sprintf("      <Body>%s</Body>\n", escapeXML(msg.Body)))
	for _, attr := range msg.SystemAttrs {
		b.WriteString("      <Attribute>\n")
		b.WriteString(fmt.Sprintf("        <Name>%s</Name>\n", escapeXML(attr.Name)))
		b.WriteString(fmt.Sprintf("        <Value>%s</Value>\n", escapeXML(attr.Value)))
		b.WriteString("      </Attribute>\n")
	}
	for _, attr := range msg.MsgAttrs {
		b.WriteString("      <MessageAttribute>\n")
		b.WriteString(fmt.Sprintf("        <Name>%s</Name>\n", escapeXML(attr.Name)))
		dt := attr.DataType
		if dt == "" {
			dt = "String"
		}
		b.WriteString(fmt.Sprintf("        <Value StringValue=\"%s\" DataType=\"%s\"/>\n", escapeXML(attr.Value), escapeXML(dt)))
		b.WriteString("      </MessageAttribute>\n")
	}
	b.WriteString("    </Message>\n")
}

// WriteSendMessage writes a SendMessage XML success response.
func WriteSendMessage(w http.ResponseWriter, messageID, md5Body, sequenceNumber string) {
	seqXML := ""
	if sequenceNumber != "" {
		seqXML = fmt.Sprintf("    <SequenceNumber>%s</SequenceNumber>\n", escapeXML(sequenceNumber))
	}
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<SendMessageResponse xmlns="%s">`+"\n"+
		`  <SendMessageResult>`+"\n"+
		`    <MessageId>%s</MessageId>`+"\n"+
		`    <MD5OfMessageBody>%s</MD5OfMessageBody>`+"\n"+
		`%s`+
		`  </SendMessageResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</SendMessageResponse>`+"\n",
		sqsXMLNS, escapeXML(messageID), escapeXML(md5Body), seqXML, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteListDeadLetterSourceQueues writes a ListDeadLetterSourceQueues XML success response.
func WriteListDeadLetterSourceQueues(w http.ResponseWriter, queueURLs []string, nextToken string) {
	var urlsXML strings.Builder
	for _, u := range queueURLs {
		urlsXML.WriteString("    <QueueUrl>")
		urlsXML.WriteString(escapeXML(u))
		urlsXML.WriteString("</QueueUrl>\n")
	}
	nextXML := ""
	if nextToken != "" {
		nextXML = "    <NextToken>" + escapeXML(nextToken) + "</NextToken>\n"
	}
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ListDeadLetterSourceQueuesResponse xmlns="%s">`+"\n"+
		`  <ListDeadLetterSourceQueuesResult>`+"\n"+
		`%s%s`+
		`  </ListDeadLetterSourceQueuesResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</ListDeadLetterSourceQueuesResponse>`+"\n",
		sqsXMLNS, urlsXML.String(), nextXML, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteStartMessageMoveTask writes a StartMessageMoveTask XML success response.
func WriteStartMessageMoveTask(w http.ResponseWriter, taskHandle string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<StartMessageMoveTaskResponse xmlns="%s">`+"\n"+
		`  <StartMessageMoveTaskResult>`+"\n"+
		`    <TaskHandle>%s</TaskHandle>`+"\n"+
		`  </StartMessageMoveTaskResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</StartMessageMoveTaskResponse>`+"\n",
		sqsXMLNS, escapeXML(taskHandle), newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteListQueues writes a ListQueues XML success response.
func WriteListQueues(w http.ResponseWriter, queueURLs []string, nextToken string) {
	var urlsXML strings.Builder
	for _, u := range queueURLs {
		urlsXML.WriteString("    <QueueUrl>")
		urlsXML.WriteString(escapeXML(u))
		urlsXML.WriteString("</QueueUrl>\n")
	}
	nextXML := ""
	if nextToken != "" {
		nextXML = "    <NextToken>" + escapeXML(nextToken) + "</NextToken>\n"
	}
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ListQueuesResponse xmlns="%s">`+"\n"+
		`  <ListQueuesResult>`+"\n"+
		`%s%s`+
		`  </ListQueuesResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</ListQueuesResponse>`+"\n",
		sqsXMLNS, urlsXML.String(), nextXML, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteGetQueueUrl writes a GetQueueUrl XML success response.
func WriteGetQueueUrl(w http.ResponseWriter, queueURL string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<GetQueueUrlResponse xmlns="%s">`+"\n"+
		`  <GetQueueUrlResult>`+"\n"+
		`    <QueueUrl>%s</QueueUrl>`+"\n"+
		`  </GetQueueUrlResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</GetQueueUrlResponse>`+"\n",
		sqsXMLNS, escapeXML(queueURL), newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteCreateQueue writes a CreateQueue XML success response.
func WriteCreateQueue(w http.ResponseWriter, queueURL string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<CreateQueueResponse xmlns="%s">`+"\n"+
		`  <CreateQueueResult>`+"\n"+
		`    <QueueUrl>%s</QueueUrl>`+"\n"+
		`  </CreateQueueResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</CreateQueueResponse>`+"\n",
		sqsXMLNS, escapeXML(queueURL), newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// QueueAttributeEntry is one key/value in GetQueueAttributes.
type QueueAttributeEntry struct {
	Name  string
	Value string
}

// WriteGetQueueAttributes writes a GetQueueAttributes XML success response.
func WriteGetQueueAttributes(w http.ResponseWriter, attrs []QueueAttributeEntry) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<GetQueueAttributesResponse xmlns="%s">`+"\n", sqsXMLNS))
	b.WriteString("  <GetQueueAttributesResult>\n")
	for _, attr := range attrs {
		b.WriteString("    <Attribute>\n")
		b.WriteString(fmt.Sprintf("      <Name>%s</Name>\n", escapeXML(attr.Name)))
		b.WriteString(fmt.Sprintf("      <Value>%s</Value>\n", escapeXML(attr.Value)))
		b.WriteString("    </Attribute>\n")
	}
	b.WriteString("  </GetQueueAttributesResult>\n")
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString("</GetQueueAttributesResponse>\n")

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// WriteSetQueueAttributes writes a SetQueueAttributes XML success response (Unit output).
func WriteSetQueueAttributes(w http.ResponseWriter) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<SetQueueAttributesResponse xmlns="%s">`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</SetQueueAttributesResponse>`+"\n",
		sqsXMLNS, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// TagEntry is one key/value tag on an SQS queue.
type TagEntry struct {
	Key   string
	Value string
}

// WriteTagQueue writes a TagQueue XML success response (Unit output).
func WriteTagQueue(w http.ResponseWriter) {
	writeSQSEmptyUnitResponse(w, "TagQueue")
}

// WriteUntagQueue writes an UntagQueue XML success response (Unit output).
func WriteUntagQueue(w http.ResponseWriter) {
	writeSQSEmptyUnitResponse(w, "UntagQueue")
}

func writeSQSEmptyUnitResponse(w http.ResponseWriter, action string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<%sResponse xmlns="%s">`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</%sResponse>`+"\n",
		action, sqsXMLNS, newRequestID(), action)

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteListQueueTags writes a ListQueueTags XML success response.
func WriteListQueueTags(w http.ResponseWriter, tags []TagEntry) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<ListQueueTagsResponse xmlns="%s">`+"\n", sqsXMLNS))
	b.WriteString("  <ListQueueTagsResult>\n")
	for _, tag := range tags {
		b.WriteString("    <Tag>\n")
		b.WriteString(fmt.Sprintf("      <Key>%s</Key>\n", escapeXML(tag.Key)))
		b.WriteString(fmt.Sprintf("      <Value>%s</Value>\n", escapeXML(tag.Value)))
		b.WriteString("    </Tag>\n")
	}
	b.WriteString("  </ListQueueTagsResult>\n")
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString("</ListQueueTagsResponse>\n")

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// WritePurgeQueue writes a PurgeQueue XML success response (Unit output).
func WritePurgeQueue(w http.ResponseWriter) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<PurgeQueueResponse xmlns="%s">`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</PurgeQueueResponse>`+"\n",
		sqsXMLNS, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteDeleteQueue writes a DeleteQueue XML success response (Unit output).
func WriteDeleteQueue(w http.ResponseWriter) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<DeleteQueueResponse xmlns="%s">`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</DeleteQueueResponse>`+"\n",
		sqsXMLNS, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// SendMessageBatchResultEntry is one successful SendMessageBatch entry.
type SendMessageBatchResultEntry struct {
	ID               string
	MessageID        string
	MD5OfMessageBody string
	SequenceNumber   string
}

// DeleteMessageBatchResultEntry is one successful DeleteMessageBatch entry.
type DeleteMessageBatchResultEntry struct {
	ID string
}

// ChangeMessageVisibilityBatchResultEntry is one successful ChangeMessageVisibilityBatch entry.
type ChangeMessageVisibilityBatchResultEntry struct {
	ID string
}

// BatchResultErrorEntry is one failed batch entry.
type BatchResultErrorEntry struct {
	ID          string
	Code        string
	SenderFault bool
	Message     string
}

// WriteSendMessageBatch writes a SendMessageBatch XML success response.
func WriteSendMessageBatch(w http.ResponseWriter, successful []SendMessageBatchResultEntry, failed []BatchResultErrorEntry) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<SendMessageBatchResponse xmlns="%s">`+"\n", sqsXMLNS))
	b.WriteString("  <SendMessageBatchResult>\n")
	for _, e := range successful {
		b.WriteString("    <SendMessageBatchResultEntry>\n")
		b.WriteString(fmt.Sprintf("      <Id>%s</Id>\n", escapeXML(e.ID)))
		b.WriteString(fmt.Sprintf("      <MessageId>%s</MessageId>\n", escapeXML(e.MessageID)))
		b.WriteString(fmt.Sprintf("      <MD5OfMessageBody>%s</MD5OfMessageBody>\n", escapeXML(e.MD5OfMessageBody)))
		if e.SequenceNumber != "" {
			b.WriteString(fmt.Sprintf("      <SequenceNumber>%s</SequenceNumber>\n", escapeXML(e.SequenceNumber)))
		}
		b.WriteString("    </SendMessageBatchResultEntry>\n")
	}
	for _, e := range failed {
		writeBatchErrorEntryXML(&b, e)
	}
	b.WriteString("  </SendMessageBatchResult>\n")
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString("</SendMessageBatchResponse>\n")

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// WriteChangeMessageVisibility writes a ChangeMessageVisibility XML success response (Unit output).
func WriteChangeMessageVisibility(w http.ResponseWriter) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ChangeMessageVisibilityResponse xmlns="%s">`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</ChangeMessageVisibilityResponse>`+"\n",
		sqsXMLNS, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

// WriteChangeMessageVisibilityBatch writes a ChangeMessageVisibilityBatch XML success response.
func WriteChangeMessageVisibilityBatch(w http.ResponseWriter, successful []ChangeMessageVisibilityBatchResultEntry, failed []BatchResultErrorEntry) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<ChangeMessageVisibilityBatchResponse xmlns="%s">`+"\n", sqsXMLNS))
	b.WriteString("  <ChangeMessageVisibilityBatchResult>\n")
	for _, e := range successful {
		b.WriteString("    <ChangeMessageVisibilityBatchResultEntry>\n")
		b.WriteString(fmt.Sprintf("      <Id>%s</Id>\n", escapeXML(e.ID)))
		b.WriteString("    </ChangeMessageVisibilityBatchResultEntry>\n")
	}
	for _, e := range failed {
		writeBatchErrorEntryXML(&b, e)
	}
	b.WriteString("  </ChangeMessageVisibilityBatchResult>\n")
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString("</ChangeMessageVisibilityBatchResponse>\n")

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// WriteDeleteMessageBatch writes a DeleteMessageBatch XML success response.
func WriteDeleteMessageBatch(w http.ResponseWriter, successful []DeleteMessageBatchResultEntry, failed []BatchResultErrorEntry) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<DeleteMessageBatchResponse xmlns="%s">`+"\n", sqsXMLNS))
	b.WriteString("  <DeleteMessageBatchResult>\n")
	for _, e := range successful {
		b.WriteString("    <DeleteMessageBatchResultEntry>\n")
		b.WriteString(fmt.Sprintf("      <Id>%s</Id>\n", escapeXML(e.ID)))
		b.WriteString("    </DeleteMessageBatchResultEntry>\n")
	}
	for _, e := range failed {
		writeBatchErrorEntryXML(&b, e)
	}
	b.WriteString("  </DeleteMessageBatchResult>\n")
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString("</DeleteMessageBatchResponse>\n")

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

func writeBatchErrorEntryXML(b *strings.Builder, e BatchResultErrorEntry) {
	b.WriteString("    <BatchResultErrorEntry>\n")
	b.WriteString(fmt.Sprintf("      <Id>%s</Id>\n", escapeXML(e.ID)))
	b.WriteString(fmt.Sprintf("      <Code>%s</Code>\n", escapeXML(e.Code)))
	if e.SenderFault {
		b.WriteString("      <SenderFault>true</SenderFault>\n")
	} else {
		b.WriteString("      <SenderFault>false</SenderFault>\n")
	}
	if e.Message != "" {
		b.WriteString(fmt.Sprintf("      <Message>%s</Message>\n", escapeXML(e.Message)))
	}
	b.WriteString("    </BatchResultErrorEntry>\n")
}

// WriteDeleteMessage writes a DeleteMessage XML success response (Unit output).
func WriteDeleteMessage(w http.ResponseWriter) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<DeleteMessageResponse xmlns="%s">`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</DeleteMessageResponse>`+"\n",
		sqsXMLNS, newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func newRequestID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "simulith-request-id"
	}
	return hex.EncodeToString(b)
}

func escapeXML(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			out = append(out, "&amp;"...)
		case '<':
			out = append(out, "&lt;"...)
		case '>':
			out = append(out, "&gt;"...)
		case '"':
			out = append(out, "&quot;"...)
		case '\'':
			out = append(out, "&apos;"...)
		default:
			out = append(out, s[i])
		}
	}
	return string(out)
}
