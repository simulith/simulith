package jsonresp

import "github.com/simulith/simulith/runtime/internal/protocol/queryresp"

func receiveMessageJSON(messages []queryresp.ReceivedMessagePayload) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		entry := map[string]any{
			"MessageId":     m.MessageID,
			"ReceiptHandle": m.ReceiptHandle,
			"MD5OfBody":     m.MD5OfBody,
			"Body":          m.Body,
		}
		if len(m.SystemAttrs) > 0 {
			attrs := make(map[string]string, len(m.SystemAttrs))
			for _, a := range m.SystemAttrs {
				attrs[a.Name] = a.Value
			}
			entry["Attributes"] = attrs
		}
		if len(m.MsgAttrs) > 0 {
			msgAttrs := make(map[string]map[string]string, len(m.MsgAttrs))
			for _, a := range m.MsgAttrs {
				dt := a.DataType
				if dt == "" {
					dt = "String"
				}
				msgAttrs[a.Name] = map[string]string{
					"StringValue": a.Value,
					"DataType":    dt,
				}
			}
			entry["MessageAttributes"] = msgAttrs
		}
		out = append(out, entry)
	}
	return out
}
