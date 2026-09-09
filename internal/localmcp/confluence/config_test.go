// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigApplyDefaults(t *testing.T) {
	cfg := Config{SiteURL: "https://example.atlassian.net/wiki", Email: "user@example.com", APIToken: "secret"}
	cfg.ApplyDefaults()

	if cfg.Listen != DefaultListen {
		t.Fatalf("Listen = %q, want %q", cfg.Listen, DefaultListen)
	}
	if cfg.PublicURL != "http://host.openshell.internal:8091/mcp" {
		t.Fatalf("PublicURL = %q", cfg.PublicURL)
	}
	if cfg.ClientToken == "" {
		t.Fatal("ClientToken was not generated")
	}
	if strings.Contains(cfg.ClientToken, "\n") {
		t.Fatalf("ClientToken contains newline: %q", cfg.ClientToken)
	}
}

func TestConfigValidateForSetup(t *testing.T) {
	valid := Config{SiteURL: "https://example.atlassian.net/wiki", Email: "user@example.com", APIToken: "secret", ClientToken: "client"}
	if err := valid.ValidateForSetup(); err != nil {
		t.Fatalf("ValidateForSetup() error = %v", err)
	}

	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{"missing site", Config{Email: "user@example.com", APIToken: "secret"}, "site URL is required"},
		{"invalid site", Config{SiteURL: "https://", Email: "user@example.com", APIToken: "secret"}, "valid https URL"},
		{"http site", Config{SiteURL: "http://example.atlassian.net/wiki", Email: "user@example.com", APIToken: "secret"}, "https"},
		{"missing email", Config{SiteURL: "https://example.atlassian.net/wiki", APIToken: "secret"}, "email is required"},
		{"missing token", Config{SiteURL: "https://example.atlassian.net/wiki", Email: "user@example.com"}, "API token is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.ValidateForSetup()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateForSetup() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSaveConfigRejectsInvalidSetup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp", "confluence.yaml")
	cfg := Config{
		SiteURL:  "http://example.atlassian.net/wiki",
		Email:    "user@example.com",
		APIToken: "secret-token",
	}
	err := SaveConfig(path, cfg)
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("SaveConfig() error = %v, want https validation error", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Stat() error = %v, want config not written", err)
	}
}

func TestSaveLoadConfigUses0600AndRedactsString(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp", "confluence.yaml")
	cfg := Config{
		SiteURL:     "https://example.atlassian.net/wiki/",
		Email:       "user@example.com",
		APIToken:    "secret-token",
		Listen:      "127.0.0.1:18091",
		PublicURL:   "http://host.openshell.internal:18091/mcp",
		ClientToken: "client-token",
	}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 0600", got)
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if loaded.APIToken != "secret-token" {
		t.Fatalf("APIToken = %q", loaded.APIToken)
	}
	if got := loaded.SafeString(); strings.Contains(got, "secret-token") || strings.Contains(got, "client-token") {
		t.Fatalf("SafeString leaked token: %s", got)
	}
}

func TestSaveConfigOverwritesPermissiveFileWithSecureReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp", "confluence.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte("site_url: https://old.example/wiki\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() before error = %v", err)
	}

	cfg := Config{
		SiteURL:     "https://example.atlassian.net/wiki",
		Email:       "user@example.com",
		APIToken:    "secret-token",
		Listen:      "127.0.0.1:18091",
		PublicURL:   "http://host.openshell.internal:18091/mcp",
		ClientToken: "client-token",
	}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatalf("SaveConfig() error = %v", err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() after error = %v", err)
	}
	if os.SameFile(before, after) {
		t.Fatal("SaveConfig overwrote existing file in place, want secure replacement")
	}
	if got := after.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 0600", got)
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if loaded.APIToken != "secret-token" {
		t.Fatalf("APIToken = %q", loaded.APIToken)
	}
}
