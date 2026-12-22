package ssm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/simulith/simulith/runtime/internal/services/ssm/ssmmessages"
	"golang.org/x/crypto/ssh"
)

const agentVersionSSM = "3.3.2299.0"

type streamKind string

const (
	streamInput  streamKind = "input"
	streamOutput streamKind = "output"
)

type dataChannelBridge struct {
	mu sync.Mutex

	h         *Handler
	sessionID string
	rec       *sessionRecord

	inputConn  *websocket.Conn
	outputConn *websocket.Conn

	outSeq       int64
	ackWaiters   map[int64]chan struct{}
	handshakeOK  bool
	stdinCh      chan []byte

	startOnce sync.Once
	done      chan struct{}
}

func (h *Handler) bridgeForSession(sessionID string, rec *sessionRecord) *dataChannelBridge {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.dataBridges == nil {
		h.dataBridges = make(map[string]*dataChannelBridge)
	}
	if b, ok := h.dataBridges[sessionID]; ok {
		return b
	}
	b := &dataChannelBridge{
		h:          h,
		sessionID:  sessionID,
		rec:        rec,
		ackWaiters: make(map[int64]chan struct{}),
		stdinCh:    make(chan []byte, 32),
		done:       make(chan struct{}),
	}
	h.dataBridges[sessionID] = b
	return b
}

func (b *dataChannelBridge) close() {
	select {
	case <-b.done:
		return
	default:
		close(b.done)
	}
	b.h.dropBridge(b.sessionID)
}

func (h *Handler) dropBridge(sessionID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.dataBridges, sessionID)
}

func parseStreamKind(raw string) streamKind {
	if strings.EqualFold(strings.TrimSpace(raw), "output") {
		return streamOutput
	}
	return streamInput
}

func (b *dataChannelBridge) streamsReady() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.inputConn != nil && b.outputConn != nil
}

func (b *dataChannelBridge) attach(kind streamKind, conn *websocket.Conn) {
	b.mu.Lock()
	switch kind {
	case streamOutput:
		b.outputConn = conn
	default:
		b.inputConn = conn
	}
	ready := b.inputConn != nil && b.outputConn != nil
	b.mu.Unlock()
	if ready {
		b.startOnce.Do(func() {
			go b.readInputLoop()
			go b.runSession()
		})
	}
}

func (b *dataChannelBridge) readInputLoop() {
	defer b.close()
	for {
		select {
		case <-b.done:
			return
		default:
		}
		b.mu.Lock()
		in := b.inputConn
		b.mu.Unlock()
		if in == nil {
			return
		}
		_ = in.SetReadDeadline(time.Now().Add(60 * time.Second))
		_, data, err := in.ReadMessage()
		if err != nil {
			return
		}
		if len(data) == 0 || data[0] == '{' {
			continue
		}
		msg, err := ssmmessages.ParseMessage(data)
		if err != nil {
			continue
		}
		switch msg.MessageType {
		case ssmmessages.MessageTypeAcknowledge:
			var ack struct {
				AcknowledgedMessageSequenceNumber int64 `json:"AcknowledgedMessageSequenceNumber"`
			}
			_ = json.Unmarshal(msg.Payload, &ack)
			b.mu.Lock()
			if ch, ok := b.ackWaiters[ack.AcknowledgedMessageSequenceNumber]; ok {
				close(ch)
				delete(b.ackWaiters, ack.AcknowledgedMessageSequenceNumber)
			}
			b.mu.Unlock()
		case ssmmessages.MessageTypeInputStreamData:
			if msg.PayloadType == ssmmessages.PayloadTypeHandshakeResponse {
				b.mu.Lock()
				b.handshakeOK = true
				b.mu.Unlock()
			}
			if msg.PayloadType == ssmmessages.PayloadTypeOutput && len(msg.Payload) > 0 {
				select {
				case b.stdinCh <- append([]byte(nil), msg.Payload...):
				default:
				}
			}
			_ = b.writeAck(in, msg)
		}
	}
}

func (b *dataChannelBridge) waitAck(seq int64) error {
	ch := make(chan struct{})
	b.mu.Lock()
	b.ackWaiters[seq] = ch
	b.mu.Unlock()
	select {
	case <-ch:
		return nil
	case <-time.After(5 * time.Second):
		b.mu.Lock()
		delete(b.ackWaiters, seq)
		b.mu.Unlock()
		return fmt.Errorf("ack timeout seq %d", seq)
	case <-b.done:
		return fmt.Errorf("session closed")
	}
}

func (b *dataChannelBridge) runSession() {
	defer b.close()
	if err := b.handshake(); err != nil {
		slog.Debug("ssm data-channel handshake failed", "session", b.sessionID, "error", err)
		return
	}
	if err := b.sendStartPublication(); err != nil {
		slog.Debug("ssm start_publication failed", "session", b.sessionID, "error", err)
		return
	}
	if err := b.runSSHBridge(); err != nil && err != io.EOF {
		slog.Debug("ssm ssh bridge ended", "session", b.sessionID, "error", err)
	}
}

