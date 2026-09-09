// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/nvidia/nemocua-cli/internal/localmcp"
	"go.yaml.in/yaml/v3"
)

const DefaultListen = "127.0.0.1:8091"

const serverName = "confluence"

type Config struct {
	SiteURL     string `yaml:"site_url"`
	Email       string `yaml:"email"`
	APIToken    string `yaml:"api_token"`
	Listen      string `yaml:"listen"`
	PublicURL   string `yaml:"public_url"`
	ClientToken string `yaml:"client_token"`
}

func (c *Config) ApplyDefaults() {
	c.SiteURL = normalizeBaseURL(c.SiteURL)
	c.Email = strings.TrimSpace(c.Email)
	c.APIToken = strings.TrimSpace(c.APIToken)
	c.Listen = strings.TrimSpace(c.Listen)
	c.PublicURL = strings.TrimRight(strings.TrimSpace(c.PublicURL), "/")
	c.ClientToken = strings.TrimSpace(c.ClientToken)

	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	if c.PublicURL == "" {
		c.PublicURL = defaultPublicURL(c.Listen)
	}
	if c.ClientToken == "" {
		c.ClientToken = randomToken()
	}
}

func (c Config) ValidateForSetup() error {
	c.ApplyDefaults()
	if c.SiteURL == "" {
		return errors.New("site URL is required")
	}
	parsed, err := url.Parse(c.SiteURL)
	if err != nil || parsed.Host == "" {
		return fmt.Errorf("site URL must be a valid https URL with host")
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("site URL must use https")
	}
	if c.Email == "" {
		return errors.New("email is required")
	}
	if c.APIToken == "" {
		return errors.New("API token is required")
	}
	return nil
}

func (c Config) SafeString() string {
	if c.APIToken != "" {
		c.APIToken = "<redacted>"
	}
	if c.ClientToken != "" {
		c.ClientToken = "<redacted>"
	}
	return fmt.Sprintf("%+v", c)
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		var cfg Config
		cfg.ApplyDefaults()
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read confluence config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode confluence config: %w", err)
	}
	cfg.ApplyDefaults()
	return cfg, nil
}

func SaveConfig(path string, cfg Config) error {
	cfg.ApplyDefaults()
	if err := cfg.ValidateForSetup(); err != nil {
		return err
	}
	if err := localmcp.WriteYAML0600(path, cfg); err != nil {
		return fmt.Errorf("write confluence config: %w", err)
	}
	return nil
}

func RegistryForConfig(cfg Config) localmcp.Registry {
	cfg.ApplyDefaults()
	return localmcp.Registry{Servers: map[string]localmcp.RegistryServer{
		serverName: {
			URL:           cfg.PublicURL,
			Authorization: "Bearer " + cfg.ClientToken,
		},
	}}
}

func normalizeBaseURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	u, err := url.Parse(raw)
	if err != nil {
		return strings.TrimRight(raw, "/")
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path == "" {
		u.Path = "/wiki"
	}
	return u.String()
}

func defaultPublicURL(listen string) string {
	port := "8091"
	if _, parsedPort, err := net.SplitHostPort(listen); err == nil && parsedPort != "" {
		port = parsedPort
	} else if idx := strings.LastIndex(listen, ":"); idx >= 0 && idx < len(listen)-1 {
		port = listen[idx+1:]
	} else if listen != "" && strings.IndexFunc(listen, func(r rune) bool { return r < '0' || r > '9' }) == -1 {
		port = listen
	}
	return "http://host.openshell.internal:" + port + "/mcp"
}

func randomToken() string {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		panic(fmt.Sprintf("generate confluence client token: %v", err))
	}
	return base64.RawURLEncoding.EncodeToString(token)
}
