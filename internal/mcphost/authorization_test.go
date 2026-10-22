// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/NVIDIA/NemoCUA/internal/localmcp"
)

type hostFixture struct {
	ledger            *ledger
	registry, scopeID string
	scope             value
	runtime           ed25519.PrivateKey
}

func fixtureDirectory(t *testing.T) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func setupHost(t *testing.T) hostFixture {
	return setupHostServer(t, localmcp.RegistryServer{URL: "http://localhost/mcp", ExecutionHost: "host"})
}
func setupHostServer(t *testing.T, server localmcp.RegistryServer) hostFixture {
	t.Helper()
	registry := filepath.Join(fixtureDirectory(t), "servers.yaml")
	if err := localmcp.SaveRegistry(registry, localmcp.Registry{Servers: map[string]localmcp.RegistryServer{"math": server}}); err != nil {
		t.Fatal(err)
	}
	s, err := openLedger(t.Context(), registry)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.db.Close() })
	if _, err := s.relayStart(t.Context(), "sandbox", "instance", []string{"math"}); err != nil {
		t.Fatal(err)
	}
	response, err := s.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		return s.createScope(tx, registry, value{"target": "sandbox", "task": "task"})
	})
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	id := text(response["scope"])
	identity := value{"scope": id, "pid": 123, "uid": 10002, "public_key": publicKey(key), "generation": identifier()}
	_, err = s.transaction(t.Context(), func(tx *ledgerTx) (value, error) { return bindIdentity(tx, identity) })
	if err != nil {
		t.Fatal(err)
	}
	var scope value
	_, err = s.transaction(t.Context(), func(tx *ledgerTx) (value, error) { scope, err = activeScope(tx, id, true); return nil, err })
	if err != nil {
		t.Fatal(err)
	}
	return hostFixture{s, registry, id, scope, key}
}

func (f hostFixture) proof(t *testing.T, payload value) value {
	t.Helper()
	body := value{"version": Version, "scope": f.scopeID, "generation": object(f.scope["identity"])["generation"], "channel": identifier(), "nonce": identifier(), "issued": now(), "payload": payload}
	p, err := sign(f.runtime, body)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func (f hostFixture) transaction(t *testing.T, fn func(*ledgerTx) (value, error)) value {
	t.Helper()
	v, err := f.ledger.transaction(t.Context(), fn)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAuthenticateBindsPeerGenerationAndRejectsReplay(t *testing.T) {
	f := setupHost(t)
	proof := f.proof(t, value{"op": "open"})
	peer := value{"pid": 123, "uid": 10002}
	if _, _, err := f.ledger.authenticate(t.Context(), proof, peer); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ledger.authenticate(t.Context(), proof, peer); errorCode(err) != "mcp_relay_replayed" {
		t.Fatalf("replay: %v", err)
	}
	proof = f.proof(t, value{"op": "open"})
	if _, _, err := f.ledger.authenticate(t.Context(), proof, value{"pid": 124, "uid": 10002}); err == nil {
		t.Fatal("accepted another process")
	}
	body := object(proof["body"])
	body["generation"] = identifier()
	proof, _ = sign(f.runtime, body)
	if _, _, err := f.ledger.authenticate(t.Context(), proof, peer); err == nil {
		t.Fatal("accepted another generation")
	}
	body["generation"] = object(f.scope["identity"])["generation"]
	body["issued"] = now() - 301
	proof, _ = sign(f.runtime, body)
	if _, _, err := f.ledger.authenticate(t.Context(), proof, peer); errorCode(err) != "mcp_relay_proof_expired" {
		t.Fatalf("expiry: %v", err)
	}
}

func prepareApprovedCall(t *testing.T, f hostFixture) value {
	t.Helper()
	schema := value{"type": "object", "properties": value{"a": value{"type": "integer"}}, "required": []any{"a"}, "additionalProperties": false}
	call := value{"call_id": "logical-call", "tool": "mcp_math_add", "args": value{"a": 42}, "step_id": "step", "profile": "executor"}
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		return nil, catalog(tx, f.scope, "math", []any{value{"name": "add", "inputSchema": schema}}, nil)
	})
	f.transaction(t, func(tx *ledgerTx) (value, error) { return prepare(tx, f.scopeID, "approval", []any{call}) })
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		return decide(tx, value{"target": "sandbox", "task": "task", "request_id": "approval", "decision": "approve", "calls": []any{call}})
	})
	return call
}
func callMessage(args any) value {
	return value{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": value{"name": "add", "arguments": args, "_meta": value{"nemocua.relay": value{"call_id": "logical-call"}}}}
}

func TestApprovalBindsArgumentsAndMetadataAndCannotRearm(t *testing.T) {
	f := setupHost(t)
	call := prepareApprovedCall(t, f)
	_, err := f.ledger.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		_, e := authorize(tx, f.scopeID, f.scope, "math", callMessage(value{"a": 99}))
		return nil, e
	})
	if errorCode(err) != "mcp_relay_approval_required" {
		t.Fatalf("altered args: %v", err)
	}
	message := callMessage(call["args"])
	object(object(message["params"])["_meta"])["custom"] = "unexpected"
	_, err = f.ledger.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		_, e := authorize(tx, f.scopeID, f.scope, "math", message)
		return nil, e
	})
	if err == nil {
		t.Fatal("accepted unapproved metadata")
	}
	var dispatched dispatch
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		var e error
		dispatched, e = authorize(tx, f.scopeID, f.scope, "math", callMessage(call["args"]))
		return nil, e
	})
	if err := f.ledger.outcome(t.Context(), dispatched.key, value{"jsonrpc": "2.0", "id": 1, "result": value{"content": []any{}}}); err != nil {
		t.Fatal(err)
	}
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		return decide(tx, value{"target": "sandbox", "task": "task", "request_id": "approval", "decision": "approve", "calls": []any{call}})
	})
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		d, e := authorize(tx, f.scopeID, f.scope, "math", callMessage(call["args"]))
		if d.saved == nil {
			t.Error("completed call lost cached result")
		}
		return nil, e
	})
}

