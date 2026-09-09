// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// newTestSupervisor creates a Supervisor with a temp PID file path.
func newTestSupervisor(t *testing.T) (*Supervisor, string) {
	t.Helper()
	dir := t.TempDir()
	pidPath := filepath.Join(dir, "router.pid")
	return &Supervisor{
		PIDPath:    pidPath,
		ListenAddr: ":19999",
	}, pidPath
}

func TestSupervisor_IsRunning_NoProxy(t *testing.T) {
	s, _ := newTestSupervisor(t)
	s.ListenAddr = ":19999"
	// Nothing is listening on :19999, so IsRunning should return false.
	if s.IsRunning() {
		t.Fatal("expected IsRunning to return false when nothing is listening")
	}
}

func TestSupervisor_IsRunning_WithHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	s, pidPath := newTestSupervisor(t)
	// Write current process PID so readPID would work if called.
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}
	s.healthURL = srv.URL + "/health"

	if !s.IsRunning() {
		t.Fatal("expected IsRunning to return true with healthy httptest server")
	}
}

func TestSupervisor_Stop_RemovesPIDFile(t *testing.T) {
	s, pidPath := newTestSupervisor(t)

	// Write a fake PID that is virtually guaranteed not to exist.
	fakePID := 99999999
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(fakePID)), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	// Stop should not return an error even when the process doesn't exist,
	// and it must remove the PID file.
	if err := s.Stop(); err != nil {
		t.Fatalf("Stop returned unexpected error: %v", err)
	}

	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatal("expected PID file to be removed after Stop")
	}
}

func TestSupervisor_Status_Healthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":    "ok",
				"routes":    3,
				"providers": 2,
				"uptime":    "1h30m",
			})
			return
		}
		if r.URL.Path == "/metrics" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(TelemetrySnapshot{
				Recent:       []RecentRequest{{Alias: "nemocua/planning", Model: "m", LatMS: 12, Status: "ok"}},
				RouteMetrics: map[string][]MetricSample{"nemocua/planning": {{ReqS: 1}}},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	s, pidPath := newTestSupervisor(t)
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}
	s.healthURL = srv.URL + "/health"

	info, err := s.Status()
	if err != nil {
		t.Fatalf("Status returned error: %v", err)
	}
	if !info.Healthy {
		t.Error("expected Healthy=true")
	}
	if len(info.Recent) != 1 || info.Recent[0].Alias != "nemocua/planning" {
		t.Errorf("expected telemetry recent carried through, got %#v", info.Recent)
	}
	if len(info.RouteMetrics["nemocua/planning"]) != 1 {
		t.Errorf("expected route metrics carried through, got %#v", info.RouteMetrics)
	}
	if info.RouteCount != 3 {
		t.Errorf("expected RouteCount=3, got %d", info.RouteCount)
	}
	if info.Providers != 2 {
		t.Errorf("expected Providers=2, got %d", info.Providers)
	}
	if info.Uptime != "1h30m" {
		t.Errorf("expected Uptime='1h30m', got %q", info.Uptime)
	}
	if info.PID != os.Getpid() {
		t.Errorf("expected PID=%d, got %d", os.Getpid(), info.PID)
	}
}

func TestSupervisor_Status_NotRunning(t *testing.T) {
	s, _ := newTestSupervisor(t)
	s.ListenAddr = ":19999"
	// No PID file, no server — Status should return healthy=false with no error.
	info, err := s.Status()
	if err != nil {
		t.Fatalf("Status returned unexpected error: %v", err)
	}
	if info.Healthy {
		t.Error("expected Healthy=false when daemon is not running")
	}
}

