// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultMaxLimit = 25

type Client struct {
	baseURL    string
	email      string
	apiToken   string
	httpClient *http.Client
}

type SearchResult struct {
	Results []SearchItem `json:"results"`
	Size    int          `json:"size,omitempty"`
}

type SearchItem struct {
	Title   string        `json:"title,omitempty"`
	URL     string        `json:"url,omitempty"`
	Content SearchContent `json:"content,omitempty"`
	Excerpt string        `json:"excerpt,omitempty"`
}

type SearchContent struct {
	ID    string      `json:"id,omitempty"`
	Type  string      `json:"type,omitempty"`
	Title string      `json:"title,omitempty"`
	Space SearchSpace `json:"space,omitempty"`
}

type SearchSpace struct {
	Key  string `json:"key,omitempty"`
	Name string `json:"name,omitempty"`
}

type Page struct {
	ID      string         `json:"id,omitempty"`
	Status  string         `json:"status,omitempty"`
	Title   string         `json:"title,omitempty"`
	SpaceID string         `json:"spaceId,omitempty"`
	Body    map[string]any `json:"body,omitempty"`
	Links   map[string]any `json:"_links,omitempty"`
}

type ChildrenResult struct {
	Results []Child `json:"results"`
}

type Child struct {
	ID       string `json:"id,omitempty"`
	Status   string `json:"status,omitempty"`
	Title    string `json:"title,omitempty"`
	Type     string `json:"type,omitempty"`
	SpaceID  string `json:"spaceId,omitempty"`
	Position int    `json:"childPosition,omitempty"`
}

type Space struct {
	ID   string         `json:"id,omitempty"`
	Key  string         `json:"key,omitempty"`
	Name string         `json:"name,omitempty"`
	Type string         `json:"type,omitempty"`
	Meta map[string]any `json:"metadata,omitempty"`
}

type spacesResponse struct {
	Results []Space `json:"results"`
}

func NewClient(cfg Config, httpClient *http.Client) *Client {
	cfg.ApplyDefaults()
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		baseURL:    strings.TrimRight(cfg.SiteURL, "/"),
		email:      cfg.Email,
		apiToken:   cfg.APIToken,
		httpClient: httpClient,
	}
}

func (c *Client) Search(ctx context.Context, cql string, limit int) (SearchResult, error) {
	query := url.Values{}
	query.Set("cql", strings.TrimSpace(cql))
	query.Set("limit", strconv.Itoa(boundLimit(limit)))

	var result SearchResult
	if err := c.getJSON(ctx, "/rest/api/search", query, &result); err != nil {
		return SearchResult{}, err
	}
	return result, nil
}

func (c *Client) GetPage(ctx context.Context, pageID, bodyFormat string) (Page, error) {
	bodyFormat = strings.TrimSpace(bodyFormat)
	if bodyFormat == "" {
		bodyFormat = "storage"
	}
	query := url.Values{}
	query.Set("body-format", bodyFormat)

	var page Page
	if err := c.getJSON(ctx, "/api/v2/pages/"+url.PathEscape(strings.TrimSpace(pageID)), query, &page); err != nil {
		return Page{}, err
	}
	return page, nil
}

func (c *Client) GetPageChildren(ctx context.Context, pageID string, limit int) (ChildrenResult, error) {
	query := url.Values{}
	query.Set("limit", strconv.Itoa(boundLimit(limit)))

	var result ChildrenResult
	if err := c.getJSON(ctx, "/api/v2/pages/"+url.PathEscape(strings.TrimSpace(pageID))+"/children", query, &result); err != nil {
		return ChildrenResult{}, err
	}
	return result, nil
}

func (c *Client) GetSpaceByKey(ctx context.Context, key string) (Space, error) {
	query := url.Values{}
	query.Set("keys", strings.TrimSpace(key))
	query.Set("limit", "1")

	var result spacesResponse
	if err := c.getJSON(ctx, "/api/v2/spaces", query, &result); err != nil {
		return Space{}, err
	}
	if len(result.Results) == 0 {
		return Space{}, fmt.Errorf("confluence space %q not found", strings.TrimSpace(key))
	}
	return result.Results[0], nil
}

func (c *Client) getJSON(ctx context.Context, endpoint string, query url.Values, out any) error {
	if strings.TrimSpace(c.baseURL) == "" {
		return fmt.Errorf("confluence site URL is required")
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	requestURL, err := url.Parse(c.baseURL + endpoint)
	if err != nil {
		return fmt.Errorf("build confluence request URL: %w", err)
	}
	requestURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return fmt.Errorf("build confluence request: %w", err)
	}
	req.SetBasicAuth(c.email, c.apiToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("confluence GET %s: %w", requestURL.EscapedPath(), err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		safeBody := c.redactCredentials(strings.TrimSpace(string(body)))
		if safeBody == "" {
			safeBody = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("confluence GET %s failed: %d %s: %s", requestURL.EscapedPath(), resp.StatusCode, http.StatusText(resp.StatusCode), safeBody)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode confluence response: %w", err)
	}
	return nil
}

func (c *Client) redactCredentials(msg string) string {
	var replacements []string
	if c.apiToken != "" {
		basicCredential := c.email + ":" + c.apiToken
		replacements = append(replacements, basicCredential)
		replacements = append(replacements, base64.StdEncoding.EncodeToString([]byte(basicCredential)))
		replacements = append(replacements, c.apiToken)
	}
	if c.email != "" {
		replacements = append(replacements, c.email)
	}
	for _, secret := range replacements {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "<redacted>")
		}
	}
	msg = strings.ReplaceAll(msg, "Authorization", "<redacted-header>")
	msg = strings.ReplaceAll(msg, "authorization", "<redacted-header>")
	return msg
}

func boundLimit(limit int) int {
	if limit <= 0 {
		return defaultMaxLimit
	}
	if limit > defaultMaxLimit {
		return defaultMaxLimit
	}
	return limit
}
