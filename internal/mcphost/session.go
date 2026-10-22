// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type pendingCall struct {
	method, key string
	params      value
}
type upstreamState struct {
	mu             sync.Mutex
	pending        map[string]pendingCall
	dispatched     map[string]bool
	tools          []any
	connection     mcp.Connection
	ledger         *ledger
	registry, name string
	scope          value
	session        *relaySession
}

func upstreamSession(ctx context.Context, s *ledger, registry, name string, scope value, session *relaySession) {
	server, err := registration(registry, scope, name)
	if err != nil {
		_ = session.output.send(value{"op": "error", "code": errorCode(err)})
		return
	}
	transport, cleanup, err := newTransport(ctx, registry, name, server, ConnectOptions{})
	if err != nil {
		_ = session.output.send(errorPayload(err))
		return
	}
	defer cleanup()
	connection, err := transport.Connect(ctx)
	if err != nil {
		_ = session.output.send(errorPayload(safeConnectionError(err)))
		return
	}
	defer func() { _ = connection.Close() }()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	state := &upstreamState{pending: map[string]pendingCall{}, dispatched: map[string]bool{}, connection: connection, ledger: s, registry: registry, name: name, scope: scope, session: session}
	errors := make(chan error, 2)
	go func() { errors <- state.requests(ctx) }()
	go func() { errors <- state.responses(ctx) }()
	completed := 0
	select {
	case err = <-errors:
		completed = 1
	case <-ctx.Done():
		err = ctx.Err()
	}
	interrupted := ctx.Err() != nil
	cancel()
	_ = connection.Close()
	for completed < 2 {
		<-errors
		completed++
	}
	if !interrupted && err != nil {
		_ = session.output.send(errorPayload(safeConnectionError(err)))
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	cleanupCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	for key := range state.dispatched {
		_ = s.outcome(cleanupCtx, key, nil)
	}
}

func (s *upstreamState) requests(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case payload := <-s.session.incoming:
			if err := s.request(ctx, payload); err != nil {
				return err
			}
		}
	}
}

func (s *upstreamState) request(ctx context.Context, payload value) error {
	message := object(payload["message"])
	data, err := canonical(message)
	if err == nil {
		_, err = jsonrpc.DecodeMessage(data)
	}
	if err == nil && payload["op"] == "rpc" {
		_, err = registration(s.registry, s.scope, s.name)
	} else {
		err = failure("relay_method_denied")
	}
	var permission dispatch
	if err == nil {
		_, err = s.ledger.transaction(ctx, func(tx *ledgerTx) (value, error) {
			var e error
			permission, e = authorize(tx, text(s.session.proof["scope"]), s.scope, s.name, message)
			return nil, e
		})
	}
	if err != nil {
		return s.reject(ctx, message, err)
	}
	if permission.saved != nil {
		response := copyValue(permission.saved)
		response["id"] = message["id"]
		return s.session.output.send(value{"op": "rpc", "message": response})
	}
	data, err = canonical(permission.message)
	if err != nil {
		return err
	}
	wire, err := jsonrpc.DecodeMessage(data)
	if err != nil {
		return failure("relay_method_denied")
	}
	s.mu.Lock()
	if message["id"] != nil {
		s.pending[digest(message["id"])] = pendingCall{method: text(message["method"]), key: permission.key, params: object(message["params"])}
	}
	if permission.key != "" {
		s.dispatched[permission.key] = true
	}
	s.mu.Unlock()
	return s.writeRequest(ctx, message, wire)
}

func (s *upstreamState) writeRequest(ctx context.Context, message value, wire jsonrpc.Message) error {
	err := s.connection.Write(ctx, wire)
	// A legacy HTTP server may reject modern discovery before processing RPC.
	// Return a request-level error so the sandbox client can try initialize on
	// this connection. Never retry tool calls or downgrade auth/server failures.
	var rejected *httpResponseError
	if message["method"] == "server/discover" && message["id"] != nil && errors.As(err, &rejected) {
		code := 0
		switch rejected.status {
		case http.StatusBadRequest:
			code = -32600 // Invalid Request (unsupported protocol).
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			code = -32601 // Method not found.
		}
		if code != 0 {
			s.mu.Lock()
			delete(s.pending, digest(message["id"]))
			s.mu.Unlock()
			return s.session.output.send(value{"op": "rpc", "message": value{
				"jsonrpc": "2.0", "id": message["id"],
				"error": value{"code": code, "message": errorCode(err)},
			}})
		}
	}
	return err
}

func (s *upstreamState) reject(ctx context.Context, message value, err error) error {
	_, auditErr := s.ledger.transaction(ctx, func(tx *ledgerTx) (value, error) { return nil, denial(tx, s.scope, s.name, message, err) })
	if auditErr != nil {
		return auditErr
	}
	if message["id"] == nil {
		return nil
	}
	return s.session.output.send(value{"op": "rpc", "message": rpcError(message["id"], errorCode(err))})
}
func rpcError(id any, code string) value {
	return value{"jsonrpc": "2.0", "id": id, "error": value{"code": -32001, "message": code}}
}
func errorPayload(err error) value {
	payload := value{"op": "error", "code": errorCode(err)}
	var e *Error
	if errors.As(err, &e) && e.Variable != "" {
		payload["variable"] = e.Variable
	}
	return payload
}

func (s *upstreamState) responses(ctx context.Context) error {
	for {
		wire, err := s.connection.Read(ctx)
		if err != nil {
			return err
		}
		data, err := jsonrpc.EncodeMessage(wire)
		if err != nil {
			return err
		}
		v, err := decode(data)
		if err != nil {
			return err
		}
		if err = s.response(ctx, object(v)); err != nil {
			return err
		}
	}
}

func (s *upstreamState) response(ctx context.Context, message value) error {
	if message["method"] != nil {
		return s.notification(ctx, message)
	}
	id := digest(message["id"])
	s.mu.Lock()
	pending := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if pending.method == "tools/list" && object(message["result"]) != nil {
		if text(pending.params["cursor"]) == "" {
			s.tools = []any{}
		}
		s.tools = append(s.tools, array(object(message["result"])["tools"])...)
		if _, err := registration(s.registry, s.scope, s.name); err != nil {
			return err
		}
		_, err := s.ledger.transaction(ctx, func(tx *ledgerTx) (value, error) {
			return nil, catalog(tx, s.scope, s.name, s.tools, object(pending.params["_meta"]))
		})
		if err != nil {
			return err
		}
	}
	if pending.key != "" {
		if err := s.ledger.outcome(ctx, pending.key, message); err != nil {
			return err
		}
		s.mu.Lock()
		delete(s.dispatched, pending.key)
		s.mu.Unlock()
	}
	return s.session.output.send(value{"op": "rpc", "message": message})
}

func (s *upstreamState) notification(ctx context.Context, message value) error {
	if message["id"] != nil {
		data, _ := canonical(rpcError(message["id"], "mcp_relay_method_denied"))
		wire, err := jsonrpc.DecodeMessage(data)
		if err != nil {
			return err
		}
		return s.connection.Write(ctx, wire)
	}
	if message["method"] != "notifications/tools/list_changed" {
		return nil
	}
	_, err := s.ledger.transaction(ctx, func(tx *ledgerTx) (value, error) { return nil, tx.remove("catalog", catalogID(s.scope, s.name)) })
	if err != nil {
		return err
	}
	return s.session.output.send(value{"op": "rpc", "message": message})
}
