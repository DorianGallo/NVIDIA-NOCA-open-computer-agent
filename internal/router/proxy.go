// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Proxy is an http.Handler that routes incoming inference requests to upstream
// providers based on the loaded Config.
type Proxy struct {
	mu        sync.RWMutex
	config    Config
	client    *http.Client
	startTime time.Time
	tel       *telemetry
}

// NewProxy creates a Proxy with the given initial config.
func NewProxy(cfg Config) *Proxy {
	return &Proxy{
		config: cfg,
		client: &http.Client{
			Transport: &http.Transport{
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		startTime: time.Now(),
		tel:       newTelemetry(),
	}
}

// ReloadConfig atomically replaces the running config.
func (p *Proxy) ReloadConfig(cfg Config) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.config = cfg
}

// ServeHTTP dispatches to health, parser, or inference handlers.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/health":
		p.handleHealth(w)
	case r.Method == http.MethodGet && r.URL.Path == "/metrics":
		p.handleMetrics(w)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/completions":
		p.handleCompletions(w, r)
	case r.Method == http.MethodPost &&
		(r.URL.Path == "/v1/chat/completions" ||
			r.URL.Path == "/v1/responses" ||
			r.URL.Path == "/v1/embeddings"):
		p.handleInference(w, r)
	default:
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("no handler for %s %s", r.Method, r.URL.Path))
	}
}

func (p *Proxy) handleHealth(w http.ResponseWriter) {
	p.mu.RLock()
	routes := len(p.config.Routes)
	providers := len(p.config.Providers)
	p.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":    "ok",
		"routes":    routes,
		"providers": providers,
		"uptime":    time.Since(p.startTime).Truncate(time.Second).String(),
	})
}

func (p *Proxy) handleMetrics(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(p.tel.snapshot(time.Now().UTC()))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

var probeResponse = map[string]any{
	"id":     "probe",
	"object": "chat.completion",
	"model":  "nemocua/_probe",
	"choices": []any{
		map[string]any{
			"index": 0,
			"message": map[string]any{
				"role":    "assistant",
				"content": "pong",
			},
			"finish_reason": "stop",
		},
	},
}

func (p *Proxy) handleProbe(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(probeResponse)
}

const (
	// maxRequestBody is the maximum allowed request body size (25 MB).
	maxRequestBody = 25 << 20
	// maxResponseBody is the maximum allowed upstream response body size (50 MB).
	maxResponseBody = 50 << 20
)

func (p *Proxy) handleCompletions(w http.ResponseWriter, r *http.Request) {
	body, payload, ok := readJSONPayload(w, r)
	if !ok {
		return
	}

	modelVal := modelAliasFromRequest(r, payload)
	if modelVal == "nemocua/_probe" {
		p.handleProbe(w)
		return
	}

	route, provider, ok := p.lookupRoute(w, modelVal)
	if !ok {
		return
	}
	if routeCapability(route) == CapabilityParser {
		p.handleParserPayload(w, r, payload, modelVal, route, provider)
		return
	}
	if routeCapability(route) != CapabilityChat {
		writeError(w, http.StatusBadRequest, "capability_mismatch",
			fmt.Sprintf("route %q has capability %q and cannot be used for inference", modelVal, routeCapability(route)))
		return
	}

	p.forwardInference(w, r, body, payload, modelVal, route, provider)
}

func (p *Proxy) handleInference(w http.ResponseWriter, r *http.Request) {
	body, payload, ok := readJSONPayload(w, r)
	if !ok {
		return
	}

	modelVal := modelAliasFromRequest(r, payload)
	if modelVal == "nemocua/_probe" {
		p.handleProbe(w)
		return
	}

	route, provider, ok := p.lookupRoute(w, modelVal)
	if !ok {
		return
	}
	if routeCapability(route) != CapabilityChat {
		writeError(w, http.StatusBadRequest, "capability_mismatch",
			fmt.Sprintf("route %q has capability %q and cannot be used for inference", modelVal, routeCapability(route)))
		return
	}

	p.forwardInference(w, r, body, payload, modelVal, route, provider)
}

func (p *Proxy) forwardInference(w http.ResponseWriter, r *http.Request, body []byte, payload map[string]any, alias string, route Route, provider Provider) {
	start := time.Now()
	sr := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	w = sr
	defer func() {
		p.tel.record(RequestRecord{
			Time:       start.UTC(),
			Method:     r.Method,
			Path:       r.URL.Path,
			Alias:      alias,
			Model:      route.Model,
			Provider:   route.Provider,
			LatMS:      int(time.Since(start) / time.Millisecond),
			StatusCode: sr.status,
		})
	}()

	translator := TranslatorForType(provider.Type)
	translated, err := translator.TranslateRequest(body, route, provider, r.URL.Path)
	if err != nil {
		var credErr *ErrCredentialsMissing
		if errors.As(err, &credErr) {
			writeError(w, http.StatusBadGateway, "credentials_missing", err.Error())
		} else {
			writeError(w, http.StatusBadRequest, "translation_error", err.Error())
		}
		return
	}

	wantsStream, _ := payload["stream"].(bool)
	timeout := time.Duration(route.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	upstreamReq, err := http.NewRequestWithContext(ctx, http.MethodPost, translated.URL, bytes.NewReader(translated.Body))
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream_error", "failed to build upstream request")
		return
	}
	upstreamReq.Header.Set("Content-Type", "application/json")
	for k, v := range translated.Headers {
		upstreamReq.Header.Set(k, v)
	}

	resp, err := p.client.Do(upstreamReq)
	if err != nil {
		writeUpstreamRequestError(w, err, "upstream request timed out", "upstream request failed")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if wantsStream && resp.StatusCode < 400 {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(resp.StatusCode)

		flusher, canFlush := w.(http.Flusher)
		translated := translator.TranslateStream(resp.Body)
		buf := make([]byte, 4096)
		for {
			n, readErr := translated.Read(buf)
			if n > 0 {
				_, _ = w.Write(buf[:n])
				if canFlush {
					flusher.Flush()
				}
			}
			if readErr != nil {
				break
			}
		}
		return
	}

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream_error", "failed to read upstream response")
		return
	}

	if resp.StatusCode >= 400 {
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(respBody)
		return
	}

	translatedResp, err := translator.TranslateResponse(respBody)
	if err != nil {
		writeError(w, http.StatusBadGateway, "translation_error", fmt.Sprintf("response translation failed: %s", err.Error()))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(translatedResp)
}

func (p *Proxy) handleParserPayload(w http.ResponseWriter, r *http.Request, payload map[string]any, modelVal string, route Route, provider Provider) {
	start := time.Now()
	sr := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	w = sr
	defer func() {
		p.tel.record(RequestRecord{
			Time:       start.UTC(),
			Method:     r.Method,
			Path:       r.URL.Path,
			Alias:      modelVal,
			Model:      route.Model,
			Provider:   route.Provider,
			LatMS:      int(time.Since(start) / time.Millisecond),
			StatusCode: sr.status,
		})
	}()

	image, _ := payload["image"].(string)
	if image == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "parser request must include image")
		return
	}

	if routeCapability(route) != CapabilityParser {
		writeError(w, http.StatusBadRequest, "capability_mismatch",
			fmt.Sprintf("route %q has capability %q and cannot be used for parsing", modelVal, routeCapability(route)))
		return
	}

	baseURL, err := ResolveBaseURL(provider)
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream_error", fmt.Sprintf("resolve base URL: %s", err.Error()))
		return
	}
	apiKey, err := ResolveAPIKey(provider)
	if err != nil {
		var credErr *ErrCredentialsMissing
		if errors.As(err, &credErr) {
			writeError(w, http.StatusBadGateway, "credentials_missing", err.Error())
		} else {
			writeError(w, http.StatusBadGateway, "upstream_error", err.Error())
		}
		return
	}

	upstreamBody, err := json.Marshal(map[string]any{"image": image})
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "failed to encode parser request")
		return
	}

	timeout := time.Duration(route.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	upstreamReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL, bytes.NewReader(upstreamBody))
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream_error", "failed to build upstream parser request")
		return
	}
	upstreamReq.Header.Set("Content-Type", "application/json")
	upstreamReq.Header.Set("Accept", "application/json")
	if apiKey != "" {
		upstreamReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := p.client.Do(upstreamReq)
	if err != nil {
		writeUpstreamRequestError(w, err, "upstream parser request timed out", "upstream parser request failed")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream_error", "failed to read upstream parser response")
		return
	}
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(respBody)
}

