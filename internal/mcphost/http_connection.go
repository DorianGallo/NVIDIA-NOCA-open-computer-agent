// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The SDK's raw connection deliberately does not run a ClientSession handshake.
// Observe the forwarded handshake so legacy servers also get a protocol header
// and their optional notification stream. Modern per-request metadata passes
// through the SDK without a second host-side MCP initialization.
type observedHTTPTransport struct {
	base     mcp.Transport
	client   *http.Client
	endpoint string
	protocol *atomic.Value
}
type connectionEvent struct {
	message jsonrpc.Message
	err     error
}
type observedHTTPConnection struct {
	mcp.Connection
	transport  *observedHTTPTransport
	ctx        context.Context
	cancel     context.CancelFunc
	events     chan connectionEvent
	once       sync.Once
	start      sync.Once
	mu         sync.Mutex
	initialize jsonrpc.ID
}

func (t *observedHTTPTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	c, err := t.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	child, cancel := context.WithCancel(ctx)
	connection := &observedHTTPConnection{Connection: c, transport: t, ctx: child, cancel: cancel, events: make(chan connectionEvent, 16)}
	go connection.receive()
	return connection, nil
}
func (c *observedHTTPConnection) emit(message jsonrpc.Message, err error) bool {
	select {
	case c.events <- connectionEvent{message: message, err: err}:
		return true
	case <-c.ctx.Done():
		return false
	}
}
func (c *observedHTTPConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	select {
	case event := <-c.events:
		return event.message, event.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.ctx.Done():
		return nil, mcp.ErrConnectionClosed
	}
}
func (c *observedHTTPConnection) Close() error {
	var err error
	c.once.Do(func() { c.cancel(); err = c.Connection.Close() })
	return err
}
func (c *observedHTTPConnection) Write(ctx context.Context, message jsonrpc.Message) error {
	if request, ok := message.(*jsonrpc.Request); ok && request.Method == "initialize" {
		c.mu.Lock()
		c.initialize = request.ID
		c.mu.Unlock()
	}
	return c.Connection.Write(ctx, message)
}
func (c *observedHTTPConnection) receive() {
	for {
		message, err := c.Connection.Read(c.ctx)
		if err != nil {
			c.emit(nil, err)
			return
		}
		c.observe(message)
		if !c.emit(message, nil) {
			return
		}
	}
}
func (c *observedHTTPConnection) observe(message jsonrpc.Message) {
	response, ok := message.(*jsonrpc.Response)
	if !ok {
		return
	}
	c.mu.Lock()
	initialize := c.initialize
	c.mu.Unlock()
	if !initialize.IsValid() || response.ID != initialize {
		return
	}
	v, err := decode(response.Result)
	if err != nil {
		return
	}
	version := text(object(v)["protocolVersion"])
	if version == "" {
		return
	}
	c.start.Do(func() {
		c.transport.protocol.Store(version)
		if version < "2026-07-28" {
			go c.notifications(version)
		}
	})
}
func (c *observedHTTPConnection) notifications(version string) {
	req, err := http.NewRequestWithContext(c.ctx, http.MethodGet, c.transport.endpoint, nil)
	if err != nil {
		c.emit(nil, failure("connection_failed"))
		return
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("MCP-Protocol-Version", version)
	if id := c.SessionID(); id != "" {
		req.Header.Set("Mcp-Session-Id", id)
	}
	response, err := c.transport.client.Do(req)
	if err != nil {
		c.emit(nil, safeConnectionError(err))
		return
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == 405 || response.StatusCode == 404 {
		return
	}
	if response.StatusCode != 200 {
		c.emit(nil, httpFailure(response.StatusCode))
		return
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		return
	}
	err = readEvents(response.Body, func(b []byte) error {
		message, err := jsonrpc.DecodeMessage(b)
		if err != nil {
			return failure("connection_failed")
		}
		if !c.emit(message, nil) {
			return c.ctx.Err()
		}
		return nil
	})
	if c.ctx.Err() == nil {
		if err == nil {
			err = io.EOF
		}
		c.emit(nil, safeConnectionError(err))
	}
}

func readEvents(input io.Reader, emit func([]byte) error) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), MaxFrame)
	var data []byte
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if len(data) > 0 {
				if err := emit(data[:len(data)-1]); err != nil {
					return err
				}
				data = nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			text := strings.TrimPrefix(line, "data:")
			text = strings.TrimPrefix(text, " ")
			data = append(data, text...)
			data = append(data, '\n')
			if len(data) > MaxFrame {
				return failure("relay_frame_too_large")
			}
		}
	}
	return scanner.Err()
}

func httpFailure(status int) error {
	switch status {
	case 401:
		return failure("auth_required")
	case 403:
		return failure("access_denied")
	case 404:
		return failure("endpoint_not_found")
	default:
		return failure("http_error")
	}
}
