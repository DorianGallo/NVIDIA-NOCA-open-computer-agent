// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package confluence

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestClientSearchUsesCQLAndBasicAuth(t *testing.T) {
	var gotPath, gotCQL, gotLimit, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotCQL = r.URL.Query().Get("cql")
		gotLimit = r.URL.Query().Get("limit")
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]any{{
				"title": "Roadmap",
				"url":   "/wiki/spaces/ENG/pages/123/Roadmap",
				"content": map[string]any{
					"id":    "123",
					"type":  "page",
					"title": "Roadmap",
					"space": map[string]any{"key": "ENG", "name": "Engineering"},
				},
				"excerpt": "planning page",
			}},
			"size": 1,
		})
	}))
	defer srv.Close()

	client := NewClient(Config{SiteURL: srv.URL + "/wiki", Email: "user@example.com", APIToken: "secret"}, srv.Client())
	result, err := client.Search(t.Context(), "type=page AND text~roadmap", 7)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if gotPath != "/wiki/rest/api/search" || gotCQL != "type=page AND text~roadmap" || gotLimit != "7" {
		t.Fatalf("request path/query = %s cql=%q limit=%q", gotPath, gotCQL, gotLimit)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("user@example.com:secret"))
	if gotAuth != wantAuth {
		t.Fatalf("Authorization = %q, want basic auth", gotAuth)
	}
	if len(result.Results) != 1 || result.Results[0].Content.ID != "123" {
		t.Fatalf("Search results = %+v", result.Results)
	}
}

func TestClientGetPageChildrenAndSpace(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		switch r.URL.Path {
		case "/wiki/api/v2/pages/123":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "123", "title": "Roadmap", "_links": map[string]any{"webui": "/pages/123"}})
		case "/wiki/api/v2/pages/123/children":
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": "124", "title": "Child", "type": "page", "spaceId": "42"}}})
		case "/wiki/api/v2/spaces":
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"id": "42", "key": "ENG", "name": "Engineering"}}})
		default:
			t.Fatalf("unexpected path %s", r.URL.RequestURI())
		}
	}))
	defer srv.Close()

	client := NewClient(Config{SiteURL: srv.URL + "/wiki", Email: "user@example.com", APIToken: "secret"}, srv.Client())
	page, err := client.GetPage(t.Context(), " 123 ", "storage")
	if err != nil || page.ID != "123" {
		t.Fatalf("GetPage() = %+v, %v", page, err)
	}
	children, err := client.GetPageChildren(t.Context(), " 123 ", 3)
	if err != nil || len(children.Results) != 1 || children.Results[0].ID != "124" {
		t.Fatalf("GetPageChildren() = %+v, %v", children, err)
	}
	space, err := client.GetSpaceByKey(t.Context(), "ENG")
	if err != nil || space.Key != "ENG" {
		t.Fatalf("GetSpaceByKey() = %+v, %v", space, err)
	}
	got := strings.Join(paths, "\n")
	for _, want := range []string{
		"/wiki/api/v2/pages/123?body-format=storage",
		"/wiki/api/v2/pages/123/children?limit=3",
		"/wiki/api/v2/spaces?keys=ENG&limit=1",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("paths missing %q:\n%s", want, got)
		}
	}
}

func TestClientBoundsSearchAndChildrenLimits(t *testing.T) {
	tests := []struct {
		name  string
		limit int
		want  string
	}{
		{"zero", 0, "25"},
		{"negative", -7, "25"},
		{"default max", defaultMaxLimit, "25"},
		{"over max", defaultMaxLimit + 1, "25"},
	}

	for _, tt := range tests {
		t.Run("search "+tt.name, func(t *testing.T) {
			var gotLimit string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/wiki/rest/api/search" {
					t.Fatalf("path = %s, want search", r.URL.Path)
				}
				gotLimit = r.URL.Query().Get("limit")
				_ = json.NewEncoder(w).Encode(SearchResult{})
			}))
			defer srv.Close()

			client := NewClient(Config{SiteURL: srv.URL + "/wiki", Email: "user@example.com", APIToken: "secret"}, srv.Client())
			if _, err := client.Search(t.Context(), "type=page", tt.limit); err != nil {
				t.Fatalf("Search() error = %v", err)
			}
			if gotLimit != tt.want {
				t.Fatalf("Search limit for %d = %q, want %q", tt.limit, gotLimit, tt.want)
			}
		})

		t.Run("children "+tt.name, func(t *testing.T) {
			var gotLimit string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/wiki/api/v2/pages/123/children" {
					t.Fatalf("path = %s, want children", r.URL.Path)
				}
				gotLimit = r.URL.Query().Get("limit")
				_ = json.NewEncoder(w).Encode(ChildrenResult{})
			}))
			defer srv.Close()

			client := NewClient(Config{SiteURL: srv.URL + "/wiki", Email: "user@example.com", APIToken: "secret"}, srv.Client())
			if _, err := client.GetPageChildren(t.Context(), "123", tt.limit); err != nil {
				t.Fatalf("GetPageChildren() error = %v", err)
			}
			if gotLimit != tt.want {
				t.Fatalf("GetPageChildren limit for %d = %q, want %q", tt.limit, gotLimit, tt.want)
			}
		})
	}
}

