package ssmmessages

import (
	"encoding/json"
	"testing"
)

func TestMarshalParse_roundtrip(t *testing.T) {
	t.Parallel()
	payload := []byte("hello shell")
	raw, err := Marshal(MessageTypeOutputStreamData, PayloadTypeOutput, 1, payload)
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseMessage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.MessageType != MessageTypeOutputStreamData || m.SequenceNumber != 1 {
		t.Fatalf("got %+v", m)
	}
	if string(m.Payload) != string(payload) {
		t.Fatalf("payload %q", m.Payload)
	}
}

func TestAcknowledgeRoundtrip(t *testing.T) {
	t.Parallel()
	ackBody, _ := json.Marshal(map[string]any{
		"AcknowledgedMessageType":           MessageTypeOutputStreamData,
		"AcknowledgedMessageId":             "00000000-0000-0000-0000-000000000001",
		"AcknowledgedMessageSequenceNumber": 1,
		"IsSequentialMessage":               true,
	})
	raw, err := Marshal(MessageTypeAcknowledge, PayloadTypeUndefined, 0, ackBody)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseMessage(raw); err != nil {
		t.Fatal(err)
	}
}