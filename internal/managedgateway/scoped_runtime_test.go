// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package managedgateway

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/NVIDIA/NemoCUA/internal/openshell"
)

type recordingCommandRuntime struct {
	calls [][]string
}

func (r *recordingCommandRuntime) Run(_ context.Context, args ...string) (openshell.Result, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	return openshell.Result{Stdout: "ok"}, nil
}

func TestScopedRuntimeAddsManagedGatewayAndWorkspace(t *testing.T) {
	base := &recordingCommandRuntime{}
	runtime, err := NewScopedRuntime(base, Manifest{Name: "nemocua-owned", Endpoint: "https://127.0.0.1:18080"}, "other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Run(t.Context(), "sandbox", "get", "one"); err != nil {
		t.Fatal(err)
	}
	want := []string{"--gateway", "nemocua-owned", "--gateway-endpoint", "https://127.0.0.1:18080", "--workspace", "other", "sandbox", "get", "one"}
	if !reflect.DeepEqual(base.calls, [][]string{want}) {
		t.Fatalf("calls = %#v, want %#v", base.calls, [][]string{want})
	}
}

func TestScopedRuntimePreservesWorkloadScopeArguments(t *testing.T) {
	base := &recordingCommandRuntime{}
	runtime, err := NewScopedRuntime(base, Manifest{Name: "nemocua-owned", Endpoint: "https://127.0.0.1:18080"}, "default")
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"sandbox", "exec", "one", "--", "tool", "--workspace", "workload-dir", "--gateway=workload-gateway", "--gateway-endpoint", "http://workload"}
	if _, err := runtime.Run(t.Context(), args...); err != nil {
		t.Fatal(err)
	}
	want := append([]string{"--gateway", "nemocua-owned", "--gateway-endpoint", "https://127.0.0.1:18080", "--workspace", "default"}, args...)
	if !reflect.DeepEqual(base.calls[0], want) {
		t.Fatalf("workload arguments changed: got %q, want %q", base.calls[0], want)
	}
}

func TestScopedRuntimeDeduplicatesMatchingExplicitScope(t *testing.T) {
	base := &recordingCommandRuntime{}
	runtime, err := NewScopedRuntime(base, Manifest{Name: "nemocua-owned", Endpoint: "https://127.0.0.1:18080"}, "default")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Run(t.Context(),
		"--gateway", "nemocua-owned",
		"--gateway-endpoint", "https://127.0.0.1:18080",
		"--workspace", "default",
		"--gateway", "nemocua-owned",
		"--gateway-endpoint", "https://127.0.0.1:18080",
		"sandbox", "list",
	); err != nil {
		t.Fatal(err)
	}
	want := []string{"--gateway", "nemocua-owned", "--gateway-endpoint", "https://127.0.0.1:18080", "--workspace", "default", "sandbox", "list"}
	if !reflect.DeepEqual(base.calls[0], want) {
		t.Fatalf("call = %#v, want %#v", base.calls[0], want)
	}
}

func TestScopedRuntimeConsumesMatchingInlineScope(t *testing.T) {
	base := &recordingCommandRuntime{}
	runtime, err := NewScopedRuntime(base, Manifest{Name: "nemocua-owned", Endpoint: "https://127.0.0.1:18080"}, "default")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Run(t.Context(),
		"--gateway=nemocua-owned",
		"--gateway-endpoint=https://127.0.0.1:18080",
		"--workspace=default",
		"--workspace-label=keep",
		"sandbox", "list",
	); err != nil {
		t.Fatal(err)
	}
	want := []string{"--gateway", "nemocua-owned", "--gateway-endpoint", "https://127.0.0.1:18080", "--workspace", "default", "--workspace-label=keep", "sandbox", "list"}
	if !reflect.DeepEqual(base.calls[0], want) {
		t.Fatalf("call = %#v, want %#v", base.calls[0], want)
	}
}

func TestScopedRuntimeRejectsConflictingOrIncompleteScope(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "incomplete", args: []string{"--gateway", "nemocua-owned", "status"}, want: "incomplete gateway scope"},
		{name: "empty inline", args: []string{"--gateway=", "status"}, want: "requires a non-empty value"},
		{name: "external", args: []string{"--gateway", "external", "--gateway-endpoint", "https://external", "status"}, want: "conflicts with the managed manifest"},
		{name: "workspace", args: []string{"--workspace", "other", "sandbox", "list"}, want: "conflicts with the managed sandbox record"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := &recordingCommandRuntime{}
			runtime, err := NewScopedRuntime(base, Manifest{Name: "nemocua-owned", Endpoint: "https://127.0.0.1:18080"}, "default")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := runtime.Run(t.Context(), tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run() error = %v, want %q", err, tc.want)
			}
			if len(base.calls) != 0 {
				t.Fatalf("base runtime was called: %#v", base.calls)
			}
		})
	}
}
