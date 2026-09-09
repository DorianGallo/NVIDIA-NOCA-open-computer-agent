// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Supervisor struct {
	ConfigPath string
	PIDPath    string
	LogPath    string
	ListenAddr string
	HealthURL  string
}

type StatusInfo struct {
	Healthy    bool   `json:"healthy"`
	PID        int    `json:"pid"`
	Listen     string `json:"listen"`
	PublicURL  string `json:"public_url,omitempty"`
	SiteURL    string `json:"site_url,omitempty"`
	Configured bool   `json:"configured"`
}

var findConfluenceListenerPID = defaultFindConfluenceListenerPID

var signalConfluenceProcess = func(pid int, sig syscall.Signal) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Signal(sig)
}

var (
	confluenceProcessExitTimeout = 5 * time.Second
	confluenceProcessPollDelay   = 100 * time.Millisecond
)

func (s Supervisor) IsRunning() bool {
	info, _ := s.Status()
	return info.Healthy
}

func (s Supervisor) Status() (StatusInfo, error) {
	info := StatusInfo{Listen: s.ListenAddr}

	if strings.TrimSpace(s.ConfigPath) != "" {
		if _, statErr := os.Stat(s.ConfigPath); statErr == nil {
			cfg, cfgErr := LoadConfig(s.ConfigPath)
			if cfgErr == nil {
				info.Listen = cfg.Listen
				info.PublicURL = cfg.PublicURL
				info.SiteURL = cfg.SiteURL
				info.Configured = cfg.SiteURL != "" && cfg.Email != "" && cfg.APIToken != ""
			}
		}
	}
	if info.Listen == "" {
		info.Listen = DefaultListen
	}

	if pid, err := s.readPID(); err == nil {
		info.PID = pid
	}

	healthURL := s.healthURL()
	if s.HealthURL == "" {
		healthURL = healthURLForListen(info.Listen)
	}
	resp, err := httpClient().Get(healthURL)
	if err != nil {
		return info, nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return info, nil
	}

	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return info, nil
	}
	info.Healthy = body["service"] == "nemocua-confluence-mcp"
	return info, nil
}

func (s Supervisor) EnsureRunning() error {
	cfg, err := s.loadSetupConfig()
	if err != nil {
		return err
	}
	s.ListenAddr = cfg.Listen

	if s.IsRunning() {
		return nil
	}

	if _, err := os.Stat(s.PIDPath); err == nil {
		_ = os.Remove(s.PIDPath)
	}

	if err := s.spawn(); err != nil {
		return err
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s.IsRunning() {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("confluence MCP server did not become healthy within 3s")
}

func (s Supervisor) Stop() error {
	pid, err := s.readPID()
	hasPID := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if !s.isConfluenceMCP() {
		if hasPID && !isConfluenceProcessRunning(pid) {
			if err := os.Remove(s.PIDPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove stopped Confluence MCP pid file: %w", err)
			}
		}
		return nil
	}

	listenerPID, err := s.findListenerPID()
	if err != nil {
		return fmt.Errorf("find Confluence MCP listener pid: %w", err)
	}
	if listenerPID <= 0 {
		return fmt.Errorf("find Confluence MCP listener pid: invalid pid %d", listenerPID)
	}

	if !s.killPID(listenerPID) {
		return fmt.Errorf("stop Confluence MCP process %d", listenerPID)
	}

	if hasPID {
		_ = os.Remove(s.PIDPath)
	}

	return nil
}

func (s Supervisor) killPID(pid int) bool {
	if err := signalConfluenceProcess(pid, syscall.SIGTERM); err != nil {
		return false
	}

	if waitForConfluenceProcessExit(pid) {
		return true
	}
	if err := signalConfluenceProcess(pid, syscall.SIGKILL); err != nil {
		return false
	}
	return waitForConfluenceProcessExit(pid)
}

func waitForConfluenceProcessExit(pid int) bool {
	deadline := time.Now().Add(confluenceProcessExitTimeout)
	for {
		if !isConfluenceProcessRunning(pid) {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(confluenceProcessPollDelay)
	}
}

func isConfluenceProcessRunning(pid int) bool {
	err := signalConfluenceProcess(pid, syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

func (s Supervisor) isConfluenceMCP() bool {
	info, _ := s.Status()
	return info.Healthy
}

func (s Supervisor) findListenerPID() (int, error) {
	return findConfluenceListenerPID(s.effectiveListen())
}

func (s Supervisor) spawn() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}
	if strings.TrimSpace(s.LogPath) == "" {
		return fmt.Errorf("confluence MCP log path is required")
	}
	if err := os.MkdirAll(filepath.Dir(s.LogPath), 0o755); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}
	logFile, err := os.OpenFile(s.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open Confluence MCP log: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.PIDPath), 0o755); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("create pid directory: %w", err)
	}

	args := []string{exe, "_mcp-confluence-serve", "--mcp-confluence-config", s.ConfigPath}
	proc, err := os.StartProcess(exe, args, &os.ProcAttr{Files: []*os.File{nil, logFile, logFile}})
	_ = logFile.Close()
	if err != nil {
		return fmt.Errorf("start Confluence MCP process: %w", err)
	}

	if err := os.WriteFile(s.PIDPath, []byte(strconv.Itoa(proc.Pid)), 0o644); err != nil {
		cleanupSpawnedProcess(proc)
		return fmt.Errorf("write Confluence MCP pid file: %w", err)
	}
	if err := proc.Release(); err != nil {
		_ = os.Remove(s.PIDPath)
		cleanupSpawnedProcess(proc)
		return fmt.Errorf("release Confluence MCP process: %w", err)
	}
	return nil
}

