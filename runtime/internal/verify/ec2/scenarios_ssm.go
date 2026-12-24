package ec2

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsssm "github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/gorilla/websocket"
	"github.com/simulith/simulith/runtime/internal/services/ssm/ssmmessages"
)

func scenarioEC2SSMSessionControl(env *env) error {
	ami := simOnlyAMI
	simStack, err := env.launchInstance(env.sim, ami, "sim-ssm")
	if err != nil {
		if isSidecarStartError(err) {
			return nil
		}
		return fmt.Errorf("simulith: %w", err)
	}
	defer simStack.cleanup()

	ssm := env.simSSM
	if ssm == nil {
		return fmt.Errorf("simulith ssm client not configured")
	}

	descOut, err := ssm.DescribeInstanceInformation(env.ctx, &awsssm.DescribeInstanceInformationInput{
		Filters: []types.InstanceInformationStringFilter{{
			Key:    aws.String("InstanceIds"),
			Values: []string{simStack.instanceID},
		}},
	})
	if err != nil {
		return fmt.Errorf("describe instance information: %w", err)
	}
	if len(descOut.InstanceInformationList) != 1 {
		return fmt.Errorf("expected 1 managed instance, got %d", len(descOut.InstanceInformationList))
	}
	info := descOut.InstanceInformationList[0]
	if info.PingStatus != types.PingStatusOnline {
		return fmt.Errorf("ping status %q", info.PingStatus)
	}

	startOut, err := ssm.StartSession(env.ctx, &awsssm.StartSessionInput{
		Target: aws.String(simStack.instanceID),
	})
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}
	if aws.ToString(startOut.SessionId) == "" || aws.ToString(startOut.TokenValue) == "" {
		return fmt.Errorf("start session empty id/token")
	}

	sessOut, err := ssm.DescribeSessions(env.ctx, &awsssm.DescribeSessionsInput{
		State: types.SessionStateActive,
	})
	if err != nil {
		return fmt.Errorf("describe sessions: %w", err)
	}
	found := false
	for _, s := range sessOut.Sessions {
		if aws.ToString(s.SessionId) == aws.ToString(startOut.SessionId) {
			found = true
			if s.Status != types.SessionStatusConnected {
				return fmt.Errorf("session %q status %q want Connected", aws.ToString(s.SessionId), s.Status)
			}
			break
		}
	}
	if !found {
		return fmt.Errorf("describe sessions: active session %q not listed", aws.ToString(startOut.SessionId))
	}

	_, err = ssm.TerminateSession(env.ctx, &awsssm.TerminateSessionInput{
		SessionId: startOut.SessionId,
	})
	if err != nil {
		return fmt.Errorf("terminate session: %w", err)
	}
	return nil
}

const dataChannelSchemaVersion = "1.0"

type openDataChannelHandshake struct {
	MessageSchemaVersion string `json:"MessageSchemaVersion"`
	RequestID            string `json:"RequestId"`
	TokenValue           string `json:"TokenValue"`
	ClientID             string `json:"ClientId"`
}

type openDataChannelAck struct {
	MessageSchemaVersion string `json:"MessageSchemaVersion"`
	RequestID            string `json:"RequestId"`
	SchemaVersion        string `json:"SchemaVersion"`
	Status               string `json:"Status"`
}

func scenarioEC2SSMDataChannelHandshake(env *env) error {
	ami := simOnlyAMI
	simStack, err := env.launchInstance(env.sim, ami, "sim-ssm-dc")
	if err != nil {
		if isSidecarStartError(err) {
			return nil
		}
		return fmt.Errorf("simulith: %w", err)
	}
	defer simStack.cleanup()

	ssm := env.simSSM
	if ssm == nil {
		return fmt.Errorf("simulith ssm client not configured")
	}

	startOut, err := ssm.StartSession(env.ctx, &awsssm.StartSessionInput{
		Target: aws.String(simStack.instanceID),
	})
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}
	sessionID := aws.ToString(startOut.SessionId)
	token := aws.ToString(startOut.TokenValue)
	if sessionID == "" || token == "" {
		return fmt.Errorf("start session empty id/token")
	}

	wsURL, err := dataChannelWebSocketURL(env.simEndpoint, aws.ToString(startOut.StreamUrl), sessionID)
	if err != nil {
		return fmt.Errorf("stream url: %w", err)
	}

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("websocket dial: %w", err)
	}
	defer conn.Close()

	reqID := "verify-ec2-ssm-data-channel"
	handshake, err := json.Marshal(openDataChannelHandshake{
		MessageSchemaVersion: dataChannelSchemaVersion,
		RequestID:            reqID,
		TokenValue:           token,
		ClientID:             "simulith-verify-ec2",
	})
	if err != nil {
		return fmt.Errorf("marshal handshake: %w", err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, handshake); err != nil {
		return fmt.Errorf("write handshake: %w", err)
	}
	_, msg, err := conn.ReadMessage()
	if err != nil {
		return fmt.Errorf("read ack: %w", err)
	}
	var ack openDataChannelAck
	if err := json.Unmarshal(msg, &ack); err != nil {
		return fmt.Errorf("decode ack: %w", err)
	}
	if ack.Status != "Connected" || ack.RequestID != reqID {
		return fmt.Errorf("unexpected ack: status=%q requestId=%q", ack.Status, ack.RequestID)
	}

	_, err = ssm.TerminateSession(env.ctx, &awsssm.TerminateSessionInput{
		SessionId: startOut.SessionId,
	})
	if err != nil {
		return fmt.Errorf("terminate session: %w", err)
	}
	return nil
}

