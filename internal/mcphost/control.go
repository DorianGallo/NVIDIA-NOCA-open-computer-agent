// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"encoding/base64"
	"sort"

	"github.com/NVIDIA/NemoCUA/internal/localmcp"
)

// Control executes host-owned authorization operations without an agent process.
func Control(ctx context.Context, registry string, request map[string]any) (map[string]any, error) {
	s, err := openLedger(ctx, registry)
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.db.Close() }()
	return s.transaction(ctx, func(tx *ledgerTx) (value, error) { return s.control(tx, registry, request) })
}

func (s *ledger) control(tx *ledgerTx, registry string, r value) (value, error) {
	target, task, request := text(r["target"]), text(r["task"]), text(r["request_id"])
	scopeID := digest([]any{target, task})
	switch r["op"] {
	case "scope":
		return s.createScope(tx, registry, r)
	case "bind":
		return bindIdentity(tx, object(r["identity"]))
	case "outcome":
		v, err := tx.get("launch", text(r["scope"]))
		return value{"outcome": v}, err
	case "view":
		v, err := tx.get("batch", digest([]any{target, task, request}))
		return value{"batch": v}, err
	case "decide":
		return decide(tx, r)
	case "audit":
		return audit(tx, target, task)
	case "revoke":
		v, err := tx.get("scope", scopeID)
		if err != nil {
			return nil, err
		}
		if v != nil {
			v["revoked"] = true
			if err = tx.put("scope", scopeID, v); err != nil {
				return nil, err
			}
		}
		return value{"revoked": true}, nil
	default:
		return nil, failure("relay_method_denied")
	}
}

func (s *ledger) createScope(tx *ledgerTx, registry string, r value) (value, error) {
	target, task := text(r["target"]), text(r["task"])
	kind := text(r["kind"])
	if kind == "" {
		kind = "task"
	}
	if target == "" || task == "" || (kind != "task" && kind != "discovery") {
		return nil, failure("relay_configuration_error")
	}
	relay, err := tx.get("relay", target)
	if err != nil {
		return nil, err
	}
	if relay == nil || number(relay["expires"]) < now() {
		return nil, failure("relay_unavailable")
	}
	servers, err := scopeServers(registry, r, relay)
	if err != nil {
		return nil, err
	}
	id := digest([]any{target, task})
	scope, err := tx.get("scope", id)
	if err != nil {
		return nil, err
	}
	if !scopeMatches(scope, servers, relay, kind) {
		return nil, failure("relay_scope_changed")
	}
	if err := validateScopeApproval(r, scope, kind); err != nil {
		return nil, err
	}
	if scope == nil {
		scope = value{"target": target, "task": task, "servers": servers, "kind": kind, "instance": relay["instance"], "revoked": false, "approve_tools": r["approve_tools"] == true}
	}
	scope["epoch"], scope["expires"], scope["identity"] = relay["epoch"], now()+4*3600, nil
	if err = tx.remove("launch", id); err != nil {
		return nil, err
	}
	if err = tx.put("scope", id, scope); err != nil {
		return nil, err
	}
	return value{"scope": id, "broker_key": publicKey(s.signer), "approve_tools": scope["approve_tools"] == true}, nil
}

func scopeMatches(scope, servers, relay value, kind string) bool {
	if scope == nil {
		return true
	}
	return scope["revoked"] != true && equal(scope["servers"], servers) && scope["instance"] == relay["instance"] && scope["kind"] == kind
}

func validateScopeApproval(r, scope value, kind string) error {
	// Only this trusted host control path can establish task-wide consent.
	// A resume omits the field and retains the original policy.
	if policy, present := r["approve_tools"]; present {
		if _, ok := policy.(bool); !ok || kind != "task" || (scope != nil && (scope["approve_tools"] == true) != (policy == true)) {
			return failure("relay_scope_changed")
		}
	}
	return nil
}