func TestConcurrentClaimDispatchesOnlyOnceAndCrashDoesNotRetry(t *testing.T) {
	f := setupHost(t)
	call := prepareApprovedCall(t, f)
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.ledger.transaction(context.Background(), func(tx *ledgerTx) (value, error) {
				_, e := authorize(tx, f.scopeID, f.scope, "math", callMessage(call["args"]))
				return nil, e
			})
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if errorCode(err) != "mcp_relay_outcome_unknown" {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("dispatched %d times", successes)
	}
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		relay, e := tx.get("relay", "sandbox")
		if e != nil {
			return nil, e
		}
		relay["expires"] = 0
		return nil, tx.put("relay", "sandbox", relay)
	})
	if _, err := f.ledger.relayStart(t.Context(), "sandbox", "instance", []string{"math"}); err != nil {
		t.Fatal(err)
	}
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		rows, e := tx.rows("call")
		for _, r := range rows {
			if r["state"] != "unknown" {
				t.Error("ambiguous dispatch was rearmed")
			}
		}
		return nil, e
	})
}

func TestSchemasNeverFetchExternalReferences(t *testing.T) {
	for _, schema := range []value{{"$ref": "https://example.com/secret"}, {"properties": value{"a": value{"$ref": "file:///etc/passwd"}}}, {"$dynamicRef": "https://example.com"}} {
		if _, err := compileSchema(schema); errorCode(err) != "mcp_relay_schema_unsupported" {
			t.Fatalf("external schema accepted: %v", err)
		}
	}
}

