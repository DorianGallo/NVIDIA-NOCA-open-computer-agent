// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"testing"

	"github.com/NVIDIA/NemoCUA/internal/localmcp"
	"go.yaml.in/yaml/v3"
)

func pythonVectors(t *testing.T) value {
	t.Helper()
	data, err := os.ReadFile("testdata/python-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return object(v)
}

func TestPythonSignaturesCanonicalNumbersAndUnicode(t *testing.T) {
	fixture := pythonVectors(t)
	seed, _ := base64.StdEncoding.DecodeString(text(fixture["seed"]))
	key := ed25519.NewKeyFromSeed(seed)
	for _, item := range array(fixture["vectors"]) {
		v := object(item)
		body := object(v["body"])
		b, err := canonical(body)
		if err != nil || string(b) != v["canonical"] {
			t.Fatalf("Python canonical mismatch: %s (%v)", b, err)
		}
		proof, err := sign(key, body)
		if err != nil {
			t.Fatal(err)
		}
		if !equal(proof, v["proof"]) {
			t.Fatal("Go and Python signatures differ")
		}
		if _, err := verify(object(v["proof"]), publicKey(key)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPythonFernetAndRegistrationFingerprints(t *testing.T) {
	fixture := pythonVectors(t)
	key, _ := base64.URLEncoding.DecodeString(text(fixture["fernet_key"]))
	plain, err := unseal(key, []byte(text(fixture["encrypted_record"])))
	if err != nil {
		t.Fatal(err)
	}
	v, err := decode(plain)
	if err != nil || !equal(v, fixture["record"]) {
		t.Fatal("Cannot read reference Python encrypted record")
	}
	for _, item := range array(fixture["registrations"]) {
		v := object(item)
		raw, _ := canonical(v["server"])
		var server localmcp.RegistryServer
		if err := yaml.Unmarshal(raw, &server); err != nil {
			t.Fatal(err)
		}
		if got := fingerprint(server); got != v["fingerprint"] {
			t.Fatalf("registration fingerprint mismatch: got %s want %s", got, v["fingerprint"])
		}
	}
}

func TestStrictJSONRejectsDuplicateKeysTrailingDataAndDepth(t *testing.T) {
	for _, invalid := range []string{`{"x":1,"x":2}`, `{"x":{"a":1,"a":2}}`, `{} {}`, `{"x":NaN}`, `{"x":Infinity}`} {
		if _, err := decode([]byte(invalid)); err == nil {
			t.Fatalf("Accepted ambiguous JSON: %s", invalid)
		}
	}
}

func TestFernetRejectsTamperedRecordsAndWrongKey(t *testing.T) {
	fixture := pythonVectors(t)
	key, _ := base64.URLEncoding.DecodeString(text(fixture["fernet_key"]))
	token, err := seal(key, []byte("private"))
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), token...)
	bad[len(bad)/2] ^= 1
	if _, err = unseal(key, bad); err == nil {
		t.Fatal("accepted modified ciphertext")
	}
	wrong := append([]byte(nil), key...)
	wrong[0] ^= 1
	if _, err = unseal(wrong, token); err == nil {
		t.Fatal("accepted wrong key")
	}
}
