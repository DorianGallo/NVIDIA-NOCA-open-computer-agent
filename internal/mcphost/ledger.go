// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // Pure-Go driver keeps release builds CGO-free.
)

type ledger struct {
	db     *sql.DB
	key    []byte
	signer ed25519.PrivateKey
}
type ledgerTx struct {
	conn *sql.Conn
	key  []byte
	ctx  context.Context
}

func openLedger(ctx context.Context, registry string) (*ledger, error) {
	dir, err := registryDirectory(registry)
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "relay-control")
	key, err := loadKey(ctx, dir)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "authorization.sqlite3")
	if err = ensureLedgerFiles(path); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "_pragma=busy_timeout(10000)&_pragma=secure_delete(ON)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &ledger{db: db, key: key}
	_, err = s.transaction(ctx, s.initialize)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func ensureLedgerFiles(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err == nil {
		if err = f.Close(); err != nil {
			return err
		}
	} else if !os.IsExist(err) {
		return err
	}
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		if err := checkPrivate(path+suffix, false); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (s *ledger) initialize(tx *ledgerTx) (value, error) {
	for _, statement := range []string{
		"CREATE TABLE IF NOT EXISTS records(kind TEXT, id TEXT, payload BLOB, PRIMARY KEY(kind,id))",
		"CREATE TABLE IF NOT EXISTS nonces(scope TEXT, generation TEXT, nonce TEXT, issued REAL, PRIMARY KEY(scope,generation,nonce))",
	} {
		if _, err := tx.conn.ExecContext(tx.ctx, statement); err != nil {
			return nil, err
		}
	}
	v, err := tx.get("meta", "signing-key")
	if err != nil {
		return nil, err
	}
	if v == nil {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		v = value{"key": base64.StdEncoding.EncodeToString(key.Seed())}
		if err = tx.put("meta", "signing-key", v); err != nil {
			return nil, err
		}
	}
	seed, err := base64.StdEncoding.Strict().DecodeString(text(v["key"]))
	if err != nil || len(seed) != 32 {
		return nil, failure("relay_store_corrupt")
	}
	s.signer = ed25519.NewKeyFromSeed(seed)
	return nil, nil
}

func (s *ledger) transaction(ctx context.Context, fn func(*ledgerTx) (value, error)) (value, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return nil, err
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "ROLLBACK") }() // No-op after a successful commit.
	v, err := fn(&ledgerTx{conn: conn, key: s.key, ctx: ctx})
	if err != nil {
		return nil, err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return v, err
}

func (t *ledgerTx) get(kind, id string) (value, error) {
	var encrypted []byte
	err := t.conn.QueryRowContext(t.ctx, "SELECT payload FROM records WHERE kind=? AND id=?", kind, id).Scan(&encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return t.unpack(kind, id, encrypted)
}
func (t *ledgerTx) unpack(kind, id string, encrypted []byte) (value, error) {
	plain, err := unseal(t.key, encrypted)
	if err != nil {
		return nil, err
	}
	v, err := decode(plain)
	record := object(v)
	if err != nil || record["kind"] != kind || record["id"] != id || object(record["value"]) == nil {
		return nil, failure("relay_store_corrupt")
	}
	return object(record["value"]), nil
}
func (t *ledgerTx) put(kind, id string, v value) error {
	b, err := canonical(value{"kind": kind, "id": id, "value": v})
	if err != nil {
		return err
	}
	b, err = seal(t.key, b)
	if err != nil {
		return err
	}
	_, err = t.conn.ExecContext(t.ctx, "INSERT OR REPLACE INTO records VALUES(?,?,?)", kind, id, b)
	return err
}
func (t *ledgerTx) remove(kind, id string) error {
	_, err := t.conn.ExecContext(t.ctx, "DELETE FROM records WHERE kind=? AND id=?", kind, id)
	return err
}
func (t *ledgerTx) rows(kind string) (map[string]value, error) {
	rows, err := t.conn.QueryContext(t.ctx, "SELECT id,payload FROM records WHERE kind=?", kind)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := map[string]value{}
	for rows.Next() {
		var id string
		var payload []byte
		if err = rows.Scan(&id, &payload); err != nil {
			return nil, err
		}
		v, err := t.unpack(kind, id, payload)
		if err != nil {
			return nil, err
		}
		result[id] = v
	}
	return result, rows.Err()
}
func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }
func activeScope(t *ledgerTx, id string, bound bool) (value, error) {
	scope, err := t.get("scope", id)
	if err != nil {
		return nil, err
	}
	if scope == nil || scope["revoked"] == true || number(scope["expires"]) < now() {
		return nil, failure("relay_access_denied")
	}
	relay, err := t.get("relay", text(scope["target"]))
	if err != nil {
		return nil, err
	}
	if relay == nil || number(relay["expires"]) < now() || relay["epoch"] != scope["epoch"] {
		return nil, failure("relay_unavailable")
	}
	if bound && object(scope["identity"]) == nil {
		return nil, failure("relay_not_bound")
	}
	return scope, nil
}