func TestSupervisor_ReadPID(t *testing.T) {
	s, pidPath := newTestSupervisor(t)
	if err := os.WriteFile(pidPath, []byte("12345"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}
	pid, err := s.readPID()
	if err != nil {
		t.Fatalf("readPID returned error: %v", err)
	}
	if pid != 12345 {
		t.Errorf("expected PID 12345, got %d", pid)
	}
}

func TestSupervisor_ReadPID_Missing(t *testing.T) {
	s := &Supervisor{PIDPath: "/tmp/nemocua-supervisor-test-nonexistent-pid-file.pid"}
	_, err := s.readPID()
	if err == nil {
		t.Fatal("expected error for missing PID file, got nil")
	}
}

// mockRuntime records openshell commands for verification.
type mockRuntime struct {
	mu       sync.Mutex
	commands [][]string
	failOn   string // if non-empty, return error when command contains this
}

func (m *mockRuntime) Run(_ context.Context, args ...string) (RuntimeResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.commands = append(m.commands, args)
	joined := strings.Join(args, " ")
	if m.failOn != "" && strings.Contains(joined, m.failOn) {
		return RuntimeResult{Stderr: "error: " + m.failOn}, fmt.Errorf("command failed: %s", m.failOn)
	}
	return RuntimeResult{Stdout: "ok"}, nil
}

func TestSupervisor_ConfigureOpenShell(t *testing.T) {
	rt := &mockRuntime{}
	s := &Supervisor{
		PublicURL: "http://host.openshell.internal:8090/v1",
		Runtime:   rt,
	}

	err := s.ConfigureOpenShell()
	if err != nil {
		t.Fatalf("configureOpenShell() error: %v", err)
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	if len(rt.commands) != 3 {
		t.Fatalf("expected 3 commands, got %d: %v", len(rt.commands), rt.commands)
	}

	cmd0 := strings.Join(rt.commands[0], " ")
	if !strings.Contains(cmd0, "settings set --global") || !strings.Contains(cmd0, "providers_v2_enabled --value true --yes") {
		t.Errorf("first command should enable provider-v2 inference, got: %s", cmd0)
	}

	// Second command: provider create
	cmd1 := strings.Join(rt.commands[1], " ")
	if !strings.Contains(cmd1, "provider create") {
		t.Errorf("first command should be provider create, got: %s", cmd1)
	}
	if !strings.Contains(cmd1, "nemocua-router") {
		t.Errorf("first command should mention nemocua-router, got: %s", cmd1)
	}
	if !strings.Contains(cmd1, "OPENAI_BASE_URL=http://host.openshell.internal:8090/v1") {
		t.Errorf("first command should set OPENAI_BASE_URL, got: %s", cmd1)
	}

	// Third command: inference set
	cmd2 := strings.Join(rt.commands[2], " ")
	if !strings.Contains(cmd2, "inference set") {
		t.Errorf("second command should be inference set, got: %s", cmd2)
	}
	if !strings.Contains(cmd2, "nemocua-router") {
		t.Errorf("second command should mention nemocua-router, got: %s", cmd2)
	}
}

func TestSupervisor_EnsureRunningReconfiguresOpenShellWhenAlreadyHealthy(t *testing.T) {
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","routes":1}`))
	}))
	defer health.Close()

	rt := &mockRuntime{}
	s := &Supervisor{
		Runtime:   rt,
		PublicURL: "http://host.openshell.internal:8090/v1",
		healthURL: health.URL,
	}
	if err := s.EnsureRunning(); err != nil {
		t.Fatalf("EnsureRunning() error = %v", err)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if len(rt.commands) != 3 {
		t.Fatalf("commands = %#v, want provider and inference configuration", rt.commands)
	}
}

func TestSupervisor_ConfigureOpenShell_ProviderAlreadyExists(t *testing.T) {
	rt := &mockRuntime{failOn: "already exists"}
	s := &Supervisor{
		PublicURL: "http://host.openshell.internal:8090/v1",
		Runtime:   rt,
	}

	// Should not fail — AlreadyExists is expected and tolerated.
	err := s.ConfigureOpenShell()
	if err != nil {
		t.Fatalf("configureOpenShell() should tolerate AlreadyExists, got: %v", err)
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	// All commands should still have been attempted.
	if len(rt.commands) != 3 {
		t.Fatalf("expected 3 commands, got %d", len(rt.commands))
	}
}

func TestSupervisor_ConfigureOpenShell_InferenceSetFails(t *testing.T) {
	rt := &mockRuntime{failOn: "inference set"}
	s := &Supervisor{
		PublicURL: "http://host.openshell.internal:8090/v1",
		Runtime:   rt,
	}

	err := s.ConfigureOpenShell()
	if err == nil {
		t.Fatal("expected error when inference set fails")
	}
	if !strings.Contains(err.Error(), "configure OpenShell inference") {
		t.Errorf("error should mention inference config, got: %v", err)
	}
}

func TestSupervisor_EnsureRunningWarnsAndContinuesWithoutManagedRuntime(t *testing.T) {
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","routes":1}`))
	}))
	defer health.Close()
	var warnings bytes.Buffer
	s := &Supervisor{
		PublicURL:          "http://host.openshell.internal:8090/v1",
		RuntimeUnavailable: errors.New("no NeMoCUA-managed gateway is configured"),
		WarningWriter:      &warnings,
		healthURL:          health.URL,
	}
	if err := s.EnsureRunning(); err != nil {
		t.Fatal(err)
	}
	want := "warning: OpenShell configuration skipped: no NeMoCUA-managed gateway is configured\n"
	if warnings.String() != want {
		t.Fatalf("warning = %q, want %q", warnings.String(), want)
	}
}

func TestSupervisor_EnsureRunningWarnsAndContinuesWhenOpenShellConfigurationFails(t *testing.T) {
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","routes":1}`))
	}))
	defer health.Close()

	var warnings bytes.Buffer
	s := &Supervisor{
		PublicURL:     "http://host.openshell.internal:8090/v1",
		Runtime:       &mockRuntime{failOn: "inference set"},
		WarningWriter: &warnings,
		healthURL:     health.URL,
	}
	if err := s.EnsureRunning(); err != nil {
		t.Fatalf("EnsureRunning() returned an error after the router was healthy: %v", err)
	}
	if got := warnings.String(); !strings.Contains(got, "OpenShell configuration failed; router remains running") ||
		!strings.Contains(got, "configure OpenShell inference") {
		t.Fatalf("warning = %q, want partial-success warning", got)
	}
}