func TestExistingPythonLedgerAndPrivateFileChecks(t *testing.T) {
	fixture := pythonVectors(t)
	dir := fixtureDirectory(t)
	registry := filepath.Join(dir, "servers.yaml")
	control := filepath.Join(dir, "relay-control")
	if err := os.Mkdir(control, 0o700); err != nil {
		t.Fatal(err)
	}
	key, err := protectKey([]byte(text(fixture["fernet_key"])))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(control, "key"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(control, "authorization.sqlite3")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE records(kind TEXT,id TEXT,payload BLOB,PRIMARY KEY(kind,id)); INSERT INTO records VALUES('meta','signing-key',?)", []byte(text(fixture["encrypted_record"])))
	_ = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := openLedger(t.Context(), registry)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.db.Close()
	seed, _ := base64.StdEncoding.DecodeString(text(fixture["seed"]))
	if !equal(s.signer.Seed(), seed) {
		t.Fatal("changed Python signing key")
	}
	if runtime.GOOS == "windows" {
		return // Windows uses a DACL and DPAPI instead of POSIX mode bits.
	}
	if err := os.Chmod(filepath.Join(control, "key"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := openLedger(t.Context(), registry); err == nil {
		t.Fatal("accepted public key-file permissions")
	}
}

func TestTaskConsentKeepsPerCallValidationAndNoReplay(t *testing.T) {
	f := setupHost(t)
	// Establish a catalog but no manually approved calls.
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		scope, err := tx.get("scope", f.scopeID)
		if err != nil {
			return nil, err
		}
		scope["approve_tools"] = true
		if err = tx.put("scope", f.scopeID, scope); err != nil {
			return nil, err
		}
		return nil, catalog(tx, f.scope, "math", []any{value{"name": "add", "inputSchema": value{"type": "object", "properties": value{"a": value{"type": "integer"}}, "required": []any{"a"}}}}, nil)
	})
	var first dispatch
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		var err error
		first, err = authorize(tx, f.scopeID, f.scope, "math", callMessage(value{"a": 42}))
		return nil, err
	})
	if first.key == "" {
		t.Fatal("missing audited claim")
	}
	_, err := f.ledger.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		_, err := authorize(tx, f.scopeID, f.scope, "math", callMessage(value{"a": 42}))
		return nil, err
	})
	if errorCode(err) != "mcp_relay_outcome_unknown" {
		t.Fatalf("replayed in-flight call: %v", err)
	}
	response := value{"jsonrpc": "2.0", "id": 1, "result": value{}}
	if err := f.ledger.outcome(t.Context(), first.key, response); err != nil {
		t.Fatal(err)
	}
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		d, err := authorize(tx, f.scopeID, f.scope, "math", callMessage(value{"a": 42}))
		if d.saved == nil {
			t.Error("completed result not reused")
		}
		return nil, err
	})
	_, err = f.ledger.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		_, err := authorize(tx, f.scopeID, f.scope, "math", callMessage(value{"a": 43}))
		return nil, err
	})
	if errorCode(err) != "mcp_relay_approval_required" {
		t.Fatalf("call ID reused with new args: %v", err)
	}
	invalid := callMessage(value{"a": "bad"})
	object(object(invalid["params"])["_meta"])["nemocua.relay"] = value{"call_id": "new"}
	_, err = f.ledger.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		_, err := authorize(tx, f.scopeID, f.scope, "math", invalid)
		return nil, err
	})
	if errorCode(err) != "mcp_relay_arguments_invalid" {
		t.Fatalf("invalid schema accepted: %v", err)
	}
}

func TestTaskConsentDefaultsOffAndCannotBeEscalatedOnResume(t *testing.T) {
	f := setupHost(t)
	f.transaction(t, func(tx *ledgerTx) (value, error) {
		return nil, catalog(tx, f.scope, "math", []any{value{"name": "add", "inputSchema": value{"type": "object"}}}, nil)
	})
	_, err := f.ledger.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		_, err := authorize(tx, f.scopeID, f.scope, "math", callMessage(value{}))
		return nil, err
	})
	if errorCode(err) != "mcp_relay_approval_required" {
		t.Fatalf("default approved: %v", err)
	}
	_, err = f.ledger.transaction(t.Context(), func(tx *ledgerTx) (value, error) {
		return f.ledger.createScope(tx, f.registry, value{"target": "sandbox", "task": "task", "approve_tools": true})
	})
	if errorCode(err) != "mcp_relay_scope_changed" {
		t.Fatalf("resume escalated: %v", err)
	}
	for _, task := range []string{"auto", "other"} {
		r := value{"target": "sandbox", "task": task}
		if task == "auto" {
			r["approve_tools"] = true
		}
		out := f.transaction(t, func(tx *ledgerTx) (value, error) { return f.ledger.createScope(tx, f.registry, r) })
		if out["approve_tools"] != (task == "auto") {
			t.Fatalf("task policy: %v", out)
		}
		delete(r, "approve_tools")
		resumed := f.transaction(t, func(tx *ledgerTx) (value, error) { return f.ledger.createScope(tx, f.registry, r) })
		if resumed["approve_tools"] != (task == "auto") {
			t.Fatalf("policy lost on resume: %v", resumed)
		}
	}
}
