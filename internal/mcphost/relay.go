// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os/exec"
	"sort"
	"sync"
	"time"
)

type RelayOptions struct {
	Registry, Target, Instance, SSHConfig, SSHHost, Socket string
	Servers                                                []string
	Output                                                 io.Writer
}

// Relay runs until cancellation. Only the sandbox listener uses Python.
// The host owns upstream sessions, signed frames, scopes and approvals in Go.
func Relay(ctx context.Context, options RelayOptions) error {
	s, err := openLedger(ctx, options.Registry)
	if err != nil {
		return err
	}
	defer func() { _ = s.db.Close() }()
	epoch, err := s.relayStart(ctx, options.Target, options.Instance, options.Servers)
	if err != nil {
		return err
	}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.relayTouch(stop, options.Target, epoch, true)
	}()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	remote := []string{"/usr/local/bin/python3", "-I", "-m", "nemocua_agent.mcp_relay", "listen", "--socket", options.Socket}
	for _, name := range options.Servers {
		remote = append(remote, "--server", name)
	}
	command := exec.CommandContext(ctx, "ssh", "-F", options.SSHConfig, "-T", "-o", "BatchMode=yes", "-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "ForkAfterAuthentication=no", "-o", "ConnectTimeout=15", options.SSHHost, quoteCommand(remote))
	command.WaitDelay = 5 * time.Second
	in, err := command.StdinPipe()
	if err != nil {
		return err
	}
	out, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	diagnostic := &relayDiagnostic{}
	command.Stderr = diagnostic
	if err = command.Start(); err != nil {
		return failure("relay_unavailable")
	}
	go heartbeat(ctx, cancel, s, options.Target, epoch)
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		defer close(done)
		done <- bridge(ctx, s, options.Registry, options.Servers, out, in, func() error {
			select {
			case <-ready:
				return failure("relay_incompatible")
			default:
				close(ready)
			}
			if options.Output == nil {
				return nil
			}
			names := append([]string(nil), options.Servers...)
			sort.Strings(names)
			b, err := canonical(value{"event": "mcp_relay_ready", "servers": names, "credentials": "host_local", "protocol": Version})
			if err != nil {
				return err
			}
			_, err = options.Output.Write(append(b, '\n'))
			return err
		})
	}()
	err = waitBridge(ctx, ready, done)
	cancel()
	_ = in.Close()
	_ = out.Close()
	_ = command.Wait()
	// Closing the SSH pipes releases blocked reads/writes. Finish recording
	// interrupted dispatches before closing the host ledger.
	<-done
	return diagnostic.failure(err)
}

func heartbeat(ctx context.Context, cancel context.CancelFunc, s *ledger, target, epoch string) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.relayTouch(ctx, target, epoch, false); err != nil {
				cancel()
				return
			}
		}
	}
}
func waitBridge(ctx context.Context, ready <-chan struct{}, done <-chan error) error {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		if err == nil {
			return failure("relay_unavailable")
		}
		return err
	case <-timer.C:
		return failure("relay_unavailable")
	case <-ready:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		if err == nil {
			return failure("relay_unavailable")
		}
		return err
	}
}
func quoteCommand(args []string) string {
	result := ""
	for _, s := range args {
		if result != "" {
			result += " "
		}
		result += "'" + replaceQuote(s) + "'"
	}
	return result
}

type frameWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *frameWriter) send(v value) error {
	b, err := canonical(v)
	if err != nil {
		return err
	}
	if len(b)+1 > MaxFrame {
		return failure("relay_frame_too_large")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err = w.writer.Write(append(b, '\n'))
	return err
}

type signedWriter struct {
	mu       sync.Mutex
	sequence int
	output   *frameWriter
	channel  string
	context  value
	ledger   *ledger
}

func (w *signedWriter) send(v value) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sequence++
	body := value{"version": Version, "scope": w.context["scope"], "generation": w.context["generation"], "channel": w.context["channel"], "sequence": w.sequence, "payload": v}
	proof, err := sign(w.ledger.signer, body)
	if err != nil {
		return err
	}
	return w.output.send(value{"op": "message", "channel": w.channel, "message": value{"auth": proof}})
}

type relaySession struct {
	incoming chan value
	cancel   context.CancelFunc
	done     chan struct{}
	output   *signedWriter
	proof    value
}

func bridge(ctx context.Context, s *ledger, registry string, names []string, input io.Reader, output io.Writer, ready func() error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sessions := map[string]*relaySession{}
	defer closeRelaySessions(sessions)
	w := &frameWriter{writer: output}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), MaxFrame)
	for scanner.Scan() {
		v, err := decode(scanner.Bytes())
		frame := object(v)
		if err != nil || frame == nil {
			return failure("relay_access_denied")
		}
		if err := handleRelayFrame(ctx, s, registry, names, sessions, w, frame, ready); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return failure("relay_unavailable")
	}
	return nil
}

func closeRelaySessions(sessions map[string]*relaySession) {
	for _, session := range sessions {
		session.cancel()
	}
	for _, session := range sessions {
		<-session.done
	}
}

