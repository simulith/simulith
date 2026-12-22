// Package ssmmessages implements the Session Manager data-channel binary wire format
// (compatible with aws/session-manager-plugin messageparser.go).
package ssmmessages

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	headerLengthField = 116
	HeaderSize        = 120

	messageTypeLen = 32
	messageIDLen   = 16
	digestLen      = 32

	MessageTypeInputStreamData  = "input_stream_data"
	MessageTypeOutputStreamData = "output_stream_data"
	MessageTypeAcknowledge      = "acknowledge"
	MessageTypeStartPublication = "start_publication"
	MessageTypeChannelClosed    = "channel_closed"

	PayloadTypeUndefined = 0
	PayloadTypeOutput    = 1
	PayloadTypeHandshakeRequest  = 5
	PayloadTypeHandshakeResponse = 6
	PayloadTypeHandshakeComplete = 7
)

// Message is a parsed SSM data-channel client message.
type Message struct {
	MessageType    string
	SchemaVersion  uint32
	CreatedDate    uint64
	SequenceNumber int64
	Flags          uint64
	MessageID      [16]byte
	PayloadDigest  [32]byte
	PayloadType    uint32
	Payload        []byte
}

// ParseMessage decodes a binary frame from the Session Manager plugin.
func ParseMessage(buf []byte) (*Message, error) {
	if len(buf) < HeaderSize {
		return nil, errors.New("message too short")
	}
	hl := binary.BigEndian.Uint32(buf[0:4])
	if hl != headerLengthField {
		return nil, fmt.Errorf("unexpected HeaderLength %d", hl)
	}
	msgType := strings.TrimSpace(string(trimNull(buf[4 : 4+messageTypeLen])))
	m := &Message{
		MessageType:    msgType,
		SchemaVersion:  binary.BigEndian.Uint32(buf[36:40]),
		CreatedDate:    binary.BigEndian.Uint64(buf[40:48]),
		SequenceNumber: int64(binary.BigEndian.Uint64(buf[48:56])),
		Flags:          binary.BigEndian.Uint64(buf[56:64]),
		PayloadType:    binary.BigEndian.Uint32(buf[112:116]),
	}
	copy(m.MessageID[:], buf[64:64+messageIDLen])
	copy(m.PayloadDigest[:], buf[80:80+digestLen])
	plen := binary.BigEndian.Uint32(buf[116:120])
	end := HeaderSize + int(plen)
	if end > len(buf) {
		return nil, errors.New("payload length exceeds buffer")
	}
	if plen > 0 {
		m.Payload = append([]byte(nil), buf[HeaderSize:end]...)
	}
	sum := sha256.Sum256(m.Payload)
	if m.PayloadDigest != sum {
		return nil, errors.New("payload digest mismatch")
	}
	return m, nil
}

// MessageIDString formats a wire MessageId (Java UUID byte order) as RFC UUID text.
func MessageIDString(wire [16]byte) string {
	var rfc [16]byte
	copy(rfc[0:8], wire[8:16])
	copy(rfc[8:16], wire[0:8])
	h := hex.EncodeToString(rfc[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

// Marshal builds a binary frame for the wire.
func Marshal(msgType string, payloadType uint32, seq int64, payload []byte) ([]byte, error) {
	var msgID [16]byte
	if _, err := rand.Read(msgID[:]); err != nil {
		return nil, err
	}
	pl := payload
	if pl == nil {
		pl = []byte{}
	}
	sum := sha256.Sum256(pl)
	plen := uint32(len(pl))
	total := HeaderSize + int(plen)
	out := make([]byte, total)
	binary.BigEndian.PutUint32(out[0:4], headerLengthField)
	putPaddedString(out[4:4+messageTypeLen], msgType)
	binary.BigEndian.PutUint32(out[36:40], 1)
	binary.BigEndian.PutUint64(out[40:48], uint64(time.Now().UnixMilli()))
	binary.BigEndian.PutUint64(out[48:56], uint64(seq))
	binary.BigEndian.PutUint64(out[56:64], 0)
	putJavaUUID(out[64:64+messageIDLen], msgID)
	copy(out[80:80+digestLen], sum[:])
	binary.BigEndian.PutUint32(out[112:116], payloadType)
	binary.BigEndian.PutUint32(out[116:120], plen)
	copy(out[HeaderSize:], pl)
	return out, nil
}

func trimNull(b []byte) []byte {
	return []byte(strings.TrimRight(string(b), "\x00"))
}

func putPaddedString(dst []byte, s string) {
	for i := 0; i < len(dst); i++ {
		dst[i] = ' '
	}
	copy(dst, []byte(s))
}

func putJavaUUID(dst []byte, id [16]byte) {
	// Java long-pair order: least significant 8 bytes first.
	copy(dst[0:8], id[8:16])
	copy(dst[8:16], id[0:8])
}