// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestSupervisorStatusStoppedWhenHealthUnavailable(t *testing.T) {
	s := Supervisor{ListenAddr: "127.0.0.1:1", PIDPath: filepath.Join(t.TempDir(), "confluence.pid")}
	info, err := s.Status()
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if info.Healthy {
		t.Fatalf("Healthy = true, want false")
	}
}

func TestSupervisorStatusHealthy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"ok","service":"nemocua-confluence-mcp"}`))
	}))
	defer srv.Close()

	pidPath := filepath.Join(t.TempDir(), "confluence.pid")
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}
	s := Supervisor{HealthURL: srv.URL + "/health", PIDPath: pidPath, ListenAddr: "127.0.0.1:8091"}
	info, err := s.Status()
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if !info.Healthy || info.PID != os.Getpid() {
		t.Fatalf("Status() = %+v", info)
	}
}

func TestSupervisorStatusUsesConfiguredListenAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"ok","service":"nemocua-confluence-mcp"}`))
	}))
	defer srv.Close()

	srvURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "confluence.yaml")
	if err := SaveConfig(cfgPath, Config{
		SiteURL:     "https://example.atlassian.net/wiki",
		Email:       "user@example.com",
		APIToken:    "secret-token",
		Listen:      srvURL.Host,
		ClientToken: "client-token",
	}); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}

	pidPath := filepath.Join(dir, "confluence.pid")
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}
	s := Supervisor{ConfigPath: cfgPath, PIDPath: pidPath, ListenAddr: "127.0.0.1:1"}
	info, err := s.Status()
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if !info.Healthy || info.Listen != srvURL.Host {
		t.Fatalf("Status() = %+v, want healthy with listen %q", info, srvURL.Host)
	}
}

func TestSupervisorHealthURLForListenNormalizesWildcardHosts(t *testing.T) {
	tests := map[string]string{
		":8091":        "http://127.0.0.1:8091/health",
		"0.0.0.0:8091": "http://127.0.0.1:8091/health",
		"[::]:8091":    "http://127.0.0.1:8091/health",
	}
	for listen, want := range tests {
		t.Run(listen, func(t *testing.T) {
			if got := healthURLForListen(listen); got != want {
				t.Fatalf("healthURLForListen(%q) = %q, want %q", listen, got, want)
			}
		})
	}
}

func TestSupervisorStopDoesNotSignalStalePID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"ok","service":"nemocua-confluence-mcp"}`))
	}))
	defer srv.Close()

	const stalePID = 11111
	const listenerPID = 22222
	pidPath := filepath.Join(t.TempDir(), "confluence.pid")
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(stalePID)), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	oldFind := findConfluenceListenerPID
	oldSignal := signalConfluenceProcess
	t.Cleanup(func() {
		findConfluenceListenerPID = oldFind
		signalConfluenceProcess = oldSignal
	})
	findConfluenceListenerPID = func(string) (int, error) {
		return listenerPID, nil
	}
	var signaled []int
	signalConfluenceProcess = func(pid int, sig syscall.Signal) error {
		if sig == syscall.SIGTERM {
			signaled = append(signaled, pid)
			return nil
		}
		return errors.New("process exited")
	}

	s := Supervisor{HealthURL: srv.URL + "/health", PIDPath: pidPath, ListenAddr: "127.0.0.1:8091"}
	if err := s.Stop(); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	for _, pid := range signaled {
		if pid == stalePID {
			t.Fatalf("Stop() signaled stale pid %d; signaled=%v", stalePID, signaled)
		}
	}
	if len(signaled) != 1 || signaled[0] != listenerPID {
		t.Fatalf("signaled = %v, want only verified listener pid %d", signaled, listenerPID)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("pid file still exists or stat failed: %v", err)
	}
}

func TestSupervisorStopPreservesPIDWhenHealthyListenerLookupFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"ok","service":"nemocua-confluence-mcp"}`))
	}))
	defer srv.Close()

	pidPath := filepath.Join(t.TempDir(), "confluence.pid")
	if err := os.WriteFile(pidPath, []byte("11111"), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	oldFind := findConfluenceListenerPID
	oldSignal := signalConfluenceProcess
	t.Cleanup(func() {
		findConfluenceListenerPID = oldFind
		signalConfluenceProcess = oldSignal
	})
	findConfluenceListenerPID = func(string) (int, error) {
		return 0, errors.New("lsof unavailable")
	}
	signalConfluenceProcess = func(pid int, sig syscall.Signal) error {
		t.Fatalf("signalConfluenceProcess called with pid=%d sig=%v", pid, sig)
		return nil
	}

	s := Supervisor{HealthURL: srv.URL + "/health", PIDPath: pidPath, ListenAddr: "127.0.0.1:8091"}
	if err := s.Stop(); err == nil {
		t.Fatal("Stop() error = nil, want listener lookup error")
	}
	if _, err := os.Stat(pidPath); err != nil {
		t.Fatalf("pid file was not preserved: %v", err)
	}
}

