// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nvidia/nemocua-cli/internal/openshell"
	"github.com/nvidia/nemocua-cli/internal/vm"
)

func TestLinkerLinkUpdatesRegistriesAndRewritesConfig(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "10.0.0.10"`},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	result, err := linker.Link(context.Background(), "sbx-1", "vm-alpha")
	if err != nil {
		t.Fatalf("Link() error = %v", err)
	}
	if result.Sandbox.LinkedVM != "vm-alpha" || result.Sandbox.LinkedVMHost != "10.0.0.10" {
		t.Fatalf("sandbox = %#v", result.Sandbox)
	}
	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if updatedSandbox.LinkedVM != "vm-alpha" || updatedSandbox.LinkedVMHost != "10.0.0.10" {
		t.Fatalf("updatedSandbox = %#v", updatedSandbox)
	}
	if updatedSandbox.LinkedAt.IsZero() {
		t.Fatalf("updatedSandbox.LinkedAt = %v, want link timestamp", updatedSandbox.LinkedAt)
	}
	if updatedSandbox.LastRefreshAt.IsZero() {
		t.Fatalf("updatedSandbox.LastRefreshAt = %v, want non-zero", updatedSandbox.LastRefreshAt)
	}
	if got := strings.Join(runtime.runArgs[1], " "); !strings.Contains(got, "/app/config/config.toml") || !strings.Contains(got, "10.0.0.10") || !strings.Contains(got, "[tool_servers]") {
		t.Fatalf("runtime args = %q", got)
	}
	if got := strings.Join(runtime.runArgs[1], " "); !strings.Contains(got, "auth_header") || !strings.Contains(got, "auth_token") || !strings.Contains(got, "token-alpha") {
		t.Fatalf("runtime args = %q, want auth config rewrite", got)
	}
	assertPolicyUpdateArgs(t, runtime.runArgs[2], []string{
		"policy", "update", "sbx-1",
		"--add-endpoint", "10.0.0.10:8000:read-write:rest",
		"--add-endpoint", "10.0.0.10:8001:read-write:rest",
		"--add-endpoint", "10.0.0.10:8002:read-write:rest",
		"--binary", "*",
		"--binary", "/usr/bin/bash*",
		"--binary", "/usr/bin/curl",
		"--binary", "/usr/bin/node*",
		"--binary", "/usr/bin/python*",
		"--binary", "/usr/local/bin/codex*",
		"--binary", "/usr/local/bin/lumina-*",
		"--binary", "/usr/local/bin/node*",
		"--binary", "/usr/local/bin/python*",
		"--binary", "/usr/local/bin/uvicorn*",
		"--binary", "/usr/local/lib/node_modules/@openai/codex/bin/codex.js",
		"--add-allow", "10.0.0.10:8000:GET:/**",
		"--add-allow", "10.0.0.10:8000:POST:/**",
		"--add-allow", "10.0.0.10:8000:DELETE:/**",
		"--add-allow", "10.0.0.10:8001:GET:/**",
		"--add-allow", "10.0.0.10:8001:POST:/**",
		"--add-allow", "10.0.0.10:8001:DELETE:/**",
		"--add-allow", "10.0.0.10:8002:GET:/**",
		"--add-allow", "10.0.0.10:8002:POST:/**",
		"--add-allow", "10.0.0.10:8002:DELETE:/**",
		"--wait",
	})
}

func TestLinkerLinkUploadsCAAndConfiguresHTTPSForTLSVM(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{runResult: openshell.Result{Stdout: `base_host = "10.0.0.20"`}}
	runtime.runFunc = func(args ...string) (openshell.Result, error) {
		if len(args) == 4 && args[0] == "policy" && args[1] == "get" && args[3] == "--base" {
			return policyCommandOutput(`version: 1
network_policies:
  computer:
    name: computer
    endpoints: [{host: 10.0.0.20, port: 8000, protocol: rest}]
    binaries: [{path: "*"}]
  browser:
    name: browser
    endpoints: [{host: 10.0.0.20, port: 8001, protocol: rest}]
    binaries: [{path: "*"}]
  terminal:
    name: terminal
    endpoints: [{host: 10.0.0.20, port: 8002, protocol: rest}]
    binaries: [{path: "*"}]
  unrelated:
    name: unrelated
    endpoints: [{host: example.com, port: 443}]
    binaries: [{path: /usr/bin/curl}]
`), nil
		}
		return openshell.Result{Stdout: `base_host = "10.0.0.20"`}, nil
	}
	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	caPath := vm.ServiceTLSCAPath("vm-tls")
	if err := os.MkdirAll(filepath.Dir(caPath), 0o700); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(caPath, []byte("CA"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-tls", DisplayName: "vm-tls", Address: "10.0.0.20", ServiceAuthToken: "token"}); err != nil {
		t.Fatalf("VM Upsert() error = %v", err)
	}
	if _, err := NewLinker(sandboxStore, vmStore, runtime).Link(context.Background(), "sbx-1", "vm-tls"); err != nil {
		t.Fatalf("Link() error = %v", err)
	}
	if got := strings.Join(runtime.runArgs[0], " "); !strings.Contains(got, "sandbox upload sbx-1") || !strings.Contains(got, caPath) || !strings.Contains(got, "/app/config/nemocua-service-ca.pem") {
		t.Fatalf("upload args = %q", got)
	}
	configArgs := strings.Join(runtime.runArgs[1], " ")
	for _, want := range []string{"browser_scheme", "https", "terminal_scheme", "nemocua-service-ca.pem"} {
		if !strings.Contains(configArgs, want) {
			t.Fatalf("config args missing %q: %s", want, configArgs)
		}
	}
	if len(runtime.policySetContents) != 1 {
		t.Fatalf("policy set contents = %#v, want one TLS policy update", runtime.policySetContents)
	}
	policy := runtime.policySetContents[0]
	if strings.Count(policy, "tls: skip") != 2 {
		t.Fatalf("TLS policy = %q, want tls: skip on browser and terminal", policy)
	}
	if !strings.Contains(policy, "example.com") {
		t.Fatalf("TLS policy = %q, want unrelated policy preserved", policy)
	}
}

func TestAddSandboxVMPolicyRollsBackEndpointsWhenTLSReconciliationFails(t *testing.T) {
	runtime := &fakeRuntime{}
	runtime.runFunc = func(args ...string) (openshell.Result, error) {
		if len(args) >= 2 && args[0] == "policy" && args[1] == "get" {
			return openshell.Result{}, errors.New("policy read failed")
		}
		return openshell.Result{}, nil
	}

	err := (&Linker{Runtime: runtime}).addSandboxVMPolicy(context.Background(), runtime, "sbx-1", "10.0.0.20")
	if err == nil || !strings.Contains(err.Error(), "policy read failed") {
		t.Fatalf("addSandboxVMPolicy() error = %v, want TLS policy read failure", err)
	}
	if len(runtime.runArgs) != 3 {
		t.Fatalf("runtime calls = %#v, want add, reconcile, and rollback", runtime.runArgs)
	}
	assertPolicyUpdateArgs(t, runtime.runArgs[2], []string{
		"policy", "update", "sbx-1",
		"--remove-endpoint", "10.0.0.20:8000",
		"--remove-endpoint", "10.0.0.20:8001",
		"--remove-endpoint", "10.0.0.20:8002",
		"--wait",
	})
}

func TestLinkerLinkPreservesOrBackfillsLinkedAtForExistingLink(t *testing.T) {
	for _, tc := range []struct {
		name       string
		existingAt time.Time
		wantSame   bool
	}{
		{name: "preserves existing link time", existingAt: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), wantSame: true},
		{name: "backfills missing link time", existingAt: time.Time{}, wantSame: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
			vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
			runtime := &fakeRuntime{
				runResult: openshell.Result{Stdout: `base_host = "10.0.0.10"`},
			}

			if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10", LinkedAt: tc.existingAt}); err != nil {
				t.Fatalf("UpsertSandbox() error = %v", err)
			}
			if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
				t.Fatalf("vm Upsert() error = %v", err)
			}

			linker := NewLinker(sandboxStore, vmStore, runtime)
			if _, err := linker.Link(context.Background(), "sbx-1", "vm-alpha"); err != nil {
				t.Fatalf("Link() error = %v", err)
			}

			updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
			if err != nil {
				t.Fatalf("GetSandbox() error = %v", err)
			}
			if tc.wantSame {
				if !updatedSandbox.LinkedAt.Equal(tc.existingAt) {
					t.Fatalf("LinkedAt = %v, want preserved %v", updatedSandbox.LinkedAt, tc.existingAt)
				}
				return
			}
			if updatedSandbox.LinkedAt.IsZero() {
				t.Fatalf("LinkedAt = %v, want backfilled timestamp", updatedSandbox.LinkedAt)
			}
		})
	}
}

func TestEnsureLinkedForTaskRepairsSandboxToolServersWithAuth(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "10.0.0.10"`},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	if _, err := linker.EnsureLinkedForTask("sbx-1"); err != nil {
		t.Fatalf("EnsureLinkedForTask() error = %v", err)
	}

	if len(runtime.runArgs) != 2 {
		t.Fatalf("runtime calls = %d, want CA upload and base_host repair", len(runtime.runArgs))
	}
	got := strings.Join(runtime.runArgs[1], " ")
	if !strings.Contains(got, "/app/config/config.toml") || !strings.Contains(got, "10.0.0.10") || !strings.Contains(got, "[tool_servers]") {
		t.Fatalf("runtime args = %q, want base_host rewrite to linked VM", got)
	}
	if !strings.Contains(got, "auth_header") || !strings.Contains(got, "auth_token") || !strings.Contains(got, "token-alpha") {
		t.Fatalf("runtime args = %q, want linked VM auth config rewrite", got)
	}
}

