// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandbox

import (
	"strings"
	"testing"
)

func TestPatchSandboxVMTLSPolicyAddsSkipAndPreservesUnrelatedPolicy(t *testing.T) {
	input := []byte(`version: 1
filesystem_policy:
  include_workdir: true
network_policies:
  computer:
    name: computer
    endpoints: [{host: 10.0.0.20, port: 8000, protocol: rest}]
    binaries: [{path: "*"}]
  browser:
    name: browser
    endpoints: [{host: 10.0.0.20, port: 8001, protocol: rest}]
    binaries: [{path: /usr/local/bin/python*}]
  terminal:
    name: terminal
    endpoints: [{host: 10.0.0.20, port: 8002, protocol: rest}]
    binaries: [{path: /usr/local/bin/python*}]
  unrelated:
    name: unrelated
    endpoints: [{host: example.com, port: 443}]
    binaries: [{path: /usr/bin/curl}]
`)

	patched, changed, err := patchSandboxVMTLSPolicy(input, "10.0.0.20")
	if err != nil {
		t.Fatalf("patchSandboxVMTLSPolicy() error = %v", err)
	}
	if !changed {
		t.Fatal("patchSandboxVMTLSPolicy() changed = false, want true")
	}
	if got := strings.Count(string(patched), "tls: skip"); got != 2 {
		t.Fatalf("patched policy has %d tls: skip entries, want 2:\n%s", got, patched)
	}
	for _, want := range []string{"filesystem_policy:", "example.com", "port: 8000"} {
		if !strings.Contains(string(patched), want) {
			t.Fatalf("patched policy missing %q:\n%s", want, patched)
		}
	}

	second, changed, err := patchSandboxVMTLSPolicy(patched, "10.0.0.20")
	if err != nil {
		t.Fatalf("second patchSandboxVMTLSPolicy() error = %v", err)
	}
	if changed {
		t.Fatal("second patchSandboxVMTLSPolicy() changed = true, want idempotent false")
	}
	if string(second) != string(patched) {
		t.Fatal("idempotent patch changed policy bytes")
	}
}

func TestPatchSandboxVMTLSPolicyRequiresBothHTTPSServiceEndpoints(t *testing.T) {
	input := []byte(`version: 1
network_policies:
  browser:
    name: browser
    endpoints: [{host: 10.0.0.20, port: 8001, protocol: rest}]
    binaries: [{path: "*"}]
`)

	_, _, err := patchSandboxVMTLSPolicy(input, "10.0.0.20")
	if err == nil || !strings.Contains(err.Error(), "10.0.0.20:8002") {
		t.Fatalf("patchSandboxVMTLSPolicy() error = %v, want missing port 8002", err)
	}
}