func handleRelayFrame(ctx context.Context, s *ledger, registry string, names []string, sessions map[string]*relaySession, w *frameWriter, frame value, ready func() error) error {
	switch frame["op"] {
	case "ready":
		if number(frame["version"]) != Version {
			return failure("relay_incompatible")
		}
		return ready()
	case "open":
		return openRelaySession(ctx, s, registry, names, sessions, w, frame)
	default:
		if session := sessions[text(frame["channel"])]; session != nil {
			return deliverRelayFrame(ctx, s, sessions, frame, session, w)
		}
		return nil
	}
}

func openRelaySession(ctx context.Context, s *ledger, registry string, names []string, sessions map[string]*relaySession, w *frameWriter, frame value) error {
	channel := text(frame["channel"])
	proof := object(frame["auth"])
	body := object(proof["body"])
	if !hexID(text(body["scope"]), 64) || !hexID(text(body["generation"]), 32) || !hexID(text(body["channel"]), 32) {
		return w.send(value{"op": "close", "channel": channel})
	}
	signed := &signedWriter{output: w, channel: channel, context: body, ledger: s}
	body, scope, err := s.authenticate(ctx, proof, object(frame["peer"]))
	if object(frame["peer"]) == nil {
		err = failure("relay_access_denied")
	}
	if err == nil {
		err = validateSessionOpen(body, names, sessions, channel)
	}
	if err != nil {
		_ = signed.send(value{"op": "error", "code": errorCode(err)})
		return w.send(value{"op": "close", "channel": channel})
	}
	name := text(object(body["payload"])["server"])
	if name != "" {
		if _, err = registration(registry, scope, name); err != nil {
			_ = signed.send(value{"op": "error", "code": errorCode(err)})
			return w.send(value{"op": "close", "channel": channel})
		}
	}
	if err = signed.send(value{"op": "opened"}); err != nil {
		return err
	}
	child, cancel := context.WithCancel(ctx)
	session := &relaySession{incoming: make(chan value, 16), cancel: cancel, done: make(chan struct{}), output: signed, proof: body}
	sessions[channel] = session
	go func() {
		defer close(session.done)
		if name == "" {
			controlSession(child, s, registry, scope, session)
		} else {
			upstreamSession(child, s, registry, name, scope, session)
		}
	}()
	return nil
}
func validateSessionOpen(body value, names []string, sessions map[string]*relaySession, channel string) error {
	payload := object(body["payload"])
	if payload["op"] != "open" || sessions[channel] != nil || len(sessions) >= 32 {
		return failure("relay_access_denied")
	}
	if payload["server"] == nil {
		return nil
	}
	name := text(payload["server"])
	for _, n := range names {
		if n == name {
			return nil
		}
	}
	return failure("relay_access_denied")
}

func deliverRelayFrame(ctx context.Context, s *ledger, sessions map[string]*relaySession, frame value, session *relaySession, w *frameWriter) error {
	channel := text(frame["channel"])
	if frame["op"] == "close" {
		session.cancel()
		<-session.done
		delete(sessions, channel)
		return nil
	}
	if frame["op"] != "message" {
		return nil
	}
	select {
	case <-session.done:
		return nil
	default:
	}
	body, _, err := s.authenticate(ctx, object(frame["auth"]), nil)
	if err == nil {
		for _, k := range []string{"scope", "generation", "channel"} {
			if body[k] != session.proof[k] {
				err = failure("relay_access_denied")
				break
			}
		}
	}
	if err != nil {
		return session.output.send(value{"op": "error", "code": errorCode(err)})
	}
	select {
	case session.incoming <- object(body["payload"]):
		return nil
	default:
	}
	session.cancel()
	<-session.done
	delete(sessions, channel)
	_ = session.output.send(value{"op": "error", "code": "mcp_relay_busy"})
	return w.send(value{"op": "close", "channel": channel})
}

func controlSession(ctx context.Context, s *ledger, registry string, scope value, session *relaySession) {
	for {
		select {
		case <-ctx.Done():
			return
		case payload := <-session.incoming:
			result, err := controlPayload(ctx, s, registry, scope, text(session.proof["scope"]), payload)
			response := value{"op": "control", "result": result}
			if err != nil {
				response = value{"op": "error", "code": errorCode(err)}
			}
			if session.output.send(response) != nil {
				return
			}
		}
	}
}
func controlPayload(ctx context.Context, s *ledger, registry string, scope value, id string, p value) (value, error) {
	if p["op"] != "control" {
		return nil, failure("relay_method_denied")
	}
	if p["method"] == "ready" {
		return value{"ready": true}, nil
	}
	if p["method"] == "prepare" {
		for name := range object(scope["servers"]) {
			if _, err := registration(registry, scope, name); err != nil {
				return nil, err
			}
		}
	}
	return s.transaction(ctx, func(tx *ledgerTx) (value, error) {
		switch p["method"] {
		case "prepare":
			return prepare(tx, id, text(p["request_id"]), array(p["calls"]))
		case "complete":
			return finish(tx, id, text(object(scope["identity"])["generation"]), object(p["outcome"]))
		default:
			return nil, failure("relay_method_denied")
		}
	})
}
