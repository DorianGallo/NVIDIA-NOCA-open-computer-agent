// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package localmcp

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestEndpointReservationsContainsOnlyConfluence(t *testing.T) {
	want := map[string]endpointReservation{
		"confluence": {
			Scheme: "http",
			Host:   "host.openshell.internal",
			Port:   8091,
			Path:   "/mcp",
		},
	}

	if !reflect.DeepEqual(endpointReservations, want) {
		t.Fatalf("endpointReservations = %#v, want %#v", endpointReservations, want)
	}
}

func TestReservedEndpointsReturnsValidatedEndpoint(t *testing.T) {
	reg := Registry{Servers: map[string]RegistryServer{
		"confluence": {
			URL:           "http://host.openshell.internal:8091/mcp",
			Authorization: "opaque credential data",
		},
	}}

	got, err := ReservedEndpoints(reg)
	if err != nil {
		t.Fatalf("ReservedEndpoints() error = %v", err)
	}
	want := []ReservedEndpoint{{
		Name: "confluence",
		Host: "host.openshell.internal",
		Port: 8091,
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReservedEndpoints() = %#v, want %#v", got, want)
	}
}

func TestReservedEndpointsReturnsEmptyForEmptyRegistry(t *testing.T) {
	got, err := ReservedEndpoints(Registry{})
	if err != nil {
		t.Fatalf("ReservedEndpoints() error = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ReservedEndpoints() = %#v, want no endpoints", got)
	}
}

func TestReservedEndpointsRedactsMalformedURL(t *testing.T) {
	const secret = "distinctive-password-token-4f72"
	rawURL := "http://user:" + secret + "@host.openshell.internal:not-a-port/mcp"
	reg := Registry{Servers: map[string]RegistryServer{
		"confluence": {URL: rawURL},
	}}

	_, err := ReservedEndpoints(reg)
	if err == nil {
		t.Fatal("ReservedEndpoints() error = nil, want parse failure")
	}
	for _, want := range []string{"confluence", "parse"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("ReservedEndpoints() error = %q, want context %q", err, want)
		}
	}
	for _, sensitive := range []string{secret, rawURL} {
		if strings.Contains(err.Error(), sensitive) {
			t.Fatalf("ReservedEndpoints() error = %q, must not contain %q", err, sensitive)
		}
	}
}

func TestReservedEndpointsRejectsInvalidServers(t *testing.T) {
	tests := []struct {
		name       string
		serverName string
		url        string
		wantError  string
	}{
		{
			name:       "unknown name",
			serverName: "unknown",
			url:        "http://host.openshell.internal:8091/mcp",
			wantError:  "is not reserved",
		},
		{
			name:       "malformed URL",
			serverName: "confluence",
			url:        "http://%",
			wantError:  "parse URL",
		},
		{
			name:       "HTTPS",
			serverName: "confluence",
			url:        "https://host.openshell.internal:8091/mcp",
			wantError:  "scheme",
		},
		{
			name:       "external host",
			serverName: "confluence",
			url:        "http://example.com:8091/mcp",
			wantError:  "host",
		},
		{
			name:       "missing port",
			serverName: "confluence",
			url:        "http://host.openshell.internal/mcp",
			wantError:  "port",
		},
		{
			name:       "wrong port",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8092/mcp",
			wantError:  "port",
		},
		{
			name:       "zero-padded port",
			serverName: "confluence",
			url:        "http://host.openshell.internal:08091/mcp",
			wantError:  "port",
		},
		{
			name:       "wrong path",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8091/other",
			wantError:  "path",
		},
		{
			name:       "escaped path",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8091/%6dcp",
			wantError:  "path",
		},
		{
			name:       "trailing path slash",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8091/mcp/",
			wantError:  "path",
		},
		{
			name:       "user info",
			serverName: "confluence",
			url:        "http://user:secret@host.openshell.internal:8091/mcp",
			wantError:  "user info",
		},
		{
			name:       "query",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8091/mcp?token=value",
			wantError:  "query",
		},
		{
			name:       "bare query",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8091/mcp?",
			wantError:  "query",
		},
		{
			name:       "fragment",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8091/mcp#section",
			wantError:  "fragment",
		},
		{
			name:       "bare fragment",
			serverName: "confluence",
			url:        "http://host.openshell.internal:8091/mcp#",
			wantError:  "fragment",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := Registry{Servers: map[string]RegistryServer{
				tt.serverName: {URL: tt.url},
			}}

			_, err := ReservedEndpoints(reg)
			if err == nil {
				t.Fatal("ReservedEndpoints() error = nil, want validation failure")
			}
			for _, want := range []string{tt.serverName, tt.wantError} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("ReservedEndpoints() error = %q, want context %q", err, want)
				}
			}
		})
	}
}