func TestEnsureLinkedForTaskRejectsMissingVMRecord(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{}
	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-missing", LinkedVMHost: "10.0.0.20"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}

	_, err := NewLinker(sandboxStore, vmStore, runtime).EnsureLinkedForTask("sbx-1")
	if err == nil || !strings.Contains(err.Error(), "missing from the local VM registry") || !strings.Contains(err.Error(), "re-add") || !strings.Contains(err.Error(), "relink") {
		t.Fatalf("EnsureLinkedForTask() error = %v, want re-add or relink guidance", err)
	}
	if len(runtime.runArgs) != 0 {
		t.Fatalf("runtime calls = %#v, want no sandbox config rewrite", runtime.runArgs)
	}
}

func TestLinkerLinkUpdatesLastRefreshAt(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "10.0.0.10"`},
	}
	before := time.Date(2026, 4, 22, 19, 0, 0, 0, time.UTC)
	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LastRefreshAt: before}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	result, err := linker.Link(context.Background(), "sbx-1", "vm-alpha")
	if err != nil {
		t.Fatalf("Link() error = %v", err)
	}
	if !result.Sandbox.LastRefreshAt.After(before) {
		t.Fatalf("LastRefreshAt = %v, want after %v", result.Sandbox.LastRefreshAt, before)
	}
}

func TestLinkerSuggestVMReturnsFirstUnlinkedOnly(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-2", LinkedVM: "vm-b", LinkedVMHost: "10.0.0.20"}); err != nil {
		t.Fatalf("sandbox UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-b", DisplayName: "vm-b", Address: "10.0.0.20"}); err != nil {
		t.Fatalf("vm-b Upsert() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-a", DisplayName: "vm-a", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm-a Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, &fakeRuntime{})
	suggestion, err := linker.SuggestVM()
	if err != nil {
		t.Fatalf("SuggestVM() error = %v", err)
	}
	if suggestion.VM.ID != "vm-a" {
		t.Fatalf("suggestion.VM.ID = %q, want vm-a", suggestion.VM.ID)
	}
}

func TestLinkerSuggestVMReturnsErrorWhenAllVMsOccupied(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-a", LinkedVMHost: "10.0.0.10"}); err != nil {
		t.Fatalf("sandbox UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-a", DisplayName: "vm-a", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm-a Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, &fakeRuntime{})
	_, err := linker.SuggestVM()
	if err == nil || !strings.Contains(err.Error(), "no available VMs") {
		t.Fatalf("err = %v", err)
	}
	if !IsSuggestVMUnavailable(err) {
		t.Fatalf("IsSuggestVMUnavailable(%v) = false, want true", err)
	}
}

func TestLinkerSuggestVMReturnsExpectedErrorWhenNoVMsRegistered(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))

	linker := NewLinker(sandboxStore, vmStore, &fakeRuntime{})
	_, err := linker.SuggestVM()
	if !errors.Is(err, ErrNoRegisteredVMs) {
		t.Fatalf("err = %v, want ErrNoRegisteredVMs", err)
	}
	if !IsSuggestVMUnavailable(err) {
		t.Fatalf("IsSuggestVMUnavailable(%v) = false, want true", err)
	}
}

func TestLinkerSuggestVMReturnsVMRegistryReadError(t *testing.T) {
	tempDir := t.TempDir()
	sandboxStore := NewStore(filepath.Join(tempDir, "sandboxes.yaml"))
	vmRegistryDir := filepath.Join(tempDir, "vms-as-dir")
	if err := os.Mkdir(vmRegistryDir, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	vmStore := vm.NewStore(vmRegistryDir)

	linker := NewLinker(sandboxStore, vmStore, &fakeRuntime{})
	_, err := linker.SuggestVM()
	if err == nil || !strings.Contains(err.Error(), "read vm registry") {
		t.Fatalf("err = %v, want read vm registry failure", err)
	}
	if IsSuggestVMUnavailable(err) {
		t.Fatalf("IsSuggestVMUnavailable(%v) = true, want false", err)
	}
}

func TestLinkerSuggestVMReturnsVMRegistryDecodeError(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmPath := filepath.Join(t.TempDir(), "vms.yaml")
	if err := os.WriteFile(vmPath, []byte(":\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vm.NewStore(vmPath), &fakeRuntime{})
	_, err := linker.SuggestVM()
	if err == nil || !strings.Contains(err.Error(), "decode vm registry") {
		t.Fatalf("err = %v, want decode vm registry failure", err)
	}
	if IsSuggestVMUnavailable(err) {
		t.Fatalf("IsSuggestVMUnavailable(%v) = true, want false", err)
	}
}

func TestLinkerSuggestVMReturnsSandboxRegistryReadError(t *testing.T) {
	tempDir := t.TempDir()
	sandboxRegistryDir := filepath.Join(tempDir, "sandboxes-as-dir")
	if err := os.Mkdir(sandboxRegistryDir, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	sandboxStore := NewStore(sandboxRegistryDir)

	vmStore := vm.NewStore(filepath.Join(tempDir, "vms.yaml"))
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-a", DisplayName: "vm-a", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, &fakeRuntime{})
	_, err := linker.SuggestVM()
	if err == nil || !strings.Contains(err.Error(), "read sandbox registry") {
		t.Fatalf("err = %v, want read sandbox registry failure", err)
	}
	if IsSuggestVMUnavailable(err) {
		t.Fatalf("IsSuggestVMUnavailable(%v) = true, want false", err)
	}
}

func TestLinkerSuggestVMReturnsSandboxRegistryDecodeError(t *testing.T) {
	tempDir := t.TempDir()
	sandboxPath := filepath.Join(tempDir, "sandboxes.yaml")
	if err := os.WriteFile(sandboxPath, []byte(":\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	vmStore := vm.NewStore(filepath.Join(tempDir, "vms.yaml"))
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-a", DisplayName: "vm-a", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(NewStore(sandboxPath), vmStore, &fakeRuntime{})
	_, err := linker.SuggestVM()
	if err == nil || !strings.Contains(err.Error(), "decode sandbox registry") {
		t.Fatalf("err = %v, want decode sandbox registry failure", err)
	}
	if IsSuggestVMUnavailable(err) {
		t.Fatalf("IsSuggestVMUnavailable(%v) = true, want false", err)
	}
}

func TestLinkerLinkRejectsVMAlreadyLinkedToAnotherSandbox(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "10.0.0.10"`},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-other", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10"}); err != nil {
		t.Fatalf("sandbox UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	_, err := linker.Link(context.Background(), "sbx-1", "vm-alpha")
	if err == nil || !strings.Contains(err.Error(), "already linked to sandbox sbx-other") {
		t.Fatalf("err = %v", err)
	}

	updatedSandbox, getErr := sandboxStore.GetSandbox("sbx-1")
	if getErr != nil {
		t.Fatalf("GetSandbox() error = %v", getErr)
	}
	if updatedSandbox.LinkedVM != "" || updatedSandbox.LinkedVMHost != "" {
		t.Fatalf("updatedSandbox = %#v, want unchanged", updatedSandbox)
	}
	if len(runtime.runArgs) != 0 {
		t.Fatalf("runtime.runArgs = %#v, want no sandbox exec on conflict", runtime.runArgs)
	}
}

func TestLinkerLinkRejectsUnknownVMWithoutRuntimeCalls(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	_, err := linker.Link(context.Background(), "sbx-1", "vm-missing")
	if err == nil || !strings.Contains(err.Error(), `vm "vm-missing" was not found`) {
		t.Fatalf("err = %v, want missing VM error", err)
	}
	if len(runtime.runArgs) != 0 {
		t.Fatalf("runtime.runArgs = %#v, want no OpenShell calls", runtime.runArgs)
	}
}

func TestLinkerLinkSameSandboxToSameVMIsIdempotent(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "10.0.0.10"`},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	result, err := linker.Link(context.Background(), "sbx-1", "vm-alpha")
	if err != nil {
		t.Fatalf("Link() error = %v", err)
	}
	if result.Sandbox.LinkedVM != "vm-alpha" || result.Sandbox.LinkedVMHost != "10.0.0.10" {
		t.Fatalf("result.Sandbox = %#v", result.Sandbox)
	}
	if len(runtime.runArgs) != 5 {
		t.Fatalf("runtime.runArgs len = %d, want CA upload, rewrite, policy add, policy read, and TLS update", len(runtime.runArgs))
	}
	assertPolicyUpdateArgs(t, runtime.runArgs[2], []string{
		"policy", "update", "sbx-1",
		"--add-endpoint", "10.0.0.10:8000:read-write:rest",
		"--add-endpoint", "10.0.0.10:8001:read-write:rest",
		"--add-endpoint", "10.0.0.10:8002:read-write:rest",
		"--binary", "*",
		"--binary", "/usr/bin/bash*",
		"--binary", "/usr/bin/curl",
		"--binary", "/usr/bin/node*",
		"--binary", "/usr/bin/python*",
		"--binary", "/usr/local/bin/codex*",
		"--binary", "/usr/local/bin/lumina-*",
		"--binary", "/usr/local/bin/node*",
		"--binary", "/usr/local/bin/python*",
		"--binary", "/usr/local/bin/uvicorn*",
		"--binary", "/usr/local/lib/node_modules/@openai/codex/bin/codex.js",
		"--add-allow", "10.0.0.10:8000:GET:/**",
		"--add-allow", "10.0.0.10:8000:POST:/**",
		"--add-allow", "10.0.0.10:8000:DELETE:/**",
		"--add-allow", "10.0.0.10:8001:GET:/**",
		"--add-allow", "10.0.0.10:8001:POST:/**",
		"--add-allow", "10.0.0.10:8001:DELETE:/**",
		"--add-allow", "10.0.0.10:8002:GET:/**",
		"--add-allow", "10.0.0.10:8002:POST:/**",
		"--add-allow", "10.0.0.10:8002:DELETE:/**",
		"--wait",
	})
}

func TestLinkerLinkRelinksSandboxToDifferentFreeVM(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "10.0.0.20"`},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm alpha Upsert() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-beta", DisplayName: "vm-beta", Address: "10.0.0.20", ServiceAuthToken: "token-beta"}); err != nil {
		t.Fatalf("vm beta Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	result, err := linker.Link(context.Background(), "sbx-1", "vm-beta")
	if err != nil {
		t.Fatalf("Link() error = %v", err)
	}
	if result.Sandbox.LinkedVM != "vm-beta" || result.Sandbox.LinkedVMHost != "10.0.0.20" {
		t.Fatalf("result.Sandbox = %#v", result.Sandbox)
	}
	assertPolicyUpdateArgs(t, runtime.runArgs[2], []string{
		"policy", "update", "sbx-1",
		"--add-endpoint", "10.0.0.20:8000:read-write:rest",
		"--add-endpoint", "10.0.0.20:8001:read-write:rest",
		"--add-endpoint", "10.0.0.20:8002:read-write:rest",
		"--binary", "*",
		"--binary", "/usr/bin/bash*",
		"--binary", "/usr/bin/curl",
		"--binary", "/usr/bin/node*",
		"--binary", "/usr/bin/python*",
		"--binary", "/usr/local/bin/codex*",
		"--binary", "/usr/local/bin/lumina-*",
		"--binary", "/usr/local/bin/node*",
		"--binary", "/usr/local/bin/python*",
		"--binary", "/usr/local/bin/uvicorn*",
		"--binary", "/usr/local/lib/node_modules/@openai/codex/bin/codex.js",
		"--add-allow", "10.0.0.20:8000:GET:/**",
		"--add-allow", "10.0.0.20:8000:POST:/**",
		"--add-allow", "10.0.0.20:8000:DELETE:/**",
		"--add-allow", "10.0.0.20:8001:GET:/**",
		"--add-allow", "10.0.0.20:8001:POST:/**",
		"--add-allow", "10.0.0.20:8001:DELETE:/**",
		"--add-allow", "10.0.0.20:8002:GET:/**",
		"--add-allow", "10.0.0.20:8002:POST:/**",
		"--add-allow", "10.0.0.20:8002:DELETE:/**",
		"--wait",
	})
	assertPolicyUpdateArgs(t, runtime.runArgs[5], []string{
		"policy", "update", "sbx-1",
		"--remove-endpoint", "10.0.0.10:8000",
		"--remove-endpoint", "10.0.0.10:8001",
		"--remove-endpoint", "10.0.0.10:8002",
		"--wait",
	})
}

func TestLinkerLinkRollsBackOnRewriteFailure(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{runErr: context.DeadlineExceeded}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	if _, err := linker.Link(context.Background(), "sbx-1", "vm-alpha"); err == nil {
		t.Fatal("Link() error = nil, want rewrite failure")
	}

	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if updatedSandbox.LinkedVM != "" || updatedSandbox.LinkedVMHost != "" {
		t.Fatalf("updatedSandbox = %#v, want rollback to unlinked", updatedSandbox)
	}
}

func TestLinkerLinkRollsBackOnPolicyUpdateFailure(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResults: []openshell.Result{
			{},
			{Stdout: `base_host = "10.0.0.10"`},
			{},
			{Stdout: `base_host = "services-vm"`},
		},
		runErrors: []error{
			nil,
			nil,
			context.DeadlineExceeded,
			nil,
		},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	if _, err := linker.Link(context.Background(), "sbx-1", "vm-alpha"); err == nil {
		t.Fatal("Link() error = nil, want policy update failure")
	}

	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if updatedSandbox.LinkedVM != "" || updatedSandbox.LinkedVMHost != "" {
		t.Fatalf("updatedSandbox = %#v, want rollback to unlinked", updatedSandbox)
	}
	if got := strings.Join(runtime.runArgs[3], " "); !strings.Contains(got, "services-vm") {
		t.Fatalf("rollback runtime args = %q, want services-vm restore", got)
	}
}

func TestLinkerRelinkRollsBackWhenOldPolicyRemovalFails(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	before := time.Date(2026, 4, 22, 19, 0, 0, 0, time.UTC)
	runtime := &fakeRuntime{}
	runtime.runFunc = func(args ...string) (openshell.Result, error) {
		joined := strings.Join(args, " ")
		if len(args) == 4 && args[0] == "policy" && args[1] == "get" && args[3] == "--base" {
			return policyCommandOutput(`version: 1
network_policies:
  new-browser:
    endpoints: [{host: 10.0.0.20, port: 8001, protocol: rest}, {host: 10.0.0.20, port: 8002, protocol: rest}]
  old-browser:
    endpoints: [{host: 10.0.0.10, port: 8001, protocol: rest}, {host: 10.0.0.10, port: 8002, protocol: rest}]
`), nil
		}
		if strings.Contains(joined, "--remove-endpoint 10.0.0.10:8000") {
			return openshell.Result{}, context.DeadlineExceeded
		}
		if strings.Contains(joined, "10.0.0.10") {
			return openshell.Result{Stdout: `base_host = "10.0.0.10"`}, nil
		}
		return openshell.Result{Stdout: `base_host = "10.0.0.20"`}, nil
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10", LastRefreshAt: before}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm alpha Upsert() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-beta", DisplayName: "vm-beta", Address: "10.0.0.20", ServiceAuthToken: "token-beta"}); err != nil {
		t.Fatalf("vm beta Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	if _, err := linker.Link(context.Background(), "sbx-1", "vm-beta"); err == nil {
		t.Fatal("Link() error = nil, want old policy removal failure")
	}

	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if updatedSandbox.LinkedVM != "vm-alpha" || updatedSandbox.LinkedVMHost != "10.0.0.10" {
		t.Fatalf("updatedSandbox = %#v, want rollback to old VM", updatedSandbox)
	}
	if !updatedSandbox.LastRefreshAt.Equal(before) {
		t.Fatalf("LastRefreshAt = %v, want %v", updatedSandbox.LastRefreshAt, before)
	}
	if got := strings.Join(runtime.runArgs[11], " "); !strings.Contains(got, "10.0.0.10") || !strings.Contains(got, "token-alpha") {
		t.Fatalf("rollback runtime args = %q, want old VM host and auth token restore", got)
	}
	assertPolicyUpdateArgs(t, runtime.runArgs[6], []string{
		"policy", "update", "sbx-1",
		"--remove-endpoint", "10.0.0.20:8000",
		"--remove-endpoint", "10.0.0.20:8001",
		"--remove-endpoint", "10.0.0.20:8002",
		"--wait",
	})
	assertPolicyUpdateArgs(t, runtime.runArgs[7], []string{
		"policy", "update", "sbx-1",
		"--add-endpoint", "10.0.0.10:8000:read-write:rest",
		"--add-endpoint", "10.0.0.10:8001:read-write:rest",
		"--add-endpoint", "10.0.0.10:8002:read-write:rest",
		"--binary", "*",
		"--binary", "/usr/bin/bash*",
		"--binary", "/usr/bin/curl",
		"--binary", "/usr/bin/node*",
		"--binary", "/usr/bin/python*",
		"--binary", "/usr/local/bin/codex*",
		"--binary", "/usr/local/bin/lumina-*",
		"--binary", "/usr/local/bin/node*",
		"--binary", "/usr/local/bin/python*",
		"--binary", "/usr/local/bin/uvicorn*",
		"--binary", "/usr/local/lib/node_modules/@openai/codex/bin/codex.js",
		"--add-allow", "10.0.0.10:8000:GET:/**",
		"--add-allow", "10.0.0.10:8000:POST:/**",
		"--add-allow", "10.0.0.10:8000:DELETE:/**",
		"--add-allow", "10.0.0.10:8001:GET:/**",
		"--add-allow", "10.0.0.10:8001:POST:/**",
		"--add-allow", "10.0.0.10:8001:DELETE:/**",
		"--add-allow", "10.0.0.10:8002:GET:/**",
		"--add-allow", "10.0.0.10:8002:POST:/**",
		"--add-allow", "10.0.0.10:8002:DELETE:/**",
		"--wait",
	})
}

func TestLinkerUnlinkRejectsAlreadyUnlinkedWithoutRuntimeCalls(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	_, err := linker.Unlink(context.Background(), "sbx-1")
	if err == nil || !strings.Contains(err.Error(), "sandbox sbx-1 is not linked to a VM") {
		t.Fatalf("err = %v, want not linked error", err)
	}
	if len(runtime.runArgs) != 0 {
		t.Fatalf("runtime.runArgs = %#v, want no OpenShell calls", runtime.runArgs)
	}
}

func TestLinkerUnlinkRejectsMissingLinkedVMWithoutRuntimeCalls(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-missing", LinkedVMHost: "10.0.0.10"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	_, err := linker.Unlink(context.Background(), "sbx-1")
	if err == nil || !strings.Contains(err.Error(), `vm "vm-missing" was not found`) {
		t.Fatalf("err = %v, want missing VM error", err)
	}
	if len(runtime.runArgs) != 0 {
		t.Fatalf("runtime.runArgs = %#v, want no OpenShell calls", runtime.runArgs)
	}
}

func TestLinkerUnlinkRestoresDefaultBaseHost(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "services-vm"`},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10"}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	result, err := linker.Unlink(context.Background(), "sbx-1")
	if err != nil {
		t.Fatalf("Unlink() error = %v", err)
	}
	if result.PreviousVM.ID != "vm-alpha" {
		t.Fatalf("PreviousVM = %#v", result.PreviousVM)
	}
	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if updatedSandbox.LinkedVM != "" || updatedSandbox.LinkedVMHost != "" {
		t.Fatalf("updatedSandbox = %#v", updatedSandbox)
	}
	if updatedSandbox.LastRefreshAt.IsZero() {
		t.Fatalf("updatedSandbox.LastRefreshAt = %v, want non-zero", updatedSandbox.LastRefreshAt)
	}
	if got := strings.Join(runtime.runArgs[0], " "); !strings.Contains(got, "services-vm") || !strings.Contains(got, "[tool_servers]") {
		t.Fatalf("runtime args = %q", got)
	}
	assertPolicyUpdateArgs(t, runtime.runArgs[1], []string{
		"policy", "update", "sbx-1",
		"--remove-endpoint", "10.0.0.10:8000",
		"--remove-endpoint", "10.0.0.10:8001",
		"--remove-endpoint", "10.0.0.10:8002",
		"--wait",
	})
}

func TestLinkerUnlinkUpdatesLastRefreshAt(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{
		runResult: openshell.Result{Stdout: `base_host = "services-vm"`},
	}
	before := time.Date(2026, 4, 22, 19, 0, 0, 0, time.UTC)
	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10", LastRefreshAt: before}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	result, err := linker.Unlink(context.Background(), "sbx-1")
	if err != nil {
		t.Fatalf("Unlink() error = %v", err)
	}
	if !result.Sandbox.LastRefreshAt.After(before) {
		t.Fatalf("LastRefreshAt = %v, want after %v", result.Sandbox.LastRefreshAt, before)
	}
}

func TestLinkerLinkRollbackRestoresLastRefreshAtOnRewriteFailure(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{runErr: context.DeadlineExceeded}
	before := time.Date(2026, 4, 22, 19, 0, 0, 0, time.UTC)

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LastRefreshAt: before}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	if _, err := linker.Link(context.Background(), "sbx-1", "vm-alpha"); err == nil {
		t.Fatal("Link() error = nil, want rewrite failure")
	}

	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if !updatedSandbox.LastRefreshAt.Equal(before) {
		t.Fatalf("LastRefreshAt = %v, want %v", updatedSandbox.LastRefreshAt, before)
	}
}

func TestLinkerUnlinkRollbackRestoresLastRefreshAtOnRewriteFailure(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	runtime := &fakeRuntime{runErr: context.DeadlineExceeded}
	before := time.Date(2026, 4, 22, 19, 0, 0, 0, time.UTC)

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10", LastRefreshAt: before}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	if _, err := linker.Unlink(context.Background(), "sbx-1"); err == nil {
		t.Fatal("Unlink() error = nil, want rewrite failure")
	}

	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if !updatedSandbox.LastRefreshAt.Equal(before) {
		t.Fatalf("LastRefreshAt = %v, want %v", updatedSandbox.LastRefreshAt, before)
	}
}

func TestLinkerUnlinkRollsBackOnPolicyUpdateFailure(t *testing.T) {
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	before := time.Date(2026, 4, 22, 19, 0, 0, 0, time.UTC)
	runtime := &fakeRuntime{
		runResults: []openshell.Result{
			{Stdout: `base_host = "services-vm"`},
			{},
			{},
			{Stdout: `base_host = "10.0.0.10"`},
		},
		runErrors: []error{
			nil,
			context.DeadlineExceeded,
			nil,
			nil,
		},
	}

	if err := sandboxStore.UpsertSandbox(Record{ID: "sbx-1", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10", LastRefreshAt: before}); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10", ServiceAuthToken: "token-alpha"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	linker := NewLinker(sandboxStore, vmStore, runtime)
	if _, err := linker.Unlink(context.Background(), "sbx-1"); err == nil {
		t.Fatal("Unlink() error = nil, want policy update failure")
	}

	updatedSandbox, err := sandboxStore.GetSandbox("sbx-1")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if updatedSandbox.LinkedVM != "vm-alpha" || updatedSandbox.LinkedVMHost != "10.0.0.10" {
		t.Fatalf("updatedSandbox = %#v, want rollback to linked VM", updatedSandbox)
	}
	if !updatedSandbox.LastRefreshAt.Equal(before) {
		t.Fatalf("LastRefreshAt = %v, want %v", updatedSandbox.LastRefreshAt, before)
	}
	if got := strings.Join(runtime.runArgs[3], " "); !strings.Contains(got, "10.0.0.10") || !strings.Contains(got, "token-alpha") {
		t.Fatalf("rollback runtime args = %q, want VM host and auth token restore", got)
	}
}

func TestLinkerLinkDoesNotUpdatePolicyWhileLocalMCPSyncHoldsLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	original := Record{ID: "sbx-serial-link"}
	if err := sandboxStore.UpsertSandbox(original); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	holderCtx, cancelHolder := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelHolder()
	syncRuntime := newBlockingSyncRuntime("registry removal")
	syncResult := make(chan error, 1)
	go func() {
		syncResult <- (&Manager{Runtime: syncRuntime}).SyncLocalMCP(holderCtx, "sbx-serial-link")
	}()
	select {
	case <-syncRuntime.entered:
	case err := <-syncResult:
		t.Fatalf("SyncLocalMCP() returned before registry removal: %v", err)
	case <-holderCtx.Done():
		t.Fatalf("SyncLocalMCP() did not reach registry removal: %v", holderCtx.Err())
	}

	linkRuntime := &countingLinkRuntime{}
	contenderCtx, cancelContender := context.WithTimeout(context.Background(), 50*time.Millisecond)
	_, err := NewLinker(sandboxStore, vmStore, linkRuntime).Link(contenderCtx, "sbx-serial-link", "vm-alpha")
	cancelContender()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Link() error = %v, want deadline exceeded", err)
	}
	if linkRuntime.calls != 0 {
		t.Fatalf("Link() runtime calls = %d, want 0", linkRuntime.calls)
	}
	got, err := sandboxStore.GetSandbox("sbx-serial-link")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if got != original {
		t.Fatalf("sandbox after blocked Link() = %#v, want %#v", got, original)
	}

	close(syncRuntime.release)
	select {
	case err := <-syncResult:
		if err != nil {
			t.Fatalf("SyncLocalMCP() error = %v", err)
		}
	case <-holderCtx.Done():
		t.Fatalf("SyncLocalMCP() did not finish: %v", holderCtx.Err())
	}
}

func TestLinkerUnlinkDoesNotUpdatePolicyWhileLocalMCPSyncHoldsLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	sandboxStore := NewStore(filepath.Join(t.TempDir(), "sandboxes.yaml"))
	vmStore := vm.NewStore(filepath.Join(t.TempDir(), "vms.yaml"))
	original := Record{ID: "sbx-serial-unlink", LinkedVM: "vm-alpha", LinkedVMHost: "10.0.0.10"}
	if err := sandboxStore.UpsertSandbox(original); err != nil {
		t.Fatalf("UpsertSandbox() error = %v", err)
	}
	if err := vmStore.Upsert(vm.Record{ServiceTransport: vm.ServiceTransportMixedTLS, ID: "vm-alpha", DisplayName: "vm-alpha", Address: "10.0.0.10"}); err != nil {
		t.Fatalf("vm Upsert() error = %v", err)
	}

	holderCtx, cancelHolder := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelHolder()
	syncRuntime := newBlockingSyncRuntime("policy read")
	syncResult := make(chan error, 1)
	go func() {
		syncResult <- (&Manager{Runtime: syncRuntime}).SyncLocalMCP(holderCtx, "sbx-serial-unlink")
	}()
	select {
	case <-syncRuntime.entered:
	case err := <-syncResult:
		t.Fatalf("SyncLocalMCP() returned before policy read: %v", err)
	case <-holderCtx.Done():
		t.Fatalf("SyncLocalMCP() did not reach policy read: %v", holderCtx.Err())
	}

	unlinkRuntime := &countingLinkRuntime{}
	contenderCtx, cancelContender := context.WithTimeout(context.Background(), 50*time.Millisecond)
	_, err := NewLinker(sandboxStore, vmStore, unlinkRuntime).Unlink(contenderCtx, "sbx-serial-unlink")
	cancelContender()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Unlink() error = %v, want deadline exceeded", err)
	}
	if unlinkRuntime.calls != 0 {
		t.Fatalf("Unlink() runtime calls = %d, want 0", unlinkRuntime.calls)
	}
	got, err := sandboxStore.GetSandbox("sbx-serial-unlink")
	if err != nil {
		t.Fatalf("GetSandbox() error = %v", err)
	}
	if got != original {
		t.Fatalf("sandbox after blocked Unlink() = %#v, want %#v", got, original)
	}

	close(syncRuntime.release)
	select {
	case err := <-syncResult:
		if err != nil {
			t.Fatalf("SyncLocalMCP() error = %v", err)
		}
	case <-holderCtx.Done():
		t.Fatalf("SyncLocalMCP() did not finish: %v", holderCtx.Err())
	}
}

func assertPolicyUpdateArgs(t *testing.T, got []string, want []string) {
	t.Helper()
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("policy update args = %#v, want %#v", got, want)
	}
}

type blockingSyncRuntime struct {
	blockStage string
	entered    chan struct{}
	release    chan struct{}
}

func newBlockingSyncRuntime(blockStage string) *blockingSyncRuntime {
	return &blockingSyncRuntime{
		blockStage: blockStage,
		entered:    make(chan struct{}, 1),
		release:    make(chan struct{}),
	}
}

func (r *blockingSyncRuntime) CurrentCompatibility() openshell.Compatibility {
	return openshell.Compatibility{}
}

func (r *blockingSyncRuntime) EnsureBinary(context.Context) (string, error) {
	return "", nil
}

func (r *blockingSyncRuntime) Run(ctx context.Context, args ...string) (openshell.Result, error) {
	stage := ""
	switch {
	case len(args) == 4 && args[0] == "policy" && args[1] == "get" && args[3] == "--base":
		stage = "policy read"
	case len(args) >= 2 && args[0] == "sandbox" && args[1] == "exec" && args[len(args)-2] == "-f":
		stage = "registry removal"
	default:
		return openshell.Result{}, fmt.Errorf("unexpected sync runtime call: %#v", args)
	}
	if stage == r.blockStage {
		r.entered <- struct{}{}
		select {
		case <-r.release:
		case <-ctx.Done():
			return openshell.Result{}, ctx.Err()
		}
	}
	if stage == "policy read" {
		return policyCommandOutput("version: 1\nnetwork_policies: {}\n"), nil
	}
	return openshell.Result{}, nil
}

type countingLinkRuntime struct {
	calls int
}

func (r *countingLinkRuntime) CurrentCompatibility() openshell.Compatibility {
	return openshell.Compatibility{}
}

func (r *countingLinkRuntime) EnsureBinary(context.Context) (string, error) {
	return "", nil
}

func (r *countingLinkRuntime) Run(_ context.Context, args ...string) (openshell.Result, error) {
	r.calls++
	if strings.Contains(strings.Join(args, " "), defaultToolServerBaseHost) {
		return openshell.Result{Stdout: `base_host = "services-vm"`}, nil
	}
	return openshell.Result{Stdout: `base_host = "10.0.0.10"`}, nil
}
