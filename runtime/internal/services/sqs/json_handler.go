package sqs

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/protocol/jsonresp"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
)

const sqsJSONServiceNS = "com.amazonaws.sqs"

// ServeJSONOperation handles SQS operations over AWS JSON 1.0 (modern SDK default).
func (h *Handler) ServeJSONOperation(w http.ResponseWriter, r *http.Request, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "CreateQueue", "SendMessage", "SendMessageBatch", "ReceiveMessage", "DeleteMessage", "DeleteMessageBatch", "ChangeMessageVisibility", "ChangeMessageVisibilityBatch", "DeleteQueue", "PurgeQueue", "SetQueueAttributes", "GetQueueAttributes", "GetQueueUrl", "ListQueues", "ListDeadLetterSourceQueues", "StartMessageMoveTask", "TagQueue", "UntagQueue", "ListQueueTags":
	default:
		return false
	}

	values, err := flatJSONToValues(body, op.Name)
	if err != nil {
		writeSQSError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return true
	}

	qop := contracts.QueryOperation{
		Name:           op.Name,
		APIVersion:     contracts.SQSAPIVersion,
		EndpointPrefix: "sqs",
	}

	rec := httptest.NewRecorder()
	switch op.Name {
	case "CreateQueue":
		h.createQueue(rec, r, qop, values)
	case "SendMessage":
		h.sendMessage(rec, r, qop, values)
	case "SendMessageBatch":
		h.sendMessageBatch(rec, r, qop, values)
	case "ReceiveMessage":
		h.receiveMessage(rec, r, qop, values)
	case "DeleteMessage":
		h.deleteMessage(rec, r, qop, values)
	case "DeleteMessageBatch":
		h.deleteMessageBatch(rec, r, qop, values)
	case "ChangeMessageVisibility":
		h.changeMessageVisibility(rec, r, qop, values)
	case "ChangeMessageVisibilityBatch":
		h.changeMessageVisibilityBatch(rec, r, qop, values)
	case "GetQueueAttributes":
		h.getQueueAttributes(rec, r, qop, values)
	case "GetQueueUrl":
		h.getQueueUrl(rec, r, qop, values)
	case "ListQueues":
		h.listQueues(rec, r, qop, values)
	case "DeleteQueue":
		h.deleteQueue(rec, r, qop, values)
	case "PurgeQueue":
		h.purgeQueue(rec, r, qop, values)
	case "SetQueueAttributes":
		h.setQueueAttributes(rec, r, qop, values)
	case "ListDeadLetterSourceQueues":
		h.listDeadLetterSourceQueues(rec, r, qop, values)
	case "StartMessageMoveTask":
		h.startMessageMoveTask(rec, r, qop, values)
	case "TagQueue":
		h.tagQueue(rec, r, qop, values)
	case "UntagQueue":
		h.untagQueue(rec, r, qop, values)
	case "ListQueueTags":
		h.listQueueTags(rec, r, qop, values)
	}

	translateQueryToJSON(w, op, rec)
	return true
}