func (s Supervisor) readPID() (int, error) {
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

func (s Supervisor) healthURL() string {
	if s.HealthURL != "" {
		return s.HealthURL
	}
	return healthURLForListen(s.ListenAddr)
}

func healthURLForListen(addr string) string {
	if addr == "" {
		addr = DefaultListen
	}
	return "http://" + probeHostPort(addr) + "/health"
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 500 * time.Millisecond}
}

func RunForeground(ctx context.Context, cfgPath string) error {
	cfg, err := loadSetupConfig(cfgPath)
	if err != nil {
		return err
	}

	client := NewClient(cfg, nil)
	server := &http.Server{Addr: cfg.Listen, Handler: NewHandler(cfg, client)}
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

func (s Supervisor) loadSetupConfig() (Config, error) {
	return loadSetupConfig(s.ConfigPath)
}

func loadSetupConfig(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Config{}, fmt.Errorf("load Confluence MCP config: config path is required")
	}
	if _, err := os.Stat(path); err != nil {
		return Config{}, fmt.Errorf("load Confluence MCP config: %w", err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		return Config{}, fmt.Errorf("load Confluence MCP config: %w", err)
	}
	if err := cfg.ValidateForSetup(); err != nil {
		return Config{}, fmt.Errorf("load Confluence MCP config: %w", err)
	}
	return cfg, nil
}

func (s Supervisor) effectiveListen() string {
	listen := s.ListenAddr
	if strings.TrimSpace(s.ConfigPath) != "" {
		if _, statErr := os.Stat(s.ConfigPath); statErr == nil {
			if cfg, err := LoadConfig(s.ConfigPath); err == nil {
				listen = cfg.Listen
			}
		}
	}
	if strings.TrimSpace(listen) == "" {
		return DefaultListen
	}
	return listen
}

func defaultFindConfluenceListenerPID(listen string) (int, error) {
	port, err := listenPort(listen)
	if err != nil {
		return 0, err
	}
	out, err := exec.Command("lsof", "-t", "-i", ":"+port, "-sTCP:LISTEN").Output()
	if err != nil {
		return 0, err
	}

	pidStr := strings.TrimSpace(string(out))
	if pidStr == "" {
		return 0, fmt.Errorf("no LISTEN process found on port %s", port)
	}
	first := strings.Split(pidStr, "\n")[0]
	return strconv.Atoi(strings.TrimSpace(first))
}

func listenPort(listen string) (string, error) {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		listen = DefaultListen
	}
	if _, port, err := net.SplitHostPort(listen); err == nil {
		return port, nil
	}
	if strings.HasPrefix(listen, ":") && len(listen) > 1 {
		return listen[1:], nil
	}
	if isPort(listen) {
		return listen, nil
	}
	if idx := strings.LastIndex(listen, ":"); idx >= 0 && idx < len(listen)-1 {
		return listen[idx+1:], nil
	}
	return "", fmt.Errorf("extract listen port from %q", listen)
}

func probeHostPort(listen string) string {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		listen = DefaultListen
	}

	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		switch {
		case strings.HasPrefix(listen, ":") && len(listen) > 1:
			host, port = "", listen[1:]
		case isPort(listen):
			host, port = "", listen
		default:
			return listen
		}
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func isPort(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func cleanupSpawnedProcess(proc *os.Process) {
	if proc == nil {
		return
	}
	_ = proc.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		_, _ = proc.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		_ = proc.Kill()
		<-done
	}
}