func TestSupervisorStopPreservesPIDWhenVerifiedKillFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"ok","service":"nemocua-confluence-mcp"}`))
	}))
	defer srv.Close()

	const pid = 22222
	pidPath := filepath.Join(t.TempDir(), "confluence.pid")
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	oldFind := findConfluenceListenerPID
	oldSignal := signalConfluenceProcess
	t.Cleanup(func() {
		findConfluenceListenerPID = oldFind
		signalConfluenceProcess = oldSignal
	})
	findConfluenceListenerPID = func(string) (int, error) {
		return pid, nil
	}
	signalConfluenceProcess = func(gotPID int, sig syscall.Signal) error {
		if gotPID != pid {
			t.Fatalf("signal pid = %d, want %d", gotPID, pid)
		}
		if sig == syscall.SIGTERM {
			return errors.New("permission denied")
		}
		return nil
	}

	s := Supervisor{HealthURL: srv.URL + "/health", PIDPath: pidPath, ListenAddr: "127.0.0.1:8091"}
	if err := s.Stop(); err == nil {
		t.Fatal("Stop() error = nil, want kill failure")
	}
	if _, err := os.Stat(pidPath); err != nil {
		t.Fatalf("pid file was not preserved: %v", err)
	}
}

func TestSupervisorStopPreservesLivePIDWhenHealthUnavailable(t *testing.T) {
	const pid = 22222
	pidPath := filepath.Join(t.TempDir(), "confluence.pid")
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		t.Fatalf("write pid: %v", err)
	}

	oldSignal := signalConfluenceProcess
	t.Cleanup(func() { signalConfluenceProcess = oldSignal })
	signalConfluenceProcess = func(gotPID int, sig syscall.Signal) error {
		if gotPID != pid || sig != syscall.Signal(0) {
			t.Fatalf("signalConfluenceProcess called with pid=%d sig=%v", gotPID, sig)
		}
		return nil
	}

	s := Supervisor{HealthURL: "http://127.0.0.1:1/health", PIDPath: pidPath, ListenAddr: "127.0.0.1:8091"}
	if err := s.Stop(); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if _, err := os.Stat(pidPath); err != nil {
		t.Fatalf("pid file was not preserved: %v", err)
	}
}

func TestSupervisorKillPIDReturnsFalseWhenSIGKILLFails(t *testing.T) {
	oldSignal := signalConfluenceProcess
	oldTimeout := confluenceProcessExitTimeout
	t.Cleanup(func() {
		signalConfluenceProcess = oldSignal
		confluenceProcessExitTimeout = oldTimeout
	})
	confluenceProcessExitTimeout = 0
	signalConfluenceProcess = func(_ int, sig syscall.Signal) error {
		if sig == syscall.SIGKILL {
			return errors.New("permission denied")
		}
		return nil
	}

	if (Supervisor{}).killPID(22222) {
		t.Fatal("killPID() = true, want false when SIGKILL fails")
	}
}

func TestSupervisorKillPIDReturnsFalseWhenProcessSurvivesSIGKILL(t *testing.T) {
	oldSignal := signalConfluenceProcess
	oldTimeout := confluenceProcessExitTimeout
	t.Cleanup(func() {
		signalConfluenceProcess = oldSignal
		confluenceProcessExitTimeout = oldTimeout
	})
	confluenceProcessExitTimeout = 0
	signalConfluenceProcess = func(_ int, _ syscall.Signal) error { return nil }

	if (Supervisor{}).killPID(22222) {
		t.Fatal("killPID() = true, want false while process remains alive")
	}
}

func TestSupervisorEnsureRunningRequiresConfig(t *testing.T) {
	s := Supervisor{ConfigPath: filepath.Join(t.TempDir(), "missing.yaml"), ListenAddr: "127.0.0.1:1"}
	err := s.EnsureRunning()
	if err == nil || !strings.Contains(err.Error(), "load Confluence MCP config") {
		t.Fatalf("EnsureRunning() error = %v, want config error", err)
	}
}