func flatJSONToValues(body []byte, opName string) (url.Values, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	values := url.Values{}
	for k, v := range raw {
		if k == "Entries" && (opName == "SendMessageBatch" || opName == "DeleteMessageBatch" || opName == "ChangeMessageVisibilityBatch") {
			if err := flattenBatchEntries(values, v, opName); err != nil {
				return nil, err
			}
			continue
		}
		if k == "Tags" && (opName == "TagQueue" || opName == "ListQueueTags") {
			var probe []json.RawMessage
			if json.Unmarshal(v, &probe) == nil {
				if err := flattenTagEntries(values, v); err != nil {
					return nil, err
				}
				continue
			}
		}
		if k == "TagKeys" && opName == "UntagQueue" {
			if err := flattenTagKeys(values, v); err != nil {
				return nil, err
			}
			continue
		}
		if err := flattenJSONField(values, k, v); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func jsonArrayFieldPrefix(k string) string {
	switch k {
	case "AttributeNames":
		return "AttributeName"
	case "MessageSystemAttributeNames":
		return "MessageSystemAttributeName"
	case "MessageAttributeNames":
		return "MessageAttributeName"
	default:
		return k
	}
}

func flattenJSONField(values url.Values, k string, v json.RawMessage) error {
	var s string
	if err := json.Unmarshal(v, &s); err == nil {
		values.Set(k, s)
		return nil
	}
	var arr []string
	if err := json.Unmarshal(v, &arr); err == nil {
		prefix := jsonArrayFieldPrefix(k)
		for i, item := range arr {
			values.Set(fmt.Sprintf("%s.%d", prefix, i+1), item)
		}
		return nil
	}
	var attrMap map[string]string
	if err := json.Unmarshal(v, &attrMap); err == nil && k == "Attributes" {
		i := 1
		for name, val := range attrMap {
			values.Set(fmt.Sprintf("Attribute.%d.Name", i), name)
			values.Set(fmt.Sprintf("Attribute.%d.Value", i), val)
			i++
		}
		return nil
	}
	if k == "MessageAttributes" {
		return flattenJSONMessageAttributes(values, v)
	}
	if err := json.Unmarshal(v, &attrMap); err == nil && k == "Tags" {
		i := 1
		for name, val := range attrMap {
			values.Set(fmt.Sprintf("Tag.%d.Key", i), name)
			values.Set(fmt.Sprintf("Tag.%d.Value", i), val)
			i++
		}
		return nil
	}
	var num json.Number
	if err := json.Unmarshal(v, &num); err == nil {
		values.Set(k, num.String())
		return nil
	}
	return nil
}

func flattenBatchEntries(values url.Values, raw json.RawMessage, opName string) error {
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return err
	}
	prefix := "SendMessageBatchRequestEntry"
	if opName == "DeleteMessageBatch" {
		prefix = "DeleteMessageBatchRequestEntry"
	}
	if opName == "ChangeMessageVisibilityBatch" {
		prefix = "ChangeMessageVisibilityBatchRequestEntry"
	}
	for i, entry := range entries {
		idx := i + 1
		for field, fieldRaw := range entry {
			var s string
			if err := json.Unmarshal(fieldRaw, &s); err == nil {
				values.Set(fmt.Sprintf("%s.%d.%s", prefix, idx, field), s)
				continue
			}
			var num json.Number
			if err := json.Unmarshal(fieldRaw, &num); err == nil {
				values.Set(fmt.Sprintf("%s.%d.%s", prefix, idx, field), num.String())
			}
		}
	}
	return nil
}

func flattenTagEntries(values url.Values, raw json.RawMessage) error {
	var entries []struct {
		Key   string `json:"Key"`
		Value string `json:"Value"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return err
	}
	for i, entry := range entries {
		idx := i + 1
		values.Set(fmt.Sprintf("Tag.%d.Key", idx), entry.Key)
		values.Set(fmt.Sprintf("Tag.%d.Value", idx), entry.Value)
	}
	return nil
}

func flattenJSONMessageAttributes(values url.Values, raw json.RawMessage) error {
	var attrs map[string]json.RawMessage
	if err := json.Unmarshal(raw, &attrs); err != nil {
		return err
	}
	i := 1
	for name, blob := range attrs {
		var entry struct {
			StringValue string `json:"StringValue"`
			BinaryValue string `json:"BinaryValue"`
			DataType    string `json:"DataType"`
		}
		if err := json.Unmarshal(blob, &entry); err != nil {
			continue
		}
		val := entry.StringValue
		if val == "" {
			val = entry.BinaryValue
		}
		typ := entry.DataType
		if typ == "" {
			typ = "String"
		}
		values.Set(fmt.Sprintf("MessageAttribute.%d.Name", i), name)
		values.Set(fmt.Sprintf("MessageAttribute.%d.Value", i), val)
		values.Set(fmt.Sprintf("MessageAttribute.%d.Type", i), typ)
		i++
	}
	return nil
}

func flattenTagKeys(values url.Values, raw json.RawMessage) error {
	var keys []string
	if err := json.Unmarshal(raw, &keys); err != nil {
		return err
	}
	for i, key := range keys {
		values.Set(fmt.Sprintf("TagKey.%d", i+1), key)
	}
	return nil
}

func translateQueryToJSON(w http.ResponseWriter, op contracts.Operation, rec *httptest.ResponseRecorder) {
	if rec.Code != http.StatusOK {
		code, msg := parseQueryError(rec.Body.String())
		if code == "" {
			code = awserrors.ShapeValidationException
		}
		shape := sqsQueryCodeToJSONShape(code)
		extra := map[string]any{"Code": code}
		fault := awserrors.ServiceFault(shape, msg, rec.Code, extra)
		if strings.HasPrefix(code, "AWS.") {
			fault.HeaderShapeName = code
		}
		writeSQSError(w, op.Protocol, fault)
		return
	}

	switch op.Name {
	case "CreateQueue", "GetQueueUrl":
		queueURL := parseXMLTag(rec.Body.String(), "QueueUrl")
		if op.Name == "CreateQueue" {
			jsonresp.WriteCreateQueue(w, op.Protocol, queueURL)
		} else {
			jsonresp.WriteGetQueueUrl(w, op.Protocol, queueURL)
		}
	case "SendMessage":
		body := rec.Body.String()
		jsonresp.WriteSendMessage(w, op.Protocol,
			parseXMLTag(body, "MessageId"),
			parseXMLTag(body, "MD5OfMessageBody"),
			parseXMLTag(body, "SequenceNumber"),
		)
	case "SendMessageBatch":
		ok, fail := parseSendMessageBatchResult(rec.Body.String())
		jsonresp.WriteSendMessageBatch(w, op.Protocol, ok, fail)
	case "ReceiveMessage":
		jsonresp.WriteReceiveMessage(w, op.Protocol, parseReceiveMessages(rec.Body.String()))
	case "DeleteMessage":
		jsonresp.WriteDeleteMessage(w, op.Protocol)
	case "DeleteMessageBatch":
		ok, fail := parseDeleteMessageBatchResult(rec.Body.String())
		jsonresp.WriteDeleteMessageBatch(w, op.Protocol, ok, fail)
	case "ChangeMessageVisibility":
		jsonresp.WriteChangeMessageVisibility(w, op.Protocol)
	case "ChangeMessageVisibilityBatch":
		ok, fail := parseChangeMessageVisibilityBatchResult(rec.Body.String())
		jsonresp.WriteChangeMessageVisibilityBatch(w, op.Protocol, ok, fail)
	case "DeleteQueue":
		jsonresp.WriteDeleteQueue(w, op.Protocol)
	case "PurgeQueue":
		jsonresp.WritePurgeQueue(w, op.Protocol)
	case "SetQueueAttributes":
		jsonresp.WriteSetQueueAttributes(w, op.Protocol)
	case "GetQueueAttributes":
		jsonresp.WriteGetQueueAttributes(w, op.Protocol, parseGetQueueAttributes(rec.Body.String()))
	case "ListQueues":
		urls, next := parseListQueuesResult(rec.Body.String())
		jsonresp.WriteListQueues(w, op.Protocol, urls, next)
	case "ListDeadLetterSourceQueues":
		urls, next := parseListDeadLetterSourceQueuesResult(rec.Body.String())
		jsonresp.WriteListDeadLetterSourceQueues(w, op.Protocol, urls, next)
	case "StartMessageMoveTask":
		jsonresp.WriteStartMessageMoveTask(w, op.Protocol, parseXMLTag(rec.Body.String(), "TaskHandle"))
	case "TagQueue":
		jsonresp.WriteTagQueue(w, op.Protocol)
	case "UntagQueue":
		jsonresp.WriteUntagQueue(w, op.Protocol)
	case "ListQueueTags":
		jsonresp.WriteListQueueTags(w, op.Protocol, parseListQueueTags(rec.Body.String()))
	}
}

func writeSQSError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, sqsJSONServiceNS, fault)
}

type queryErrorXML struct {
	Error struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	} `xml:"Error"`
}

func parseQueryError(body string) (code, message string) {
	var parsed queryErrorXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return "", strings.TrimSpace(body)
	}
	return parsed.Error.Code, parsed.Error.Message
}

func parseXMLTag(body, tag string) string {
	start := strings.Index(body, "<"+tag+">")
	if start < 0 {
		return ""
	}
	start += len(tag) + 2
	end := strings.Index(body[start:], "</"+tag+">")
	if end < 0 {
		return ""
	}
	return body[start : start+end]
}

func parseReceiveMessages(body string) []queryresp.ReceivedMessagePayload {
	type attributeXML struct {
		Name  string `xml:"Name"`
		Value string `xml:"Value"`
	}
	type messageAttrValueXML struct {
		StringValue string `xml:"StringValue,attr"`
		BinaryValue string `xml:"BinaryValue,attr"`
		DataType    string `xml:"DataType,attr"`
	}
	type messageAttrXML struct {
		Name  string                `xml:"Name"`
		Value messageAttrValueXML   `xml:"Value"`
		Type  string                `xml:"Type"`
	}
	type messageXML struct {
		MessageID     string           `xml:"MessageId"`
		ReceiptHandle string           `xml:"ReceiptHandle"`
		MD5OfBody     string           `xml:"MD5OfBody"`
		Body          string           `xml:"Body"`
		Attributes    []attributeXML   `xml:"Attribute"`
		MsgAttributes []messageAttrXML `xml:"MessageAttribute"`
	}
	type resultXML struct {
		Messages []messageXML `xml:"Message"`
	}
	type responseXML struct {
		Result resultXML `xml:"ReceiveMessageResult"`
	}

	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return nil
	}
	out := make([]queryresp.ReceivedMessagePayload, 0, len(parsed.Result.Messages))
	for _, m := range parsed.Result.Messages {
		payload := queryresp.ReceivedMessagePayload{
			MessageID:     m.MessageID,
			ReceiptHandle: m.ReceiptHandle,
			MD5OfBody:     m.MD5OfBody,
			Body:          m.Body,
		}
		for _, a := range m.Attributes {
			payload.SystemAttrs = append(payload.SystemAttrs, queryresp.NamedValue{Name: a.Name, Value: a.Value})
		}
		for _, a := range m.MsgAttributes {
			val := a.Value.StringValue
			if val == "" {
				val = a.Value.BinaryValue
			}
			typ := a.Value.DataType
			if typ == "" {
				typ = a.Type
			}
			payload.MsgAttrs = append(payload.MsgAttrs, queryresp.MessageAttributePayload{
				Name: a.Name, Value: val, DataType: typ,
			})
		}
		out = append(out, payload)
	}
	return out
}

func parseListQueuesResult(body string) (urls []string, nextToken string) {
	type resultXML struct {
		URLs      []string `xml:"QueueUrl"`
		NextToken string   `xml:"NextToken"`
	}
	type responseXML struct {
		Result resultXML `xml:"ListQueuesResult"`
	}
	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return nil, ""
	}
	return parsed.Result.URLs, parsed.Result.NextToken
}

func parseListDeadLetterSourceQueuesResult(body string) (urls []string, nextToken string) {
	type resultXML struct {
		URLs      []string `xml:"QueueUrl"`
		NextToken string   `xml:"NextToken"`
	}
	type responseXML struct {
		Result resultXML `xml:"ListDeadLetterSourceQueuesResult"`
	}
	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return nil, ""
	}
	return parsed.Result.URLs, parsed.Result.NextToken
}

func parseSendMessageBatchResult(body string) ([]queryresp.SendMessageBatchResultEntry, []queryresp.BatchResultErrorEntry) {
	type successXML struct {
		ID               string `xml:"Id"`
		MessageID        string `xml:"MessageId"`
		MD5OfMessageBody string `xml:"MD5OfMessageBody"`
		SequenceNumber   string `xml:"SequenceNumber"`
	}
	type resultXML struct {
		Successful []successXML     `xml:"SendMessageBatchResultEntry"`
		Failed     []batchFailedXML `xml:"BatchResultErrorEntry"`
	}
	type responseXML struct {
		Result resultXML `xml:"SendMessageBatchResult"`
	}
	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return nil, nil
	}
	ok := make([]queryresp.SendMessageBatchResultEntry, 0, len(parsed.Result.Successful))
	for _, e := range parsed.Result.Successful {
		ok = append(ok, queryresp.SendMessageBatchResultEntry{
			ID: e.ID, MessageID: e.MessageID, MD5OfMessageBody: e.MD5OfMessageBody,
			SequenceNumber: e.SequenceNumber,
		})
	}
	return ok, batchFailedFromXML(parsed.Result.Failed)
}

func parseDeleteMessageBatchResult(body string) ([]queryresp.DeleteMessageBatchResultEntry, []queryresp.BatchResultErrorEntry) {
	type successXML struct {
		ID string `xml:"Id"`
	}
	type resultXML struct {
		Successful []successXML     `xml:"DeleteMessageBatchResultEntry"`
		Failed     []batchFailedXML `xml:"BatchResultErrorEntry"`
	}
	type responseXML struct {
		Result resultXML `xml:"DeleteMessageBatchResult"`
	}
	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return nil, nil
	}
	ok := make([]queryresp.DeleteMessageBatchResultEntry, 0, len(parsed.Result.Successful))
	for _, e := range parsed.Result.Successful {
		ok = append(ok, queryresp.DeleteMessageBatchResultEntry{ID: e.ID})
	}
	return ok, batchFailedFromXML(parsed.Result.Failed)
}

func parseChangeMessageVisibilityBatchResult(body string) ([]queryresp.ChangeMessageVisibilityBatchResultEntry, []queryresp.BatchResultErrorEntry) {
	type successXML struct {
		ID string `xml:"Id"`
	}
	type resultXML struct {
		Successful []successXML     `xml:"ChangeMessageVisibilityBatchResultEntry"`
		Failed     []batchFailedXML `xml:"BatchResultErrorEntry"`
	}
	type responseXML struct {
		Result resultXML `xml:"ChangeMessageVisibilityBatchResult"`
	}
	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return nil, nil
	}
	ok := make([]queryresp.ChangeMessageVisibilityBatchResultEntry, 0, len(parsed.Result.Successful))
	for _, e := range parsed.Result.Successful {
		ok = append(ok, queryresp.ChangeMessageVisibilityBatchResultEntry{ID: e.ID})
	}
	return ok, batchFailedFromXML(parsed.Result.Failed)
}

type batchFailedXML struct {
	ID          string `xml:"Id"`
	Code        string `xml:"Code"`
	SenderFault string `xml:"SenderFault"`
	Message     string `xml:"Message"`
}

func batchFailedFromXML(in []batchFailedXML) []queryresp.BatchResultErrorEntry {
	out := make([]queryresp.BatchResultErrorEntry, 0, len(in))
	for _, e := range in {
		out = append(out, queryresp.BatchResultErrorEntry{
			ID: e.ID, Code: e.Code, SenderFault: e.SenderFault == "true", Message: e.Message,
		})
	}
	return out
}

func parseGetQueueAttributes(body string) map[string]string {
	type attributeXML struct {
		Name  string `xml:"Name"`
		Value string `xml:"Value"`
	}
	type resultXML struct {
		Attributes []attributeXML `xml:"Attribute"`
	}
	type responseXML struct {
		Result resultXML `xml:"GetQueueAttributesResult"`
	}

	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return nil
	}
	out := make(map[string]string, len(parsed.Result.Attributes))
	for _, a := range parsed.Result.Attributes {
		if a.Name != "" {
			out[a.Name] = a.Value
		}
	}
	return out
}

func parseListQueueTags(body string) map[string]string {
	type tagXML struct {
		Key   string `xml:"Key"`
		Value string `xml:"Value"`
	}
	type resultXML struct {
		Tags []tagXML `xml:"Tag"`
	}
	type responseXML struct {
		Result resultXML `xml:"ListQueueTagsResult"`
	}

	var parsed responseXML
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(parsed.Result.Tags))
	for _, t := range parsed.Result.Tags {
		if t.Key != "" {
			out[t.Key] = t.Value
		}
	}
	return out
}
