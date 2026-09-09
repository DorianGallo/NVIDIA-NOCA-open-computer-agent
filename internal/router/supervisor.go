// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Runtime is an optional interface for running openshell commands.
// When set on the Supervisor, EnsureRunning will automatically configure
// OpenShell's inference.local to point at the router.
type Runtime interface {
	Run(ctx context.Context, args ...string) (RuntimeResult, error)
}

// RuntimeResult captures stdout/stderr from a Runtime.Run call.
type RuntimeResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// Supervisor manages the lifecycle of the router daemon process.
type Supervisor struct {
	ConfigPath   string
	PIDPath      string
	ListenAddr   string
	PublicURL    string  // URL OpenShell should use to reach the router (e.g. http://host.openshell.internal:8090/v1)
	DefaultModel string  // default model alias for OpenShell inference config (e.g. nemocua/reasoning)
	LogPath      string  // path for daemon stdout/stderr (e.g. ~/.nemocua/router.log)
	Runtime      Runtime // optional; when set, EnsureRunning configures OpenShell
	// RuntimeUnavailable is a non-fatal managed-gateway resolution error.
	// EnsureRunning reports it through WarningWriter and skips configuration.
	RuntimeUnavailable error
	WarningWriter      io.Writer
	healthURL          string // override for testing
	healthOnce         sync.Once
	healthClient       *http.Client
}

// StatusInfo holds the current state of the router daemon.
type StatusInfo struct {
	Healthy       bool                      `json:"healthy"`
	PID           int                       `json:"pid"`
	ListenAddr    string                    `json:"listen"`
	RouteCount    int                       `json:"routes"`
	Providers     int                       `json:"providers"`
	Uptime        string                    `json:"uptime"`
	Metrics       []MetricSample            `json:"metrics"`
	Recent        []RecentRequest           `json:"recent"`
	RouteMetrics  map[string][]MetricSample `json:"route_metrics"`
	ProviderStats map[string]ProviderStat   `json:"provider_stats"`
}

// IsRunning returns true if the router daemon is reachable and healthy.
func (s *Supervisor) IsRunning() bool {
	resp, err := s.healthCheck()
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// Stop stops the router daemon. It tries the PID file first, then falls back
// to finding the process by health-checking the listen port. This handles
// processes started via go run, --foreground, or stale instances.
func (s *Supervisor) Stop() error {
	stopped := false

	// Try PID file first.
	if pid, err := s.readPID(); err == nil {
		_ = os.Remove(s.PIDPath)
		// Three checks before killing:
		// 1. PID still owns the LISTEN socket on our port (guards against PID reuse
		//    where the OS gave the same PID to an unrelated process)
		// 2. The listener responds to /health like the NeMoCUA router (guards against
		//    a different service reusing both the PID and the port)
		if listenerPID, findErr := s.findListenerPID(); findErr == nil && listenerPID == pid && s.isNeMoCUARouter() {
			stopped = s.killPID(pid)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read pid: %w", err)
	}

	// Fallback: no PID file, or PID didn't match. Check if our router is
	// listening on the port and kill it.
	if !stopped && s.isNeMoCUARouter() {
		if pid, err := s.findListenerPID(); err == nil && pid > 0 {
			s.killPID(pid)
		}
	}

	return nil
}

// killPID sends SIGTERM to a process and waits up to 5s for it to exit.
// Returns true if the process was found and signaled.
func (s *Supervisor) killPID(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}

	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return false
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := proc.Signal(syscall.Signal(0)); err != nil {
			return true // process exited
		}
		time.Sleep(100 * time.Millisecond)
	}

	// Force kill if still alive.
	_ = proc.Signal(syscall.SIGKILL)
	return true
}

// isNeMoCUARouter checks if the process on our port is actually the NeMoCUA
// router (not some other service). It hits /health and checks for the
// "routes" field which is unique to our router's health response.
func (s *Supervisor) isNeMoCUARouter() bool {
	resp, err := s.healthCheck()
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false
	}
	// Our router returns "status", "routes", "providers", "uptime".
	// Check for "routes" — unlikely to be returned by a random service.
	_, hasRoutes := body["routes"]
	_, hasStatus := body["status"]
	return hasRoutes && hasStatus
}