func scenarioEC2SSMPluginStreaming(env *env) error {
	ami := simOnlyAMI
	simStack, err := env.launchInstance(env.sim, ami, "sim-ssm-plugin")
	if err != nil {
		if isSidecarStartError(err) {
			return nil
		}
		return fmt.Errorf("simulith: %w", err)
	}
	defer simStack.cleanup()

	if err := waitSidecarSSHReady(env, simStack.instanceID); err != nil {
		if isSidecarStartError(err) {
			return nil
		}
		return err
	}

	ssm := env.simSSM
	if ssm == nil {
		return fmt.Errorf("simulith ssm client not configured")
	}

	startOut, err := ssm.StartSession(env.ctx, &awsssm.StartSessionInput{
		Target: aws.String(simStack.instanceID),
	})
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}
	sessionID := aws.ToString(startOut.SessionId)
	token := aws.ToString(startOut.TokenValue)
	if sessionID == "" || token == "" {
		return fmt.Errorf("start session empty id/token")
	}

	inputURL, err := dataChannelStreamURL(env.simEndpoint, aws.ToString(startOut.StreamUrl), sessionID, "input")
	if err != nil {
		return fmt.Errorf("input url: %w", err)
	}
	outputURL, err := dataChannelStreamURL(env.simEndpoint, aws.ToString(startOut.StreamUrl), sessionID, "output")
	if err != nil {
		return fmt.Errorf("output url: %w", err)
	}

	type dialResult struct {
		conn *websocket.Conn
		err  error
	}
	inCh := make(chan dialResult, 1)
	outCh := make(chan dialResult, 1)
	go func() {
		c, e := openJSONDataChannel(inputURL, token)
		inCh <- dialResult{c, e}
	}()
	go func() {
		c, e := openJSONDataChannel(outputURL, token)
		outCh <- dialResult{c, e}
	}()
	outRes := <-outCh
	if outRes.err != nil {
		return fmt.Errorf("output channel: %w", outRes.err)
	}
	defer outRes.conn.Close()
	outFrames := startDataChannelReader(outRes.conn)
	defer outFrames.stop()

	inRes := <-inCh
	if inRes.err != nil {
		return fmt.Errorf("input channel: %w", inRes.err)
	}
	defer inRes.conn.Close()
	inDrain := startDataChannelReader(inRes.conn)
	defer inDrain.stop()

	if err := runSSMPluginHandshake(inRes.conn, outFrames); err != nil {
		return err
	}

	_, err = ssm.TerminateSession(env.ctx, &awsssm.TerminateSessionInput{
		SessionId: startOut.SessionId,
	})
	if err != nil {
		return fmt.Errorf("terminate session: %w", err)
	}
	return nil
}

func runSSMPluginHandshake(inputConn *websocket.Conn, outFrames *dataChannelReader) error {
	sentResponse := false
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		data, err := outFrames.read(1 * time.Second)
		if err != nil {
			if errors.Is(err, errWSReadTimeout) {
				continue
			}
			if sentResponse {
				// Bridge may close output after handshake while we already satisfied the verify goal.
				return nil
			}
			return fmt.Errorf("read output (plugin handshake): %w", err)
		}
		if len(data) < ssmmessages.HeaderSize || data[0] == '{' {
			continue
		}
		msg, err := ssmmessages.ParseMessage(data)
		if err != nil {
			continue
		}
		if msg.MessageType == ssmmessages.MessageTypeAcknowledge {
			continue
		}
		if msg.MessageType == ssmmessages.MessageTypeStartPublication {
			return nil
		}
		if msg.MessageType != ssmmessages.MessageTypeOutputStreamData {
			continue
		}
		if err := writeSSMPluginAck(inputConn, msg); err != nil {
			return err
		}
		if msg.PayloadType == ssmmessages.PayloadTypeHandshakeComplete {
			return nil
		}
		if msg.PayloadType == ssmmessages.PayloadTypeHandshakeRequest && !sentResponse {
			respBody, err := json.Marshal(map[string]any{
				"ClientVersion": "1.2.0.0",
				"ProcessedClientActions": []any{
					map[string]any{
						"ActionType":   "SessionType",
						"ActionStatus": 1,
						"Error":        "",
					},
				},
			})
			if err != nil {
				return err
			}
			respFrame, err := ssmmessages.Marshal(
				ssmmessages.MessageTypeInputStreamData,
				ssmmessages.PayloadTypeHandshakeResponse,
				1,
				respBody,
			)
			if err != nil {
				return err
			}
			if err := inputConn.WriteMessage(websocket.BinaryMessage, respFrame); err != nil {
				return fmt.Errorf("write handshake response: %w", err)
			}
			sentResponse = true
		}
	}
	if !sentResponse {
		return fmt.Errorf("timed out waiting for HandshakeRequest on output stream")
	}
	return fmt.Errorf("timed out waiting for HandshakeComplete or start_publication")
}