func TestReservedEndpointsSortsByServerName(t *testing.T) {
	previous, existed := endpointReservations["alpha"]
	endpointReservations["alpha"] = endpointReservation{
		Scheme: "http",
		Host:   "host.openshell.internal",
		Port:   8091,
		Path:   "/mcp",
	}
	t.Cleanup(func() {
		if existed {
			endpointReservations["alpha"] = previous
			return
		}
		delete(endpointReservations, "alpha")
	})

	reg := Registry{Servers: map[string]RegistryServer{
		"confluence": {URL: "http://host.openshell.internal:8091/mcp"},
		"alpha":      {URL: "http://host.openshell.internal:8091/mcp"},
	}}

	got, err := ReservedEndpoints(reg)
	if err != nil {
		t.Fatalf("ReservedEndpoints() error = %v", err)
	}
	want := []ReservedEndpoint{
		{Name: "alpha", Host: "host.openshell.internal", Port: 8091},
		{Name: "confluence", Host: "host.openshell.internal", Port: 8091},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReservedEndpoints() = %#v, want %#v", got, want)
	}
}

func TestLoadRegistryMissingFileReturnsInitializedEmptyRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "servers.yaml")

	reg, err := LoadRegistry(path)
	if err != nil {
		t.Fatalf("LoadRegistry() error = %v", err)
	}
	if reg.Servers == nil {
		t.Fatal("LoadRegistry() Servers = nil, want initialized empty map")
	}
	if len(reg.Servers) != 0 {
		t.Fatalf("LoadRegistry() Servers = %+v, want empty map", reg.Servers)
	}
}

func TestLoadRegistryNormalizesNilServers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.yaml")
	if err := os.WriteFile(path, []byte("servers:\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	reg, err := LoadRegistry(path)
	if err != nil {
		t.Fatalf("LoadRegistry() error = %v", err)
	}
	if reg.Servers == nil {
		t.Fatal("LoadRegistry() Servers = nil, want initialized empty map")
	}
}

func TestLoadRegistryWrapsReadErrors(t *testing.T) {
	_, err := LoadRegistry(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "read local MCP registry") {
		t.Fatalf("LoadRegistry() error = %v, want read context", err)
	}
}

func TestLoadRegistryRejectsMalformedYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.yaml")
	if err := os.WriteFile(path, []byte("servers: [\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err := LoadRegistry(path)
	if err == nil || !strings.Contains(err.Error(), "decode local MCP registry") {
		t.Fatalf("LoadRegistry() error = %v, want decode context", err)
	}
}

func TestSaveRegistryRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp", "servers.yaml")
	want := Registry{Servers: map[string]RegistryServer{
		"confluence": {
			URL:           "http://host.openshell.internal:8091/mcp",
			Authorization: "Bearer client-token",
		},
	}}

	if err := SaveRegistry(path, want); err != nil {
		t.Fatalf("SaveRegistry() error = %v", err)
	}
	got, err := LoadRegistry(path)
	if err != nil {
		t.Fatalf("LoadRegistry() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadRegistry() = %+v, want %+v", got, want)
	}
}

func TestSaveRegistryNormalizesNilServers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.yaml")
	if err := SaveRegistry(path, Registry{}); err != nil {
		t.Fatalf("SaveRegistry() error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	var got Registry
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got.Servers == nil || len(got.Servers) != 0 {
		t.Fatalf("decoded registry = %#v, want initialized empty servers map", got)
	}
}

func TestSaveRegistryUses0600AndAtomicReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp", "servers.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte("servers: {}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() before error = %v", err)
	}

	reg := Registry{Servers: map[string]RegistryServer{}}
	if err := SaveRegistry(path, reg); err != nil {
		t.Fatalf("SaveRegistry() error = %v", err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() after error = %v", err)
	}
	if os.SameFile(before, after) {
		t.Fatal("SaveRegistry() overwrote existing file in place, want atomic replacement")
	}
	if got := after.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 0600", got)
	}
}

func TestSaveRegistryCleansUpTemporaryFileWhenRenameFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "servers.yaml")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	reg := Registry{Servers: map[string]RegistryServer{
		"confluence": {
			URL:           "http://host.openshell.internal:8091/mcp",
			Authorization: "Bearer credential",
		},
	}}
	err := SaveRegistry(path, reg)
	if err == nil {
		t.Fatal("SaveRegistry() error = nil, want rename failure")
	}

	temporaryFiles, globErr := filepath.Glob(filepath.Join(dir, ".servers.yaml.tmp-*"))
	if globErr != nil {
		t.Fatalf("Glob() error = %v", globErr)
	}
	if len(temporaryFiles) != 0 {
		t.Fatalf("temporary credential files = %v, want none", temporaryFiles)
	}
	for _, want := range []string{"write local MCP registry", "rename temporary YAML", path} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("SaveRegistry() error = %q, want context %q", err, want)
		}
	}
}
