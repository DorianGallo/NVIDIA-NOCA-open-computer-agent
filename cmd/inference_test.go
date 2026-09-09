// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/managedgateway"
	"github.com/nvidia/nemocua-cli/internal/openshell"
	"github.com/nvidia/nemocua-cli/internal/router"
	"github.com/nvidia/nemocua-cli/internal/sandbox"
)

// seedRouterConfig points the config dir at a temp HOME and writes a router
// config containing the given routes plus a single "nvidia" provider.
func seedRouterConfig(t *testing.T, routes map[string]router.Route) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfgPath := filepath.Join(home, ".nemocua", "router.yaml")
	cfg := router.Config{
		Listen: ":8090",
		Providers: map[string]router.Provider{
			"nvidia": {Type: "nvidia", APIKeyEnv: "NVIDIA_API_KEY"},
		},
		Routes: routes,
	}
	if err := router.SaveConfig(cfgPath, cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	return cfgPath
}

// runRouteUpdate sets every flag on the package-global update command (so no
// stale value leaks between tests) and invokes it for oldAlias. Empty strings
// (and "0" for timeout) mean "leave unchanged".
func runRouteUpdate(t *testing.T, oldAlias, alias, provider, model, capability, timeout string) error {
	t.Helper()
	cmd := routerRouteUpdateCmd
	for name, value := range map[string]string{
		"alias":      alias,
		"provider":   provider,
		"model":      model,
		"capability": capability,
		"timeout":    timeout,
	} {
		if err := cmd.Flags().Set(name, value); err != nil {
			t.Fatalf("set --%s=%q: %v", name, value, err)
		}
	}
	return cmd.RunE(cmd, []string{oldAlias})
}

func TestRouterRouteUpdateAppliesCapability(t *testing.T) {
	cfgPath := seedRouterConfig(t, map[string]router.Route{
		"lumina/planning": {Provider: "nvidia", Model: "cua-vl-72b", Capability: router.CapabilityChat, Timeout: 60},
	})

	if err := runRouteUpdate(t, "lumina/planning", "lumina/planning", "nvidia", "cua-vl-72b", router.CapabilityParser, "90"); err != nil {
		t.Fatalf("route update RunE error = %v", err)
	}

	updated, err := router.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	route, ok := updated.Routes["lumina/planning"]
	if !ok {
		t.Fatal("route lumina/planning missing after update")
	}
	if route.Capability != router.CapabilityParser {
		t.Fatalf("route capability = %q, want %q", route.Capability, router.CapabilityParser)
	}
	if route.Timeout != 90 {
		t.Fatalf("route timeout = %d, want 90", route.Timeout)
	}
}

func TestRouterRouteUpdatePreservesUnspecifiedFields(t *testing.T) {
	cfgPath := seedRouterConfig(t, map[string]router.Route{
		"lumina/planning": {Provider: "nvidia", Model: "cua-vl-72b", Capability: router.CapabilityParser, Timeout: 60},
	})

	// Change only --timeout; everything else should be preserved.
	if err := runRouteUpdate(t, "lumina/planning", "", "", "", "", "120"); err != nil {
		t.Fatalf("route update RunE error = %v", err)
	}

	updated, err := router.LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	route, ok := updated.Routes["lumina/planning"]
	if !ok {
		t.Fatal("route lumina/planning missing after update")
	}
	if route.Provider != "nvidia" || route.Model != "cua-vl-72b" || route.Capability != router.CapabilityParser {
		t.Fatalf("unspecified fields changed: %+v", route)
	}
	if route.Timeout != 120 {
		t.Fatalf("route timeout = %d, want 120", route.Timeout)
	}
}

func TestRouterRouteUpdateInvalidProviderLeavesRouteIntact(t *testing.T) {
	original := router.Route{Provider: "nvidia", Model: "cua-vl-72b", Capability: router.CapabilityChat, Timeout: 60}
	cfgPath := seedRouterConfig(t, map[string]router.Route{
		"lumina/planning": original,
	})

	err := runRouteUpdate(t, "lumina/planning", "lumina/planning", "does-not-exist", "cua-vl-72b", router.CapabilityChat, "60")
	if err == nil {
		t.Fatal("expected error updating route with non-existent provider, got nil")
	}

	reloaded, loadErr := router.LoadConfig(cfgPath)
	if loadErr != nil {
		t.Fatalf("LoadConfig() error = %v", loadErr)
	}
	route, ok := reloaded.Routes["lumina/planning"]
	if !ok {
		t.Fatal("route lumina/planning was removed after a failed update")
	}
	if route != original {
		t.Fatalf("route mutated after failed update: got %+v, want %+v", route, original)
	}
}

