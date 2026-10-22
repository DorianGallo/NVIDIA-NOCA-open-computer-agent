// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import "context"

type dispatch struct {
	key            string
	saved, message value
}

func authorize(tx *ledgerTx, scopeID string, scope value, name string, message value) (dispatch, error) {
	result := dispatch{message: message}
	switch message["method"] {
	case "initialize", "server/discover", "ping", "tools/list", "notifications/initialized", "notifications/cancelled", "notifications/progress":
		return result, nil
	}
	if message["method"] != "tools/call" || scope["kind"] != "task" || message["id"] == nil {
		return result, failure("relay_method_denied")
	}
	params, callID, err := callParameters(tx, scope, name, object(message["params"]))
	if err != nil {
		return result, err
	}
	args := params["arguments"]
	if args == nil {
		args = value{}
	}
	actual, err := callDescription(tx, scope, name, text(params["name"]), args)
	if err != nil {
		return result, err
	}
	if err := authorizeTaskCall(tx, scopeID, callID, name, params, actual, args); err != nil {
		return result, err
	}
	result.key, result.saved, err = claim(tx, scopeID, callID, actual)
	if err != nil {
		return result, err
	}
	result.message = copyValue(message)
	result.message["params"] = params
	return result, nil
}

func authorizeTaskCall(tx *ledgerTx, scopeID, callID, name string, params, actual value, args any) error {
	// Task-wide consent still creates a per-call ledger record. Claims retain
	// argument/schema binding and the same no-replay behavior as manual approval.
	current, err := activeScope(tx, scopeID, true)
	if err != nil {
		return err
	}
	if current["approve_tools"] == true {
		key := digest([]any{current["target"], current["task"], callID})
		old, err := tx.get("call", key)
		if err != nil {
			return err
		}
		if old == nil {
			record := copyValue(actual)
			record["call_id"], record["args"] = callID, args
			record["tool"] = "mcp_" + name + "_" + text(params["name"])
			record["target"], record["task"] = current["target"], current["task"]
			record["state"], record["expires"] = "authorized", current["expires"]
			record["authorization"] = "task"
			if err = tx.put("call", key, record); err != nil {
				return err
			}
		}
	}
	return nil
}

func callParameters(tx *ledgerTx, scope value, name string, params value) (value, string, error) {
	for k := range params {
		if k != "name" && k != "arguments" && k != "_meta" {
			return nil, "", failure("relay_method_denied")
		}
	}
	metadata := copyValue(object(params["_meta"]))
	approval := object(metadata["nemocua.relay"])
	if !exactKeys(approval, "call_id") || text(approval["call_id"]) == "" {
		return nil, "", failure("relay_approval_required")
	}
	delete(metadata, "nemocua.relay")
	if p, ok := metadata["progressToken"]; ok && !progressToken(p) {
		return nil, "", failure("relay_method_denied")
	}
	delete(metadata, "progressToken")
	for k := range metadata {
		if !protocolKeys[k] {
			return nil, "", failure("relay_method_denied")
		}
	}
	cat, err := tx.get("catalog", catalogID(scope, name))
	if err != nil {
		return nil, "", err
	}
	if cat == nil {
		return nil, "", failure("relay_catalog_unavailable")
	}
	if !equal(metadata, cat["protocol"]) {
		return nil, "", failure("relay_approval_required")
	}
	params = copyValue(params)
	delete(params, "_meta")
	if len(metadata) > 0 {
		params["_meta"] = metadata
	}
	return params, text(approval["call_id"]), nil
}

func progressToken(v any) bool {
	if _, ok := v.(string); ok {
		return true
	}
	return integer(v)
}

func claim(tx *ledgerTx, scopeID, callID string, actual value) (string, value, error) {
	scope, err := activeScope(tx, scopeID, true)
	if err != nil {
		return "", nil, err
	}
	key := digest([]any{scope["target"], scope["task"], callID})
	call, err := tx.get("call", key)
	if err != nil {
		return "", nil, err
	}
	if call == nil || number(call["expires"]) < now() {
		return "", nil, failure("relay_approval_required")
	}
	for k, v := range actual {
		if !equal(call[k], v) {
			return "", nil, failure("relay_approval_required")
		}
	}
	switch call["state"] {
	case "completed":
		return key, object(call["outcome"]), nil
	case "dispatching", "unknown":
		return "", nil, failure("relay_outcome_unknown")
	case "authorized":
		call["state"] = "dispatching"
	default:
		return "", nil, failure("relay_approval_required")
	}
	return key, nil, tx.put("call", key, call)
}

func (s *ledger) outcome(ctx context.Context, key string, message value) error {
	_, err := s.transaction(ctx, func(tx *ledgerTx) (value, error) {
		v, err := tx.get("call", key)
		if err != nil || v == nil || v["state"] != "dispatching" {
			return nil, err
		}
		v["state"] = "unknown"
		if message != nil {
			v["state"], v["outcome"] = "completed", message
		}
		return nil, tx.put("call", key, v)
	})
	return err
}

func finish(tx *ledgerTx, scopeID, generation string, outcome value) (value, error) {
	scope, err := activeScope(tx, scopeID, true)
	if err != nil {
		return nil, err
	}
	if object(scope["identity"])["generation"] != generation || outcome == nil {
		return nil, failure("relay_access_denied")
	}
	if err = tx.put("launch", scopeID, outcome); err != nil {
		return nil, err
	}
	switch outcome["status"] {
	case "succeeded", "failed", "stopped":
		scope["revoked"] = true
	}
	if scope["kind"] == "discovery" {
		scope["revoked"] = true
	}
	scope["identity"] = nil
	if err = tx.put("scope", scopeID, scope); err != nil {
		return nil, err
	}
	return value{"recorded": true}, nil
}

func denial(tx *ledgerTx, scope value, name string, message value, err error) error {
	return tx.put("denial", identifier(), value{"target": scope["target"], "task": scope["task"], "server": name, "method": message["method"], "code": errorCode(err), "timestamp": now()})
}