func scopeServers(registry string, r, relay value) (value, error) {
	reg, err := localmcp.LoadRegistry(registry)
	if err != nil {
		return nil, err
	}
	selected := array(r["servers"])
	if len(selected) == 0 {
		selected = array(relay["servers"])
	}
	allowed := map[string]bool{}
	for _, n := range array(relay["servers"]) {
		allowed[text(n)] = true
	}
	servers := value{}
	for _, n := range selected {
		name := text(n)
		server, ok := reg.Servers[name]
		if !ok || !allowed[name] || !localmcp.HostExecution(server) {
			return nil, failure("relay_scope_changed")
		}
		servers[name] = fingerprint(server)
	}
	return servers, nil
}

func bindIdentity(tx *ledgerTx, identity value) (value, error) {
	pk, err := base64.StdEncoding.Strict().DecodeString(text(identity["public_key"]))
	if err != nil || len(pk) != 32 || !integer(identity["pid"]) || !integer(identity["uid"]) || number(identity["pid"]) <= 0 || number(identity["pid"]) != float64(int(number(identity["pid"]))) || number(identity["uid"]) < 0 || !hexID(text(identity["generation"]), 32) {
		return nil, failure("relay_access_denied")
	}
	id := text(identity["scope"])
	scope, err := activeScope(tx, id, false)
	if err != nil {
		return nil, err
	}
	scope["identity"] = identity
	if err = tx.put("scope", id, scope); err != nil {
		return nil, err
	}
	return value{"bound": true}, nil
}

func audit(tx *ledgerTx, target, task string) (value, error) {
	scope, err := tx.get("scope", digest([]any{target, task}))
	if err != nil {
		return nil, err
	}
	result := value{"scope": scope}
	for kind, field := range map[string]string{"call": "calls", "denial": "denials"} {
		rows, err := tx.rows(kind)
		if err != nil {
			return nil, err
		}
		items := []any{}
		keys := make([]string, 0, len(rows))
		for k := range rows {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := rows[k]
			if v["target"] == target && v["task"] == task {
				items = append(items, v)
			}
		}
		result[field] = items
	}
	return result, nil
}

func projectedCalls(batch value) []any {
	calls := []any{}
	for _, item := range array(batch["calls"]) {
		call := object(item)
		calls = append(calls, value{"call_id": call["call_id"], "tool": call["tool"], "args": call["args"], "step_id": call["step_id"], "profile": call["profile"]})
	}
	return calls
}

func decide(tx *ledgerTx, r value) (value, error) {
	target, task := text(r["target"]), text(r["task"])
	batch, err := tx.get("batch", digest([]any{target, task, r["request_id"]}))
	if err != nil {
		return nil, err
	}
	if batch == nil || !equal(projectedCalls(batch), r["calls"]) {
		return nil, failure("relay_approval_changed")
	}
	decision := text(r["decision"])
	if decision != "approve" && decision != "deny" {
		return nil, failure("relay_access_denied")
	}
	for _, v := range array(batch["calls"]) {
		if err = decideCall(tx, target, task, object(v), decision); err != nil {
			return nil, err
		}
	}
	return value{"decision": decision, "call_count": len(array(batch["calls"]))}, nil
}

func decideCall(tx *ledgerTx, target, task string, call value, decision string) error {
	id := digest([]any{target, task, call["call_id"]})
	record, err := tx.get("call", id)
	if err != nil {
		return err
	}
	if record == nil {
		return failure("relay_approval_changed")
	}
	state := "denied"
	if decision == "approve" {
		if number(record["expires"]) < now() {
			return failure("relay_approval_expired")
		}
		switch record["state"] {
		case "completed", "dispatching", "unknown":
			return nil
		}
		state = "authorized"
	}
	if record["state"] != "pending" && record["state"] != state {
		return failure("relay_approval_changed")
	}
	record["state"] = state
	return tx.put("call", id, record)
}