func TestRouterRouteUpdateAliasCollisionIsRejected(t *testing.T) {
	routeA := router.Route{Provider: "nvidia", Model: "model-a", Capability: router.CapabilityChat, Timeout: 60}
	routeB := router.Route{Provider: "nvidia", Model: "model-b", Capability: router.CapabilityParser, Timeout: 90}
	cfgPath := seedRouterConfig(t, map[string]router.Route{
		"lumina/a": routeA,
		"lumina/b": routeB,
	})

	err := runRouteUpdate(t, "lumina/a", "lumina/b", "nvidia", "model-a", router.CapabilityChat, "60")
	if err == nil {
		t.Fatal("expected error renaming route onto an existing alias, got nil")
	}

	reloaded, loadErr := router.LoadConfig(cfgPath)
	if loadErr != nil {
		t.Fatalf("LoadConfig() error = %v", loadErr)
	}
	gotA, okA := reloaded.Routes["lumina/a"]
	if !okA || gotA != routeA {
		t.Fatalf("route lumina/a changed or removed after rejected rename: got %+v (present=%v), want %+v", gotA, okA, routeA)
	}
	gotB, okB := reloaded.Routes["lumina/b"]
	if !okB || gotB != routeB {
		t.Fatalf("route lumina/b clobbered after rejected rename: got %+v (present=%v), want %+v", gotB, okB, routeB)
	}
}

func TestRouterOpenShellConfigurationUsesManagedManifestScope(t *testing.T) {
	stubManagedGatewayManifest(t)
	originalResolve := resolveGatewayRuntime
	t.Cleanup(func() { resolveGatewayRuntime = originalResolve })
	fake := &fakeGatewayRuntime{}
	resolveGatewayRuntime = func(io.Writer) (gatewayRuntime, error) { return fake, nil }
	runtime, err := resolveManifestScopedCommandRuntime(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	sup := &router.Supervisor{
		PublicURL:    "http://host.openshell.internal:8090/v1",
		DefaultModel: "nemocua/planning",
		Runtime:      &openshellAdapter{rt: runtime},
	}
	if err := sup.ConfigureOpenShell(); err != nil {
		t.Fatal(err)
	}
	wantPrefix := []string{"--gateway", "nemocua-test", "--gateway-endpoint", "https://127.0.0.1:8080", "--workspace", "default"}
	if len(fake.argsHistory) != 3 {
		t.Fatalf("calls = %#v", fake.argsHistory)
	}
	for _, args := range fake.argsHistory {
		if len(args) < len(wantPrefix) || strings.Join(args[:len(wantPrefix)], "\x00") != strings.Join(wantPrefix, "\x00") {
			t.Fatalf("unscoped router configuration call = %#v", args)
		}
	}
}

func TestRouterProbeUsesManagedSandboxScope(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stubManagedGatewayManifest(t)
	if err := sandbox.NewStore(config.SandboxesPath()).UpsertSandbox(sandbox.Record{ID: "probe", Mode: "managed", Workspace: "other"}); err != nil {
		t.Fatal(err)
	}
	originalResolve, originalEnsure := resolveGatewayRuntime, ensureRouterRunningForProbe
	t.Cleanup(func() { resolveGatewayRuntime, ensureRouterRunningForProbe = originalResolve, originalEnsure })
	fake := &fakeGatewayRuntime{result: openshell.Result{Stdout: `{"pong":true}`}}
	resolveGatewayRuntime = func(io.Writer) (gatewayRuntime, error) { return fake, nil }
	ensured := false
	ensureRouterRunningForProbe = func(string) error { ensured = true; return nil }
	if err := routerProbeCmd.RunE(routerProbeCmd, []string{"probe"}); err != nil {
		t.Fatal(err)
	}
	if !ensured {
		t.Fatal("router was not ensured")
	}
	wantPrefix := []string{"--gateway", "nemocua-test", "--gateway-endpoint", "https://127.0.0.1:8080", "--workspace", "other", "sandbox", "exec"}
	if len(fake.args) < len(wantPrefix) || strings.Join(fake.args[:len(wantPrefix)], "\x00") != strings.Join(wantPrefix, "\x00") {
		t.Fatalf("probe args = %#v, want prefix %#v", fake.args, wantPrefix)
	}
}

func TestRouterProbeWaitsForSandboxInferenceBundleRefresh(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stubManagedGatewayManifest(t)
	if err := sandbox.NewStore(config.SandboxesPath()).UpsertSandbox(sandbox.Record{ID: "probe", Mode: "managed", Workspace: "default"}); err != nil {
		t.Fatal(err)
	}
	originalResolve, originalEnsure, originalDelay := resolveGatewayRuntime, ensureRouterRunningForProbe, routerProbeRetryDelay
	t.Cleanup(func() {
		resolveGatewayRuntime, ensureRouterRunningForProbe, routerProbeRetryDelay = originalResolve, originalEnsure, originalDelay
	})
	fake := &fakeGatewayRuntime{results: []openshell.Result{
		{Stdout: `{"error":"cluster inference is not configured"}`},
		{Stdout: `{"pong":true}`},
	}}
	resolveGatewayRuntime = func(io.Writer) (gatewayRuntime, error) { return fake, nil }
	ensureRouterRunningForProbe = func(string) error { return nil }
	routerProbeRetryDelay = 0

	if err := routerProbeCmd.RunE(routerProbeCmd, []string{"probe"}); err != nil {
		t.Fatal(err)
	}
	if len(fake.argsHistory) != 2 {
		t.Fatalf("probe attempts = %d, want 2", len(fake.argsHistory))
	}
}

func TestRouterProbeWaitsWhenInferenceBundlePendingIsReportedOnStderr(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stubManagedGatewayManifest(t)
	if err := sandbox.NewStore(config.SandboxesPath()).UpsertSandbox(sandbox.Record{ID: "probe", Mode: "managed", Workspace: "default"}); err != nil {
		t.Fatal(err)
	}
	originalResolve, originalEnsure, originalDelay := resolveGatewayRuntime, ensureRouterRunningForProbe, routerProbeRetryDelay
	t.Cleanup(func() {
		resolveGatewayRuntime, ensureRouterRunningForProbe, routerProbeRetryDelay = originalResolve, originalEnsure, originalDelay
	})
	fake := &fakeGatewayRuntime{
		results: []openshell.Result{
			{Stderr: "cluster inference is not configured"},
			{Stdout: `{"pong":true}`},
		},
		errs: []error{errors.New("sandbox exec failed"), nil},
	}
	resolveGatewayRuntime = func(io.Writer) (gatewayRuntime, error) { return fake, nil }
	ensureRouterRunningForProbe = func(string) error { return nil }
	routerProbeRetryDelay = 0

	if err := routerProbeCmd.RunE(routerProbeCmd, []string{"probe"}); err != nil {
		t.Fatal(err)
	}
	if len(fake.argsHistory) != 2 {
		t.Fatalf("probe attempts = %d, want 2", len(fake.argsHistory))
	}
}

func TestInferenceProbePendingIncludesReturnedError(t *testing.T) {
	if !inferenceProbePending(openshell.Result{}, errors.New("inference route bundle is empty")) {
		t.Fatal("pending inference error text was not classified as retryable")
	}
}

func TestRouterProbeRejectsBindingDriftBeforeStartingRouter(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stubManagedGatewayManifest(t)
	if err := sandbox.NewStore(config.SandboxesPath()).UpsertSandbox(sandbox.Record{ID: "probe", Mode: "managed", GatewayName: "external", GatewayEndpoint: "https://external"}); err != nil {
		t.Fatal(err)
	}
	originalResolve, originalEnsure := resolveGatewayRuntime, ensureRouterRunningForProbe
	t.Cleanup(func() { resolveGatewayRuntime, ensureRouterRunningForProbe = originalResolve, originalEnsure })
	resolveGatewayRuntime = func(io.Writer) (gatewayRuntime, error) {
		t.Fatal("binding drift must fail before runtime resolution")
		return nil, nil
	}
	ensured := false
	ensureRouterRunningForProbe = func(string) error { ensured = true; return nil }
	err := routerProbeCmd.RunE(routerProbeCmd, []string{"probe"})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("error = %v", err)
	}
	if ensured {
		t.Fatal("router was started before scope validation")
	}
}