// findListenerPID finds the PID of the process with a LISTEN socket on the
// router's port. Uses lsof with -sTCP:LISTEN to exclude clients that happen
// to have connections involving this port number.
func (s *Supervisor) findListenerPID() (int, error) {
	// Extract port from listen address.
	port := s.ListenAddr
	if idx := strings.LastIndex(port, ":"); idx >= 0 {
		port = port[idx+1:]
	}

	// -t: terse (PIDs only), -i :port: match port, -sTCP:LISTEN: LISTEN state only.
	out, err := exec.Command("lsof", "-t", "-i", ":"+port, "-sTCP:LISTEN").Output()
	if err != nil {
		return 0, err
	}

	pidStr := strings.TrimSpace(string(out))
	if pidStr == "" {
		return 0, fmt.Errorf("no LISTEN process found on port %s", port)
	}

	// lsof may return multiple PIDs if multiple processes listen on the same
	// port (e.g. SO_REUSEPORT). Take the first.
	first := strings.Split(pidStr, "\n")[0]
	return strconv.Atoi(strings.TrimSpace(first))
}

// Status returns a StatusInfo describing the current state of the daemon.
func (s *Supervisor) Status() (StatusInfo, error) {
	pid, _ := s.readPID()

	info := StatusInfo{
		PID:        pid,
		ListenAddr: s.ListenAddr,
	}

	resp, err := s.healthCheck()
	if err != nil {
		return info, nil
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return info, nil
	}

	info.Healthy = true

	var body struct {
		Routes    int    `json:"routes"`
		Providers int    `json:"providers"`
		Uptime    string `json:"uptime"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err == nil {
		info.RouteCount = body.Routes
		info.Providers = body.Providers
		info.Uptime = body.Uptime
	}

	if snap, err := s.fetchMetrics(); err == nil {
		info.Metrics = snap.Metrics
		info.Recent = snap.Recent
		info.RouteMetrics = snap.RouteMetrics
		info.ProviderStats = snap.ProviderStats
	}

	return info, nil
}

func (s *Supervisor) fetchMetrics() (TelemetrySnapshot, error) {
	var snap TelemetrySnapshot
	resp, err := s.metricsClient().Get(s.metricsURL())
	if err != nil {
		return snap, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return snap, fmt.Errorf("metrics status %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&snap)
	return snap, err
}

func (s *Supervisor) metricsURL() string {
	if s.healthURL != "" {
		return strings.TrimSuffix(s.healthURL, "/health") + "/metrics"
	}
	port := s.ListenAddr
	if idx := strings.LastIndex(port, ":"); idx >= 0 {
		port = port[idx+1:]
	}
	return "http://localhost:" + port + "/metrics"
}

func (s *Supervisor) metricsClient() *http.Client {
	s.healthOnce.Do(func() {
		s.healthClient = &http.Client{Timeout: 500 * time.Millisecond}
	})
	return s.healthClient
}

// EnsureRunning starts the daemon if it is not already running.
// If the PID file exists but the process is not healthy, the stale PID file is
// removed before spawning a new process. After the proxy is healthy, it makes
// one best-effort attempt to point OpenShell's inference.local at the router.
// OpenShell configuration failures are warnings: a healthy router remains
// running and EnsureRunning still succeeds.
func (s *Supervisor) EnsureRunning() error {
	if s.IsRunning() {
		s.ConfigureOpenShellBestEffort()
		return nil
	}

	// Clean stale PID file if present.
	if _, err := os.Stat(s.PIDPath); err == nil {
		_ = os.Remove(s.PIDPath)
	}

	if err := s.spawn(); err != nil {
		return fmt.Errorf("spawn router: %w", err)
	}

	// Poll health endpoint for up to 3 seconds.
	deadline := time.Now().Add(3 * time.Second)
	healthy := false
	for time.Now().Before(deadline) {
		if s.IsRunning() {
			healthy = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !healthy {
		return fmt.Errorf("router did not become healthy within 3s")
	}

	// Configure OpenShell to route inference.local through the router.
	s.ConfigureOpenShellBestEffort()
	return nil
}

// ConfigureOpenShellBestEffort applies the optional OpenShell integration.
// Failure is reported through WarningWriter and is deliberately non-fatal so
// callers never receive a startup error after the router is already healthy.
func (s *Supervisor) ConfigureOpenShellBestEffort() {
	if s.PublicURL == "" {
		return
	}
	if s.Runtime == nil {
		if s.RuntimeUnavailable != nil {
			s.warnf("warning: OpenShell configuration skipped: %v\n", s.RuntimeUnavailable)
		}
		return
	}
	if err := s.ConfigureOpenShell(); err != nil {
		s.warnf("warning: OpenShell configuration failed; router remains running: %v\n", err)
	}
}

func (s *Supervisor) warnf(format string, args ...any) {
	if s.WarningWriter != nil {
		_, _ = fmt.Fprintf(s.WarningWriter, format, args...)
	}
}

// configureOpenShell registers the router as an OpenShell provider and sets
// inference.local to route through it. Both operations are idempotent.
func (s *Supervisor) ConfigureOpenShell() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Step 1: Enable the provider-v2 inference path used by sandbox-local
	// inference.local in OpenShell v0.0.106. This setting is idempotent.
	_, err := s.Runtime.Run(ctx,
		"settings", "set", "--global",
		"--key", "providers_v2_enabled",
		"--value", "true",
		"--yes",
	)
	if err != nil {
		return fmt.Errorf("enable OpenShell provider-v2 inference: %w", err)
	}

	// Step 2: Create the OpenShell provider (ignore AlreadyExists errors).
	_, err = s.Runtime.Run(ctx,
		"provider", "create",
		"--name", "nemocua-router",
		"--type", "openai",
		"--credential", "OPENAI_API_KEY=unused",
		"--config", "OPENAI_BASE_URL="+s.PublicURL,
	)
	if err != nil && !strings.Contains(err.Error(), "AlreadyExists") &&
		!strings.Contains(err.Error(), "already exists") {
		return fmt.Errorf("create OpenShell provider: %w", err)
	}

	// Step 3: Point inference.local at the router.
	// OpenShell requires a model and will force it on all requests.
	// Use the configured default alias so requests route correctly.
	model := s.DefaultModel
	if model == "" {
		model = "unused"
	}
	_, err = s.Runtime.Run(ctx,
		"inference", "set",
		"--provider", "nemocua-router",
		"--model", model,
		"--no-verify",
	)
	if err != nil {
		return fmt.Errorf("configure OpenShell inference: %w", err)
	}

	return nil
}

// spawn starts the router daemon as a detached child process and writes its
// PID to the PID file. Daemon stdout/stderr are redirected to LogPath so
// failures are diagnosable.
func (s *Supervisor) spawn() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}

	args := []string{exe, "_router-serve", "--router-config", s.ConfigPath}

	// Redirect daemon stdout/stderr to a log file for diagnostics.
	var logFile *os.File
	if s.LogPath != "" {
		if err := os.MkdirAll(filepath.Dir(s.LogPath), 0o755); err != nil {
			return fmt.Errorf("create log directory: %w", err)
		}
		logFile, err = os.OpenFile(s.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("open router log: %w", err)
		}
	}

	attr := &os.ProcAttr{
		Files: []*os.File{nil, logFile, logFile},
	}

	proc, err := os.StartProcess(exe, args, attr)
	if logFile != nil {
		_ = logFile.Close() // parent's copy; child inherits the FD
	}
	if err != nil {
		return fmt.Errorf("start process: %w", err)
	}

	if err := os.WriteFile(s.PIDPath, []byte(strconv.Itoa(proc.Pid)), 0o644); err != nil {
		return fmt.Errorf("write pid file: %w", err)
	}

	// Release so the child is fully detached.
	if err := proc.Release(); err != nil {
		return fmt.Errorf("release process: %w", err)
	}

	return nil
}

// readPID reads and parses the PID file.
func (s *Supervisor) readPID() (int, error) {
	data, err := os.ReadFile(s.PIDPath)
	if err != nil {
		return 0, fmt.Errorf("read pid file: %w", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0, fmt.Errorf("parse pid: %w", err)
	}
	return pid, nil
}

// healthCheck performs a GET request to the health endpoint.
func (s *Supervisor) healthCheck() (*http.Response, error) {
	url := s.healthURL
	if url == "" {
		// Extract port from ListenAddr (handles both ":8090" and "0.0.0.0:8090").
		port := s.ListenAddr
		if idx := strings.LastIndex(port, ":"); idx >= 0 {
			port = port[idx+1:]
		}
		url = "http://localhost:" + port + "/health"
	}
	s.healthOnce.Do(func() {
		s.healthClient = &http.Client{Timeout: 500 * time.Millisecond}
	})
	return s.healthClient.Get(url)
}
