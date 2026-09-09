// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package localmcp

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Registry struct {
	Servers map[string]RegistryServer `yaml:"servers"`
}

type RegistryServer struct {
	URL           string `yaml:"url"`
	Authorization string `yaml:"authorization"`
}

type ReservedEndpoint struct {
	Name string
	Host string
	Port int
}

type endpointReservation struct {
	Scheme string
	Host   string
	Port   int
	Path   string
}

var endpointReservations = map[string]endpointReservation{
	"confluence": {
		Scheme: "http",
		Host:   "host.openshell.internal",
		Port:   8091,
		Path:   "/mcp",
	},
}

func ReservedEndpoints(reg Registry) ([]ReservedEndpoint, error) {
	names := make([]string, 0, len(reg.Servers))
	for name := range reg.Servers {
		names = append(names, name)
	}
	sort.Strings(names)

	endpoints := make([]ReservedEndpoint, 0, len(names))
	for _, name := range names {
		reservation, ok := endpointReservations[name]
		if !ok {
			return nil, fmt.Errorf("local MCP server %q is not reserved", name)
		}

		rawURL := reg.Servers[name].URL
		parsedURL, err := url.Parse(rawURL)
		if err != nil {
			return nil, fmt.Errorf("local MCP server %q: parse URL: invalid URL", name)
		}
		if parsedURL.Scheme != reservation.Scheme {
			return nil, fmt.Errorf("local MCP server %q: scheme %q, want %q", name, parsedURL.Scheme, reservation.Scheme)
		}
		if parsedURL.Hostname() != reservation.Host {
			return nil, fmt.Errorf("local MCP server %q: host %q, want %q", name, parsedURL.Hostname(), reservation.Host)
		}
		if parsedURL.Port() != strconv.Itoa(reservation.Port) {
			return nil, fmt.Errorf("local MCP server %q: port %q, want explicit %d", name, parsedURL.Port(), reservation.Port)
		}
		if parsedURL.EscapedPath() != reservation.Path {
			return nil, fmt.Errorf("local MCP server %q: path %q, want %q", name, parsedURL.EscapedPath(), reservation.Path)
		}
		if parsedURL.User != nil {
			return nil, fmt.Errorf("local MCP server %q: URL must not include user info", name)
		}
		if parsedURL.RawQuery != "" || parsedURL.ForceQuery {
			return nil, fmt.Errorf("local MCP server %q: URL must not include a query", name)
		}
		if parsedURL.Fragment != "" || strings.Contains(rawURL, "#") {
			return nil, fmt.Errorf("local MCP server %q: URL must not include a fragment", name)
		}

		endpoints = append(endpoints, ReservedEndpoint{
			Name: name,
			Host: reservation.Host,
			Port: reservation.Port,
		})
	}
	return endpoints, nil
}

func LoadRegistry(path string) (Registry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Registry{Servers: map[string]RegistryServer{}}, nil
	}
	if err != nil {
		return Registry{}, fmt.Errorf("read local MCP registry: %w", err)
	}

	var reg Registry
	if err := yaml.Unmarshal(data, &reg); err != nil {
		return Registry{}, fmt.Errorf("decode local MCP registry: %w", err)
	}
	if reg.Servers == nil {
		reg.Servers = map[string]RegistryServer{}
	}
	return reg, nil
}

func SaveRegistry(path string, reg Registry) error {
	if reg.Servers == nil {
		reg.Servers = map[string]RegistryServer{}
	}
	if err := WriteYAML0600(path, reg); err != nil {
		return fmt.Errorf("write local MCP registry: %w", err)
	}
	return nil
}

func WriteYAML0600(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create YAML directory %q: %w", dir, err)
	}

	data, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode YAML for %q: %w", path, err)
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary YAML for %q: %w", path, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		return fmt.Errorf("chmod temporary YAML %q: %w", tmpPath, err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temporary YAML %q: %w", tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync temporary YAML %q: %w", tmpPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary YAML %q: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename temporary YAML %q to %q: %w", tmpPath, path, err)
	}
	cleanup = false
	return nil
}
