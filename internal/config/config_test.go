// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRouterConfigPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".nemocua", "router.yaml")
	got := RouterConfigPath()
	if got != want {
		t.Errorf("RouterConfigPath() = %q, want %q", got, want)
	}
}

func TestRouterPIDPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".nemocua", "router.pid")
	got := RouterPIDPath()
	if got != want {
		t.Errorf("RouterPIDPath() = %q, want %q", got, want)
	}
}

func TestRouterLogPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".nemocua", "router.log")
	got := RouterLogPath()
	if got != want {
		t.Errorf("RouterLogPath() = %q, want %q", got, want)
	}
}

func TestKnownHostsPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got := KnownHostsPath()
	want := filepath.Join(home, ".nemocua", "known_hosts")
	if got != want {
		t.Fatalf("KnownHostsPath() = %q, want %q", got, want)
	}
}

func TestVMsPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got := VMsPath()
	want := filepath.Join(home, ".nemocua", "vms.yaml")
	if got != want {
		t.Fatalf("VMsPath() = %q, want %q", got, want)
	}
}

func TestCredentialsPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got := CredentialsPath()
	want := filepath.Join(home, ".nemocua", "credentials.json")
	if got != want {
		t.Fatalf("CredentialsPath() = %q, want %q", got, want)
	}
}

func TestServicePackagesCacheDir(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)

	got := ServicePackagesCacheDir()
	want := filepath.Join(tmpHome, ".nemocua", "cache", "services")
	if got != want {
		t.Fatalf("ServicePackagesCacheDir() = %q, want %q", got, want)
	}
}

func TestMCPConfluencePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	tests := []struct {
		name string
		path func() string
		want string
	}{
		{name: "config", path: MCPConfluenceConfigPath, want: filepath.Join(home, ".nemocua", "mcp", "confluence.yaml")},
		{name: "registry", path: MCPServersRegistryPath, want: filepath.Join(home, ".nemocua", "mcp", "servers.yaml")},
		{name: "pid", path: MCPConfluencePIDPath, want: filepath.Join(home, ".nemocua", "mcp", "confluence.pid")},
		{name: "log", path: MCPConfluenceLogPath, want: filepath.Join(home, ".nemocua", "mcp", "confluence.log")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.path(); got != tt.want {
				t.Fatalf("path = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOperationsDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := OperationsDir(), filepath.Join(home, ".nemocua", "operations"); got != want {
		t.Fatalf("OperationsDir() = %q, want %q", got, want)
	}
}