func (b *dataChannelBridge) handshake() error {
	reqPayload, _ := json.Marshal(map[string]any{
		"AgentVersion": agentVersionSSM,
		"RequestedClientActions": []any{
			map[string]any{
				"ActionType": "SessionType",
				"ActionParameters": map[string]any{
					"SessionType": "Standard_Stream",
					"Properties":  map[string]any{},
				},
			},
		},
	})
	if err := b.sendOutputFrame(ssmmessages.PayloadTypeHandshakeRequest, reqPayload); err != nil {
		return err
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		b.mu.Lock()
		ok := b.handshakeOK
		b.mu.Unlock()
		if ok {
			break
		}
		select {
		case <-b.done:
			return fmt.Errorf("closed")
		case <-time.After(100 * time.Millisecond):
		}
	}
	completePayload, _ := json.Marshal(map[string]any{"HandshakeTimeToComplete": 0.1})
	return b.sendOutputFrame(ssmmessages.PayloadTypeHandshakeComplete, completePayload)
}

func (b *dataChannelBridge) sendStartPublication() error {
	frame, err := ssmmessages.Marshal(ssmmessages.MessageTypeStartPublication, ssmmessages.PayloadTypeUndefined, 0, nil)
	if err != nil {
		return err
	}
	b.mu.Lock()
	out := b.outputConn
	b.mu.Unlock()
	return out.WriteMessage(websocket.BinaryMessage, frame)
}

func (b *dataChannelBridge) sendOutputFrame(payloadType uint32, payload []byte) error {
	b.mu.Lock()
	b.outSeq++
	seq := b.outSeq
	out := b.outputConn
	b.mu.Unlock()
	frame, err := ssmmessages.Marshal(ssmmessages.MessageTypeOutputStreamData, payloadType, seq, payload)
	if err != nil {
		return err
	}
	if err := out.WriteMessage(websocket.BinaryMessage, frame); err != nil {
		return err
	}
	return b.waitAck(seq)
}

func (b *dataChannelBridge) sendOutput(p []byte) error {
	return b.sendOutputFrame(ssmmessages.PayloadTypeOutput, p)
}

func (b *dataChannelBridge) runSSHBridge() error {
	if b.h.EC2 == nil {
		return fmt.Errorf("ec2 store unavailable")
	}
	inst, err := b.h.EC2.GetEC2Instance(context.Background(), b.rec.Target)
	if err != nil || inst == nil || inst.SSHHostPort <= 0 {
		return fmt.Errorf("sidecar unavailable for %s", b.rec.Target)
	}
	user := strings.TrimSpace(os.Getenv("SIMULITH_EC2_SSH_USER"))
	if user == "" {
		user = "ec2-user"
	}
	pass := os.Getenv("SIMULITH_EC2_SSH_PASSWORD")
	if pass == "" {
		pass = "simulith"
	}
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(pass)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // local sidecar
		Timeout:         10 * time.Second,
	}
	client, err := ssh.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", inst.SSHHostPort), cfg)
	if err != nil {
		return err
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()

	stdout, _ := sess.StdoutPipe()
	stdin, _ := sess.StdinPipe()
	if err := sess.Shell(); err != nil {
		return err
	}

	errCh := make(chan error, 2)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, rerr := stdout.Read(buf)
			if n > 0 {
				if werr := b.sendOutput(buf[:n]); werr != nil {
					errCh <- werr
					return
				}
			}
			if rerr != nil {
				if rerr != io.EOF {
					errCh <- rerr
				}
				errCh <- nil
				return
			}
		}
	}()
	go func() {
		for {
			select {
			case <-b.done:
				errCh <- nil
				return
			case chunk := <-b.stdinCh:
				if len(chunk) == 0 {
					continue
				}
				if chunk[0] == 10 {
					chunk[0] = 13
				}
				if _, err := stdin.Write(chunk); err != nil {
					errCh <- err
					return
				}
			}
		}
	}()
	return <-errCh
}

func (b *dataChannelBridge) writeAck(conn *websocket.Conn, msg *ssmmessages.Message) error {
	body, _ := json.Marshal(map[string]any{
		"AcknowledgedMessageType":           msg.MessageType,
		"AcknowledgedMessageId":             ssmmessages.MessageIDString(msg.MessageID),
		"AcknowledgedMessageSequenceNumber": msg.SequenceNumber,
		"IsSequentialMessage":               true,
	})
	frame, err := ssmmessages.Marshal(ssmmessages.MessageTypeAcknowledge, ssmmessages.PayloadTypeUndefined, 0, body)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, frame)
}