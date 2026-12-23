package rds

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
)

// ProxyForwarder relays TCP connections to a Postgres sidecar endpoint.
type ProxyForwarder interface {
	// Start listens on listenPort when > 0, otherwise allocates a free port.
	Start(ctx context.Context, proxyName, targetHost string, targetPort, listenPort int) (hostPort int, err error)
	Stop(ctx context.Context, proxyName string) error
}

// TCPProxyForwarder listens on 127.0.0.1 and forwards to the target.
type TCPProxyForwarder struct {
	mu      sync.Mutex
	entries map[string]*proxyListener
}

type proxyListener struct {
	port   int
	ln     net.Listener
	cancel context.CancelFunc
}

// NewTCPProxyForwarder builds an in-process proxy forwarder.
func NewTCPProxyForwarder() *TCPProxyForwarder {
	return &TCPProxyForwarder{entries: map[string]*proxyListener{}}
}

// Start allocates a listener and forwards to targetHost:targetPort.
func (f *TCPProxyForwarder) Start(ctx context.Context, proxyName, targetHost string, targetPort, listenPort int) (int, error) {
	if proxyName == "" {
		return 0, fmt.Errorf("proxy name required")
	}
	if targetHost == "" {
		targetHost = "127.0.0.1"
	}
	if targetPort <= 0 {
		targetPort = 5432
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if existing, ok := f.entries[proxyName]; ok {
		_ = existing.ln.Close()
		if existing.cancel != nil {
			existing.cancel()
		}
		delete(f.entries, proxyName)
	}

	var ln net.Listener
	var err error
	if listenPort > 0 {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", listenPort))
	} else {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	relayCtx, cancel := context.WithCancel(context.Background())
	entry := &proxyListener{port: port, ln: ln, cancel: cancel}
	f.entries[proxyName] = entry

	go func() {
		<-relayCtx.Done()
		_ = ln.Close()
	}()
	go acceptProxyConnections(relayCtx, ln, targetHost, targetPort)

	return port, nil
}

// Stop closes the proxy listener for proxyName.
func (f *TCPProxyForwarder) Stop(_ context.Context, proxyName string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.entries[proxyName]
	if !ok {
		return nil
	}
	if entry.cancel != nil {
		entry.cancel()
	}
	_ = entry.ln.Close()
	delete(f.entries, proxyName)
	return nil
}

func acceptProxyConnections(ctx context.Context, ln net.Listener, targetHost string, targetPort int) {
	for {
		client, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
			}
			return
		}
		go relayTCP(ctx, client, targetHost, targetPort)
	}
}

func relayTCP(ctx context.Context, client net.Conn, targetHost string, targetPort int) {
	defer client.Close()
	upstream, err := net.Dial("tcp", net.JoinHostPort(targetHost, strconv.Itoa(targetPort)))
	if err != nil {
		return
	}
	defer upstream.Close()

	done := make(chan struct{}, 2)
	go copyAndClose(upstream, client, done)
	go copyAndClose(client, upstream, done)
	select {
	case <-ctx.Done():
	case <-done:
	}
}

func copyAndClose(dst net.Conn, src net.Conn, done chan<- struct{}) {
	_, _ = io.Copy(dst, src)
	_ = dst.Close()
	done <- struct{}{}
}

// reserveLocalTCPPort picks a free loopback port without keeping the listener open.
func reserveLocalTCPPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

// MockProxyForwarder records proxy lifecycle for tests.
type MockProxyForwarder struct {
	NextHostPort int
	Started      []struct {
		ProxyName  string
		TargetHost string
		TargetPort int
	}
	Stopped []string
	StartErr error
	StopErr  error
}

// Start records the relay request.
func (m *MockProxyForwarder) Start(_ context.Context, proxyName, targetHost string, targetPort, listenPort int) (int, error) {
	if m.StartErr != nil {
		return 0, m.StartErr
	}
	m.Started = append(m.Started, struct {
		ProxyName  string
		TargetHost string
		TargetPort int
	}{proxyName, targetHost, targetPort})
	if listenPort > 0 {
		return listenPort, nil
	}
	port := m.NextHostPort
	if port == 0 {
		port = 25432
	}
	return port, nil
}

// Stop records the proxy name.
func (m *MockProxyForwarder) Stop(_ context.Context, proxyName string) error {
	if m.StopErr != nil {
		return m.StopErr
	}
	m.Stopped = append(m.Stopped, proxyName)
	return nil
}
