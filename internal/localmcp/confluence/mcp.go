// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const (
	protocolVersion     = "2025-06-18"
	maxJSONRPCBodyBytes = 1 << 20
)

type ToolClient interface {
	Search(context.Context, string, int) (SearchResult, error)
	GetPage(context.Context, string, string) (Page, error)
	GetPageChildren(context.Context, string, int) (ChildrenResult, error)
	GetSpaceByKey(context.Context, string) (Space, error)
}

type Handler struct {
	cfg    Config
	client ToolClient
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func NewHandler(cfg Config, client ToolClient) http.Handler {
	cfg.ApplyDefaults()
	return &Handler{cfg: cfg, client: client}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/health":
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "nemocua-confluence-mcp"})
	case r.URL.Path == "/mcp":
		h.serveMCP(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) serveMCP(w http.ResponseWriter, r *http.Request) {
	if got := r.Header.Get("Authorization"); got != "Bearer "+h.cfg.ClientToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "standalone SSE stream is not supported", http.StatusMethodNotAllowed)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	body := http.MaxBytesReader(w, r.Body, maxJSONRPCBodyBytes)
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32600, Message: "request body too large"},
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error"},
		})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	writeJSON(w, http.StatusOK, h.dispatch(r.Context(), req))
}

func (h *Handler) dispatch(ctx context.Context, req rpcRequest) rpcResponse {
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo":   map[string]any{"name": "nemocua-confluence-mcp", "version": "0.1.0"},
			"instructions": "Read-only Confluence Cloud search and page retrieval tools.",
		}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolDefinitions()}
	case "tools/call":
		result, err := h.callTool(ctx, req.Params)
		if err != nil {
			resp.Error = &rpcError{Code: -32602, Message: err.Error()}
			return resp
		}
		resp.Result = result
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found"}
	}
	return resp
}

func (h *Handler) callTool(ctx context.Context, raw json.RawMessage) (map[string]any, error) {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, fmt.Errorf("invalid tools/call params")
	}

	switch params.Name {
	case "confluence_search":
		query, err := requiredStringArg(params.Arguments, "query")
		if err != nil {
			return nil, err
		}
		if h.client == nil {
			return nil, fmt.Errorf("confluence MCP client is not configured")
		}
		result, err := h.client.Search(ctx, query, intArg(params.Arguments, "limit"))
		return toolResult(result, err), nil
	case "confluence_get_page":
		pageID, err := requiredStringArg(params.Arguments, "page_id")
		if err != nil {
			return nil, err
		}
		if h.client == nil {
			return nil, fmt.Errorf("confluence MCP client is not configured")
		}
		result, err := h.client.GetPage(ctx, pageID, stringArg(params.Arguments, "body_format"))
		return toolResult(result, err), nil
	case "confluence_get_page_children":
		pageID, err := requiredStringArg(params.Arguments, "page_id")
		if err != nil {
			return nil, err
		}
		if h.client == nil {
			return nil, fmt.Errorf("confluence MCP client is not configured")
		}
		result, err := h.client.GetPageChildren(ctx, pageID, intArg(params.Arguments, "limit"))
		return toolResult(result, err), nil
	case "confluence_get_space":
		spaceKey, err := requiredStringArg(params.Arguments, "space_key")
		if err != nil {
			return nil, err
		}
		if h.client == nil {
			return nil, fmt.Errorf("confluence MCP client is not configured")
		}
		result, err := h.client.GetSpaceByKey(ctx, spaceKey)
		return toolResult(result, err), nil
	default:
		return nil, fmt.Errorf("unknown tool: %s", params.Name)
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		toolDef("confluence_search", "Search Confluence Cloud pages with CQL or simple text.", map[string]any{
			"query": stringSchema("CQL query or search text"),
			"limit": intSchema("maximum results"),
		}, []string{"query"}),
		toolDef("confluence_get_page", "Fetch one Confluence page by page ID.", map[string]any{
			"page_id":     stringSchema("Confluence page ID"),
			"body_format": stringSchema("body format such as storage"),
		}, []string{"page_id"}),
		toolDef("confluence_get_page_children", "List child pages for a Confluence page.", map[string]any{
			"page_id": stringSchema("Confluence page ID"),
			"limit":   intSchema("maximum results"),
		}, []string{"page_id"}),
		toolDef("confluence_get_space", "Fetch Confluence space metadata by space key.", map[string]any{
			"space_key": stringSchema("Confluence space key"),
		}, []string{"space_key"}),
	}
}

func toolDef(name, description string, props map[string]any, required []string) map[string]any {
	return map[string]any{
		"name":        name,
		"description": description,
		"inputSchema": map[string]any{
			"type":       "object",
			"properties": props,
			"required":   required,
		},
	}
}

func stringSchema(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func intSchema(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description, "minimum": 1, "maximum": defaultMaxLimit}
}

func toolResult(value any, err error) map[string]any {
	if err != nil {
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": err.Error()}},
			"isError": true,
		}
	}
	data, _ := json.MarshalIndent(value, "", "  ")
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(data)}},
		"structuredContent": value,
		"isError":           false,
	}
}

func stringArg(args map[string]any, name string) string {
	if args == nil {
		return ""
	}
	v, _ := args[name].(string)
	return strings.TrimSpace(v)
}

func requiredStringArg(args map[string]any, name string) (string, error) {
	if args == nil {
		return "", fmt.Errorf("missing required string argument: %s", name)
	}
	v, ok := args[name].(string)
	if !ok || strings.TrimSpace(v) == "" {
		return "", fmt.Errorf("missing required string argument: %s", name)
	}
	return strings.TrimSpace(v), nil
}

func intArg(args map[string]any, name string) int {
	if args == nil {
		return 0
	}
	switch v := args[name].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