func TestClientSearchUsesDefaultHTTPClientWhenNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wiki/rest/api/search" {
			t.Fatalf("path = %s, want search", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(SearchResult{
			Results: []SearchItem{{Content: SearchContent{ID: "123"}}},
			Size:    1,
		})
	}))
	defer srv.Close()

	client := NewClient(Config{SiteURL: srv.URL + "/wiki", Email: "user@example.com", APIToken: "secret"}, nil)
	if client.httpClient == nil {
		t.Fatal("httpClient = nil, want default client")
	}
	result, err := client.Search(t.Context(), "type=page", 1)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(result.Results) != 1 || result.Results[0].Content.ID != "123" {
		t.Fatalf("Search results = %+v", result.Results)
	}
}

func TestClientErrorDoesNotLeakCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"user@example.com secret-token Authorization nope"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := NewClient(Config{SiteURL: srv.URL + "/wiki", Email: "user@example.com", APIToken: "secret-token"}, srv.Client())
	_, err := client.Search(t.Context(), "type=page", 1)
	if err == nil {
		t.Fatal("Search() error = nil, want unauthorized error")
	}
	if strings.Contains(err.Error(), "user@example.com") || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "Authorization") {
		t.Fatalf("error leaked credential: %v", err)
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("error = %v, want status code", err)
	}
}

func TestClientResponseJSONContract(t *testing.T) {
	tests := []struct {
		typ  reflect.Type
		tags map[string]string
	}{
		{reflect.TypeOf(SearchResult{}), map[string]string{"Size": "size,omitempty"}},
		{reflect.TypeOf(SearchItem{}), map[string]string{"Title": "title,omitempty", "URL": "url,omitempty", "Content": "content,omitempty", "Excerpt": "excerpt,omitempty"}},
		{reflect.TypeOf(SearchContent{}), map[string]string{"ID": "id,omitempty", "Type": "type,omitempty", "Title": "title,omitempty", "Space": "space,omitempty"}},
		{reflect.TypeOf(SearchSpace{}), map[string]string{"Key": "key,omitempty", "Name": "name,omitempty"}},
		{reflect.TypeOf(Page{}), map[string]string{"ID": "id,omitempty", "Status": "status,omitempty", "Title": "title,omitempty", "SpaceID": "spaceId,omitempty", "Body": "body,omitempty", "Links": "_links,omitempty"}},
		{reflect.TypeOf(Child{}), map[string]string{"ID": "id,omitempty", "Status": "status,omitempty", "Title": "title,omitempty", "Type": "type,omitempty", "SpaceID": "spaceId,omitempty", "Position": "childPosition,omitempty"}},
		{reflect.TypeOf(Space{}), map[string]string{"ID": "id,omitempty", "Key": "key,omitempty", "Name": "name,omitempty", "Type": "type,omitempty", "Meta": "metadata,omitempty"}},
	}
	for _, tt := range tests {
		for fieldName, want := range tt.tags {
			field, ok := tt.typ.FieldByName(fieldName)
			if !ok {
				t.Fatalf("%s missing field %s", tt.typ.Name(), fieldName)
			}
			if got := field.Tag.Get("json"); got != want {
				t.Fatalf("%s.%s json tag = %q, want %q", tt.typ.Name(), fieldName, got, want)
			}
		}
	}

	var children ChildrenResult
	if err := json.Unmarshal([]byte(`{"results":[{"id":"124","status":"current","childPosition":9}]}`), &children); err != nil {
		t.Fatalf("Unmarshal child error = %v", err)
	}
	if children.Results[0].Status != "current" || children.Results[0].Position != 9 {
		t.Fatalf("child = %+v", children.Results[0])
	}

	var spaces spacesResponse
	if err := json.Unmarshal([]byte(`{"results":[{"id":"42","metadata":{"labels":["eng"]}}]}`), &spaces); err != nil {
		t.Fatalf("Unmarshal space error = %v", err)
	}
	if spaces.Results[0].Meta["labels"] == nil {
		t.Fatalf("space = %+v", spaces.Results[0])
	}
}
