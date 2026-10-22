// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/NVIDIA/NemoCUA/internal/localmcp"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

var protocolKeys = map[string]bool{
	"io.modelcontextprotocol/protocolVersion": true, "io.modelcontextprotocol/clientInfo": true,
	"io.modelcontextprotocol/clientCapabilities": true, "io.modelcontextprotocol/logLevel": true,
}

func fingerprint(s localmcp.RegistryServer) string {
	v := value{"execution_host": "auto", "summary": "MCP tools available through local search.", "url": nil, "command": nil, "relay": nil, "args": []any{}, "cwd": nil, "authorization": nil, "oauth": nil, "headers_env": value{}, "env_vars": value{}, "tool_usage": value{}}
	for k, str := range map[string]string{"execution_host": s.ExecutionHost, "summary": s.Summary, "url": s.URL, "command": s.Command, "cwd": s.Cwd, "authorization": s.Authorization} {
		if str != "" {
			v[k] = str
		}
	}
	for k, m := range map[string]map[string]string{"headers_env": s.HeadersEnv, "env_vars": s.EnvVars, "tool_usage": s.ToolUsage} {
		for n, val := range m {
			object(v[k])[n] = val
		}
	}
	for _, a := range s.Args {
		v["args"] = append(array(v["args"]), a)
	}
	if s.OAuth != nil {
		o := value{"client_id": nil, "scopes": []any{}, "callback_host": "127.0.0.1", "callback_port": s.OAuth.CallbackPort}
		if s.OAuth.ClientID != "" {
			o["client_id"] = s.OAuth.ClientID
		}
		if s.OAuth.CallbackHost != "" {
			o["callback_host"] = s.OAuth.CallbackHost
		}
		for _, scope := range s.OAuth.Scopes {
			o["scopes"] = append(array(o["scopes"]), scope)
		}
		v["oauth"] = o
	}
	return digest(v)
}

func hexID(s string, length int) bool {
	b, err := hex.DecodeString(s)
	return len(s) == length && err == nil && hex.EncodeToString(b) == s
}

func (s *ledger) authenticate(ctx context.Context, proof, peer value) (value, value, error) {
	body := object(proof["body"])
	if err := validateProof(body); err != nil {
		return nil, nil, err
	}
	var scope value
	_, err := s.transaction(ctx, func(tx *ledgerTx) (value, error) {
		var err error
		scope, err = activeScope(tx, text(body["scope"]), true)
		if err != nil {
			return nil, err
		}
		identity := object(scope["identity"])
		if _, err = verify(proof, text(identity["public_key"])); err != nil {
			return nil, err
		}
		if body["generation"] != identity["generation"] {
			return nil, failure("relay_access_denied")
		}
		if peer != nil && !samePeer(peer, identity) {
			return nil, failure("relay_access_denied")
		}
		return nil, rememberNonce(ctx, tx, body)
	})
	return body, scope, err
}

func samePeer(peer, identity value) bool {
	return integer(peer["pid"]) && integer(peer["uid"]) &&
		number(peer["pid"]) == number(identity["pid"]) && number(peer["uid"]) == number(identity["uid"])
}

func rememberNonce(ctx context.Context, tx *ledgerTx, body value) error {
	if _, err := tx.conn.ExecContext(ctx, "DELETE FROM nonces WHERE issued<?", now()-600); err != nil {
		return err
	}
	result, err := tx.conn.ExecContext(ctx, "INSERT OR IGNORE INTO nonces VALUES(?,?,?,?)", body["scope"], body["generation"], body["nonce"], number(body["issued"]))
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err == nil && changed != 1 {
		return failure("relay_replayed")
	}
	return err
}

func validateProof(body value) error {
	if len(body) != 7 || number(body["version"]) != Version || object(body["payload"]) == nil {
		return failure("relay_access_denied")
	}
	for k, length := range map[string]int{"scope": 64, "generation": 32, "channel": 32, "nonce": 32} {
		if !hexID(text(body[k]), length) {
			return failure("relay_access_denied")
		}
	}
	if n := number(body["issued"]); n < now()-300 || n > now()+30 {
		return failure("relay_proof_expired")
	}
	return nil
}

func registration(registry string, scope value, name string) (localmcp.RegistryServer, error) {
	reg, err := localmcp.LoadRegistry(registry)
	if err != nil {
		return localmcp.RegistryServer{}, err
	}
	s, ok := reg.Servers[name]
	if !ok || object(scope["servers"])[name] != fingerprint(s) {
		return s, failure("relay_scope_changed")
	}
	return s, nil
}
func catalogID(scope value, name string) string {
	return digest([]any{scope["target"], name, object(scope["servers"])[name]})
}