func TestNewSupervisorKeepsRouterAvailableWhenManagedGatewayIsMissing(t *testing.T) {
	cfgPath := seedRouterConfig(t, map[string]router.Route{
		"nemocua/planning": {Provider: "nvidia", Model: "model", Capability: router.CapabilityChat, Timeout: 60},
	})
	cfg, err := router.LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg.PublicURL = "http://host.openshell.internal:8090/v1"
	if err := router.SaveConfig(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	originalResolve, originalLoad := resolveGatewayRuntime, loadGatewayManifest
	t.Cleanup(func() { resolveGatewayRuntime, loadGatewayManifest = originalResolve, originalLoad })
	loadGatewayManifest = func() (managedgateway.Manifest, error) {
		return managedgateway.Manifest{}, errors.New("invalid managed gateway manifest")
	}
	resolveGatewayRuntime = func(io.Writer) (gatewayRuntime, error) {
		t.Fatal("invalid manifest must fail before OpenShell resolution")
		return nil, nil
	}
	sup, err := newSupervisor(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if sup.Runtime != nil || sup.RuntimeUnavailable == nil || !strings.Contains(sup.RuntimeUnavailable.Error(), "invalid managed gateway manifest") || sup.WarningWriter == nil {
		t.Fatalf("supervisor runtime state = runtime:%T unavailable:%v writer:%T", sup.Runtime, sup.RuntimeUnavailable, sup.WarningWriter)
	}
}
