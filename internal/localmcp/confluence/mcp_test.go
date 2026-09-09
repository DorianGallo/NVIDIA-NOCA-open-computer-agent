// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeToolClient struct {
	searchCalled bool
	searchQuery  string
	searchLimit  int
	pageCalled   bool
}

func (f *fakeToolClient) Search(ctx context.Context, query string, limit int) (SearchResult, error) {
	f.searchCalled = true
	f.searchQuery = query
	f.searchLimit = limit
	return SearchResult{Results: []SearchItem{{Title: "Roadmap", Content: SearchContent{ID: "123", Type: "page", Title: "Roadmap"}}}}, nil
}

func (f *fakeToolClient) GetPage(ctx context.Context, pageID, bodyFormat string) (Page, error) {
	f.pageCalled = true
	return Page{ID: pageID, Title: "Roadmap"}, nil
}

func (f *fakeToolClient) GetPageChildren(ctx context.Context, pageID string, limit int) (ChildrenResult, error) {
	return ChildrenResult{Results: []Child{{ID: "124", Title: "Child", Type: "page"}}}, nil
}

func (f *fakeToolClient) GetSpaceByKey(ctx context.Context, key string) (Space, error) {
	return Space{ID: "42", Key: key, Name: "Engineering"}, nil
}

func TestMCPHealth(t *testing.T) {
	handler := NewHandler(Config{ClientToken: "client"}, &fakeToolClient{})
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "nemocua-confluence-mcp") {
		t.Fatalf("health body = %s", rec.Body.String())
	}
}

func TestMCPRequiresBearerToken(t *testing.T) {
	handler := NewHandler(Config{ClientToken: "client"}, &fakeToolClient{})
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestMCPRequiresBearerTokenBeforeMethodCheck(t *testing.T) {
	handler := NewHandler(Config{ClientToken: "client"}, &fakeToolClient{})
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestMCPRejectsOversizedJSONRPCBody(t *testing.T) {
	handler := NewHandler(Config{ClientToken: "client"}, &fakeToolClient{})
	body := `{"jsonrpc":"2.0","id":1,"method":"` + strings.Repeat("x", maxJSONRPCBodyBytes+1) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer client")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
	var resp rpcResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Error == nil || resp.Error.Message != "request body too large" {
		t.Fatalf("response error = %#v", resp.Error)
	}
}

func TestMCPInitializeAndToolsList(t *testing.T) {
	handler := NewHandler(Config{ClientToken: "client"}, &fakeToolClient{})
	initResp := postMCP(t, handler, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if initResp["error"] != nil {
		t.Fatalf("initialize error = %#v", initResp["error"])
	}
	result := initResp["result"].(map[string]any)
	if result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion = %#v", result["protocolVersion"])
	}

	listResp := postMCP(t, handler, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	tools := listResp["result"].(map[string]any)["tools"].([]any)
	wantNames := map[string]bool{
		"confluence_search":            true,
		"confluence_get_page":          true,
		"confluence_get_page_children": true,
		"confluence_get_space":         true,
	}
	if len(tools) != len(wantNames) {
		t.Fatalf("tools/list returned %d tools, want %d: %#v", len(tools), len(wantNames), tools)
	}
	for _, raw := range tools {
		name := raw.(map[string]any)["name"].(string)
		if !wantNames[name] {
			t.Fatalf("tools/list returned unexpected tool %s in %#v", name, tools)
		}
		delete(wantNames, name)
	}
	if len(wantNames) != 0 {
		t.Fatalf("tools/list missing names: %#v", wantNames)
	}
}

func TestMCPCallSearchTool(t *testing.T) {
	client := &fakeToolClient{}
	handler := NewHandler(Config{ClientToken: "client"}, client)
	resp := postMCP(t, handler, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"confluence_search","arguments":{"query":"type=page","limit":5}}}`)
	if resp["error"] != nil {
		t.Fatalf("tools/call error = %#v", resp["error"])
	}
	if !client.searchCalled {
		t.Fatal("Search was not called")
	}
	if client.searchQuery != "type=page" || client.searchLimit != 5 {
		t.Fatalf("Search called with query=%q limit=%d", client.searchQuery, client.searchLimit)
	}
	result := resp["result"].(map[string]any)
	if result["isError"] == true {
		t.Fatalf("isError = true: %#v", result)
	}
	content := result["content"].([]any)[0].(map[string]any)
	if content["type"] != "text" || !strings.Contains(content["text"].(string), "Roadmap") {
		t.Fatalf("content = %#v", content)
	}
}

func TestMCPCallRequiresRequiredStringArg(t *testing.T) {
	client := &fakeToolClient{}
	handler := NewHandler(Config{ClientToken: "client"}, client)
	resp := postMCP(t, handler, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"confluence_get_page","arguments":{}}}`)
	if client.pageCalled {
		t.Fatal("GetPage was called with missing page_id")
	}
	errObj := resp["error"].(map[string]any)
	if errObj["code"] != float64(-32602) {
		t.Fatalf("error = %#v, want -32602", errObj)
	}
}

func TestMCPCallWithNilClientReturnsError(t *testing.T) {
	handler := NewHandler(Config{ClientToken: "client"}, nil)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("tools/call panicked with nil client: %v", r)
		}
	}()
	resp := postMCP(t, handler, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"confluence_search","arguments":{"query":"type=page"}}}`)
	errObj := resp["error"].(map[string]any)
	if errObj["code"] != float64(-32602) {
		t.Fatalf("error = %#v, want -32602", errObj)
	}
	if !strings.Contains(errObj["message"].(string), "client is not configured") {
		t.Fatalf("error = %#v, want client configuration message", errObj)
	}
}

func postMCP(t *testing.T, h http.Handler, body string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer client")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp
}