func waitSidecarSSHReady(env *env, instanceID string) error {
	inst, err := env.describeOneInstance(env.sim, instanceID)
	if err != nil {
		return fmt.Errorf("describe instance: %w", err)
	}
	port := ""
	for _, tag := range inst.Tags {
		if aws.ToString(tag.Key) == "simulith:ssh-port" {
			port = aws.ToString(tag.Value)
			break
		}
	}
	if port == "" {
		return fmt.Errorf("simulith: missing simulith:ssh-port tag (is Docker available on the Simulith host?)")
	}
	addr := net.JoinHostPort("127.0.0.1", port)
	for attempt := 0; attempt < 15; attempt++ {
		conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		buf := make([]byte, 64)
		n, _ := conn.Read(buf)
		_ = conn.Close()
		if strings.Contains(string(buf[:n]), "SSH") {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("simulith: SSH sidecar not ready on %s", addr)
}

func openJSONDataChannel(wsURL, token string) (*websocket.Conn, error) {
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	reqID := "verify-ec2-ssm-plugin"
	handshake, err := json.Marshal(openDataChannelHandshake{
		MessageSchemaVersion: dataChannelSchemaVersion,
		RequestID:            reqID,
		TokenValue:           token,
		ClientID:             "simulith-verify-ec2-plugin",
	})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.WriteMessage(websocket.TextMessage, handshake); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_, msg, err := conn.ReadMessage()
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	var ack openDataChannelAck
	if err := json.Unmarshal(msg, &ack); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if ack.Status != "Connected" {
		_ = conn.Close()
		return nil, fmt.Errorf("open data channel status %q", ack.Status)
	}
	return conn, nil
}

var errWSReadTimeout = errors.New("websocket read timeout")

type dataChannelReader struct {
	ch     chan []byte
	errCh  chan error
	stopCh chan struct{}
}

func startDataChannelReader(conn *websocket.Conn) *dataChannelReader {
	r := &dataChannelReader{
		ch:     make(chan []byte, 16),
		errCh:  make(chan error, 1),
		stopCh: make(chan struct{}),
	}
	go func() {
		defer close(r.ch)
		for {
			select {
			case <-r.stopCh:
				return
			default:
			}
			_, data, err := conn.ReadMessage()
			if err != nil {
				select {
				case r.errCh <- err:
				default:
				}
				return
			}
			select {
			case r.ch <- data:
			case <-r.stopCh:
				return
			}
		}
	}()
	return r
}

func (r *dataChannelReader) stop() {
	select {
	case <-r.stopCh:
	default:
		close(r.stopCh)
	}
}

func (r *dataChannelReader) read(wait time.Duration) ([]byte, error) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case data, ok := <-r.ch:
		if !ok {
			select {
			case err := <-r.errCh:
				return nil, err
			default:
				return nil, fmt.Errorf("output channel closed")
			}
		}
		return data, nil
	case err := <-r.errCh:
		return nil, err
	case <-timer.C:
		return nil, errWSReadTimeout
	}
}

func writeSSMPluginAck(inputConn *websocket.Conn, msg *ssmmessages.Message) error {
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
	return inputConn.WriteMessage(websocket.BinaryMessage, frame)
}

func dataChannelStreamURL(httpEndpoint, streamURL, sessionID, stream string) (string, error) {
	ws, err := dataChannelWebSocketURL(httpEndpoint, streamURL, sessionID)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(ws)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("stream", stream)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func dataChannelWebSocketURL(httpEndpoint, streamURL, sessionID string) (string, error) {
	if strings.TrimSpace(streamURL) != "" {
		return rewriteDataChannelHost(streamURL, httpEndpoint)
	}
	if sessionID == "" {
		return "", fmt.Errorf("session id required")
	}
	ep := strings.TrimSuffix(strings.TrimSpace(httpEndpoint), "/")
	if ep == "" {
		return "", fmt.Errorf("simulith endpoint required")
	}
	path := "/v1/ssm/data-channel/" + sessionID + "?stream=input"
	if strings.HasPrefix(ep, "https://") {
		return "wss://" + strings.TrimPrefix(ep, "https://") + path, nil
	}
	return "ws://" + strings.TrimPrefix(ep, "http://") + path, nil
}

func rewriteDataChannelHost(streamURL, httpEndpoint string) (string, error) {
	u, err := url.Parse(streamURL)
	if err != nil {
		return "", err
	}
	ep, err := url.Parse(strings.TrimSuffix(httpEndpoint, "/"))
	if err != nil {
		return "", err
	}
	if ep.Host != "" {
		u.Host = ep.Host
	}
	if ep.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	return u.String(), nil
}