func readJSONPayload(w http.ResponseWriter, r *http.Request) ([]byte, map[string]any, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "failed to read request body (max 25MB)")
		return nil, nil, false
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "request body must be valid JSON")
		return nil, nil, false
	}
	return body, payload, true
}

func modelAliasFromRequest(r *http.Request, payload map[string]any) string {
	modelVal := r.Header.Get("X-Model-Id")
	if modelVal == "" {
		modelVal, _ = payload["model"].(string)
	}
	return modelVal
}

func routeCapability(route Route) string {
	if route.Capability == "" {
		return CapabilityChat
	}
	return route.Capability
}

func (p *Proxy) lookupRoute(w http.ResponseWriter, alias string) (Route, Provider, bool) {
	p.mu.RLock()
	route, routeOK := p.config.Routes[alias]
	var provider Provider
	var providerOK bool
	if routeOK {
		provider, providerOK = p.config.Providers[route.Provider]
	}
	p.mu.RUnlock()

	if !routeOK {
		writeError(w, http.StatusNotFound, "alias_not_found",
			fmt.Sprintf("no route found for model alias %q", alias))
		return Route{}, Provider{}, false
	}
	if !providerOK {
		writeError(w, http.StatusBadGateway, "upstream_error",
			fmt.Sprintf("provider %q not found in config", route.Provider))
		return Route{}, Provider{}, false
	}
	return route, provider, true
}

func writeUpstreamRequestError(w http.ResponseWriter, err error, timeoutMessage, failurePrefix string) {
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "context deadline exceeded") {
		writeError(w, http.StatusGatewayTimeout, "upstream_timeout", timeoutMessage)
	} else {
		writeError(w, http.StatusBadGateway, "upstream_error", fmt.Sprintf("%s: %s", failurePrefix, err.Error()))
	}
}

// writeError writes an OpenAI-format error JSON response.
func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    "router_error",
			"code":    code,
		},
	})
}