func schemaReferences(v any) error {
	switch x := v.(type) {
	case map[string]any:
		if err := localSchemaReferences(x); err != nil {
			return err
		}
		for _, child := range x {
			if err := schemaReferences(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range x {
			if err := schemaReferences(child); err != nil {
				return err
			}
		}
	}
	return nil
}
func localSchemaReferences(v value) error {
	for _, k := range []string{"$ref", "$dynamicRef", "$recursiveRef"} {
		if ref, ok := v[k]; ok && !strings.HasPrefix(text(ref), "#") {
			return failure("relay_schema_unsupported")
		}
	}
	return nil
}
func compileSchema(v any) (*jsonschema.Schema, error) {
	if object(v) == nil {
		return nil, failure("relay_schema_unsupported")
	}
	if err := schemaReferences(v); err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("urn:nemocua:tool", v); err != nil {
		return nil, failure("relay_schema_unsupported")
	}
	s, err := c.Compile("urn:nemocua:tool")
	if err != nil {
		return nil, failure("relay_schema_unsupported")
	}
	return s, nil
}

func catalog(tx *ledgerTx, scope value, name string, tools []any, metadata value) error {
	schemas := value{}
	for _, v := range tools {
		t := object(v)
		n := text(t["name"])
		if n == "" || object(t["inputSchema"]) == nil {
			return failure("relay_schema_unsupported")
		}
		if _, err := compileSchema(t["inputSchema"]); err != nil {
			return err
		}
		schemas[n] = t["inputSchema"]
	}
	protocol := value{}
	for k, v := range metadata {
		if protocolKeys[k] {
			protocol[k] = v
		}
	}
	return tx.put("catalog", catalogID(scope, name), value{"tools": schemas, "protocol": protocol})
}

func callDescription(tx *ledgerTx, scope value, name, tool string, arguments any) (value, error) {
	cat, err := tx.get("catalog", catalogID(scope, name))
	if err != nil {
		return nil, err
	}
	if cat == nil {
		return nil, failure("relay_catalog_unavailable")
	}
	schema := object(cat["tools"])[tool]
	if schema == nil {
		return nil, failure("relay_catalog_changed")
	}
	validator, err := compileSchema(schema)
	if err != nil {
		return nil, err
	}
	if err = validator.Validate(arguments); err != nil {
		return nil, failure("relay_arguments_invalid")
	}
	return value{"server": name, "registration": object(scope["servers"])[name], "method": "tools/call", "server_tool": tool, "schema": digest([]any{schema, cat["protocol"]}), "arguments": digest(arguments)}, nil
}

func prepare(tx *ledgerTx, scopeID, requestID string, calls []any) (value, error) {
	scope, err := activeScope(tx, scopeID, true)
	if err != nil {
		return nil, err
	}
	if scope["kind"] != "task" || len(calls) < 1 || len(calls) > 64 || requestID == "" {
		return nil, failure("relay_access_denied")
	}
	aliases, err := catalogAliases(tx, scope)
	if err != nil {
		return nil, err
	}
	records := []any{}
	for _, item := range calls {
		call := object(item)
		pair, ok := aliases[text(call["tool"])]
		if !ok || !exactKeys(call, "call_id", "tool", "args", "step_id", "profile") || text(call["call_id"]) == "" {
			return nil, failure("relay_catalog_changed")
		}
		description, err := callDescription(tx, scope, pair[0], pair[1], call["args"])
		if err != nil {
			return nil, err
		}
		for k, v := range call {
			description[k] = v
		}
		records = append(records, description)
	}
	return prepareBatch(tx, scope, requestID, records)
}

func catalogAliases(tx *ledgerTx, scope value) (map[string][2]string, error) {
	aliases := map[string][2]string{}
	for name := range object(scope["servers"]) {
		cat, err := tx.get("catalog", catalogID(scope, name))
		if err != nil {
			return nil, err
		}
		for tool := range object(cat["tools"]) {
			alias := "mcp_" + name + "_" + tool
			if _, exists := aliases[alias]; exists {
				return nil, failure("relay_catalog_changed")
			}
			aliases[alias] = [2]string{name, tool}
		}
	}
	return aliases, nil
}
func exactKeys(v value, keys ...string) bool {
	if len(v) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := v[k]; !ok {
			return false
		}
	}
	return true
}

func prepareBatch(tx *ledgerTx, scope value, request string, calls []any) (value, error) {
	id := digest([]any{scope["target"], scope["task"], request})
	batch := value{"target": scope["target"], "task": scope["task"], "request": request, "calls": calls}
	old, err := tx.get("batch", id)
	if err != nil {
		return nil, err
	}
	if old != nil && !equal(old, batch) {
		return nil, failure("relay_approval_changed")
	}
	if err = tx.put("batch", id, batch); err != nil {
		return nil, err
	}
	for _, v := range calls {
		if err = prepareCall(tx, scope, request, object(v)); err != nil {
			return nil, err
		}
	}
	return value{"request_id": request, "call_count": len(calls)}, nil
}
func prepareCall(tx *ledgerTx, scope value, request string, call value) error {
	id := digest([]any{scope["target"], scope["task"], call["call_id"]})
	old, err := tx.get("call", id)
	if err != nil {
		return err
	}
	if old != nil {
		for k, v := range call {
			if !equal(old[k], v) {
				return failure("relay_approval_changed")
			}
		}
		return nil
	}
	record := copyValue(call)
	record["target"], record["task"], record["request"], record["state"], record["expires"] = scope["target"], scope["task"], request, "pending", now()+4*3600
	return tx.put("call", id, record)
}
