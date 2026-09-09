// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package harnesscli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nvidia/nemocua-cli/internal/openshell"
)

type fakeRuntime struct {
	argsHistory [][]string
	results     []openshell.Result
	errs        []error
	err         error
}

func (f *fakeRuntime) Run(_ context.Context, args ...string) (openshell.Result, error) {
	f.argsHistory = append(f.argsHistory, append([]string(nil), args...))
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		result := openshell.Result{}
		if len(f.results) > 0 {
			result = f.results[0]
			f.results = f.results[1:]
		}
		return result, err
	}
	if len(f.results) > 0 {
		result := f.results[0]
		f.results = f.results[1:]
		return result, f.err
	}
	return openshell.Result{}, f.err
}

func TestToolCatalogInvokesRunPyForFullSandbox(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: " {\"version\":1,\"tools\":[]}\n"}}}
	client := &Client{Runtime: runtime}

	raw, err := client.ToolCatalog(t.Context(), "sbx_full", false)
	if err != nil {
		t.Fatalf("ToolCatalog() error = %v", err)
	}

	wantArgs := []string{
		"sandbox", "exec", "-n", "sbx_full", "--no-tty", "--timeout", "30", "--",
		"python3", "/app/run.py", "--tools",
	}
	if len(runtime.argsHistory) != 1 {
		t.Fatalf("runtime calls = %d, want 1", len(runtime.argsHistory))
	}
	if strings.Join(runtime.argsHistory[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %#v, want %#v", runtime.argsHistory[0], wantArgs)
	}
	if string(raw) != `{"version":1,"tools":[]}` {
		t.Fatalf("raw = %q", string(raw))
	}
}

func TestToolCatalogInvokesRunLiteToolsForLightweightSandbox(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: " {\"version\":1,\"tools\":[]}\n"}}}
	client := &Client{Runtime: runtime}

	if _, err := client.ToolCatalog(t.Context(), "sbx_lite", true); err != nil {
		t.Fatalf("ToolCatalog() error = %v", err)
	}

	wantArgs := []string{
		"sandbox", "exec", "-n", "sbx_lite", "--no-tty", "--timeout", "30", "--",
		"python3", "/app/run_lite.py", "tools",
	}
	if len(runtime.argsHistory) != 1 {
		t.Fatalf("runtime calls = %d, want 1", len(runtime.argsHistory))
	}
	if strings.Join(runtime.argsHistory[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %#v, want %#v", runtime.argsHistory[0], wantArgs)
	}
}

func TestStartLaunchesHarnessEntrypoint(t *testing.T) {
	runtime := &fakeRuntime{
		results: []openshell.Result{
			{Stdout: `{"tasks":[]}`},
			{},
			{Stdout: `{"task_id":"task-1","state":"running"}`},
		},
	}

	client := &Client{Runtime: runtime}
	if err := client.Start(t.Context(), "sbx_123", "task-1", "open settings", ""); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	if len(runtime.argsHistory) != 3 {
		t.Fatalf("runtime calls = %d, want 3", len(runtime.argsHistory))
	}
	got := strings.Join(runtime.argsHistory[1], " ")
	if !strings.Contains(got, "if [ -f /app/runtime.env ]; then . /app/runtime.env; fi") {
		t.Fatalf("start args did not source runtime.env: %q", got)
	}
	if !strings.Contains(got, "nohup 'python3' '/app/run_with_harness.py' '--runs-dir' '/app/.nemocua_runs' 'start' '--task-id' 'task-1' '--query' 'open settings' >'/sandbox/logs/run_with_harness.log'") {
		t.Fatalf("start args = %q", got)
	}
}

func TestStartResumeMissingTaskReturnsHelpfulError(t *testing.T) {
	runtime := &fakeRuntime{
		results: []openshell.Result{
			{Stdout: `{"tasks":[]}`},
			{Stdout: `{"tasks":[]}`},
		},
	}
	client := &Client{Runtime: runtime}

	err := client.Start(t.Context(), "sbx_123", "task-missing", "", "")

	if err == nil || !strings.Contains(err.Error(), `task task-missing does not exist; pass --query to create a new task`) {
		t.Fatalf("Start() error = %v", err)
	}
	for _, args := range runtime.argsHistory {
		if strings.Contains(strings.Join(args, " "), "nohup") {
			t.Fatalf("Start() launched missing resume task, args = %#v", args)
		}
	}
}

func TestLiteRequestInvokesRunLiteWithDirectRequestFlags(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: " {\"ok\":true}\n"}}}
	client := &Client{Runtime: runtime}

	raw, err := client.LiteRequest(t.Context(), "sbx_lite", LiteRequest{
		Service: " browser ",
		Method:  "post",
		Path:    " /navigation/go_to_url ",
		JSON:    `{"session_id":"browser-1","url":"https://example.com"}`,
		Params:  []string{"wait=true"},
	})
	if err != nil {
		t.Fatalf("LiteRequest() error = %v", err)
	}

	wantArgs := []string{
		"sandbox", "exec", "-n", "sbx_lite", "--no-tty", "--timeout", "30", "--",
		"python3", "/app/run_lite.py", "request",
		"--service", "browser",
		"--method", "POST",
		"--path", "/navigation/go_to_url",
		"--json", `{"session_id":"browser-1","url":"https://example.com"}`,
		"--param", "wait=true",
	}
	if len(runtime.argsHistory) != 1 {
		t.Fatalf("runtime calls = %d, want 1", len(runtime.argsHistory))
	}
	if strings.Join(runtime.argsHistory[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %#v, want %#v", runtime.argsHistory[0], wantArgs)
	}
	if string(raw) != `{"ok":true}` {
		t.Fatalf("raw = %q", string(raw))
	}
}

func TestLiteSessionStartInvokesRunLiteStartWithSessionID(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: " {\"session_id\":\"smoke-lite-1\"}\n"}}}
	client := &Client{Runtime: runtime}

	raw, err := client.LiteSessionStart(t.Context(), "sbx_lite", LiteSessionStartOptions{SessionID: " smoke-lite-1 "})
	if err != nil {
		t.Fatalf("LiteSessionStart() error = %v", err)
	}

	wantArgs := []string{
		"sandbox", "exec", "-n", "sbx_lite", "--no-tty", "--timeout", "30", "--",
		"python3", "/app/run_lite.py", "start",
		"--session-id", "smoke-lite-1",
	}
	if len(runtime.argsHistory) != 1 {
		t.Fatalf("runtime calls = %d, want 1", len(runtime.argsHistory))
	}
	if strings.Join(runtime.argsHistory[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %#v, want %#v", runtime.argsHistory[0], wantArgs)
	}
	if string(raw) != `{"session_id":"smoke-lite-1"}` {
		t.Fatalf("raw = %q", string(raw))
	}
}

func TestLiteSessionStartOmitsEmptySessionID(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: `{"status":"running"}`}}}
	client := &Client{Runtime: runtime}

	if _, err := client.LiteSessionStart(t.Context(), "sbx_lite", LiteSessionStartOptions{SessionID: "   "}); err != nil {
		t.Fatalf("LiteSessionStart() error = %v", err)
	}

	wantArgs := []string{
		"sandbox", "exec", "-n", "sbx_lite", "--no-tty", "--timeout", "30", "--",
		"python3", "/app/run_lite.py", "start",
	}
	if strings.Join(runtime.argsHistory[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %#v, want %#v", runtime.argsHistory[0], wantArgs)
	}
}

func TestLiteSessionStartPassesForce(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: `{"session_id":"new","replaced_session":{"session_id":"old"}}`}}}
	client := &Client{Runtime: runtime}

	raw, err := client.LiteSessionStart(t.Context(), "sbx_lite", LiteSessionStartOptions{
		SessionID: " new ",
		Force:     true,
	})
	if err != nil {
		t.Fatalf("LiteSessionStart() error = %v", err)
	}

	wantArgs := []string{
		"sandbox", "exec", "-n", "sbx_lite", "--no-tty", "--timeout", "30", "--",
		"python3", "/app/run_lite.py", "start",
		"--session-id", "new",
		"--force",
	}
	if strings.Join(runtime.argsHistory[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %#v, want %#v", runtime.argsHistory[0], wantArgs)
	}
	if string(raw) != `{"session_id":"new","replaced_session":{"session_id":"old"}}` {
		t.Fatalf("raw = %q", string(raw))
	}
}

func TestLiteSessionTerminateInvokesRunLiteTerminate(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: `{"status":"success","bundle":"bundle.zip"}`}}}
	client := &Client{Runtime: runtime}

	raw, err := client.LiteSessionTerminate(t.Context(), "sbx_lite", LiteSessionTerminateOptions{
		Status:        "failed",
		CleanupPolicy: "reset",
	})
	if err != nil {
		t.Fatalf("LiteSessionTerminate() error = %v", err)
	}

	wantArgs := []string{
		"sandbox", "exec", "-n", "sbx_lite", "--no-tty", "--timeout", "30", "--",
		"python3", "/app/run_lite.py", "terminate",
		"--status", "failed",
		"--cleanup-policy", "reset",
	}
	if strings.Join(runtime.argsHistory[0], "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("args = %#v, want %#v", runtime.argsHistory[0], wantArgs)
	}
	if string(raw) != `{"status":"success","bundle":"bundle.zip"}` {
		t.Fatalf("raw = %q", string(raw))
	}
}

func TestValidateLiteSessionTerminateRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		opts LiteSessionTerminateOptions
		want string
	}{
		{
			name: "status",
			opts: LiteSessionTerminateOptions{Status: "done", CleanupPolicy: "preserve"},
			want: "--status must be one of success, failed, or interrupted",
		},
		{
			name: "cleanup policy",
			opts: LiteSessionTerminateOptions{Status: "success", CleanupPolicy: "keep"},
			want: "--cleanup-policy must be one of preserve, reset, or destroy",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateLiteSessionTerminate(tt.opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateLiteSessionTerminate() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestValidateLiteRequestRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		req  LiteRequest
		want string
	}{
		{
			name: "service",
			req:  LiteRequest{Service: "mail", Method: "GET", Path: "/debug/health"},
			want: "--service",
		},
		{
			name: "method",
			req:  LiteRequest{Service: "computer", Path: "/debug/health"},
			want: "--method",
		},
		{
			name: "path",
			req:  LiteRequest{Service: "computer", Method: "GET", Path: "debug/health"},
			want: "must start with /",
		},
		{
			name: "json",
			req:  LiteRequest{Service: "browser", Method: "POST", Path: "/navigation/go_to_url", JSON: `{"session_id":`},
			want: "--json",
		},
		{
			name: "param",
			req:  LiteRequest{Service: "terminal", Method: "GET", Path: "/debug/health", Params: []string{"verbose"}},
			want: "--param",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateLiteRequest(tt.req)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateLiteRequest() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestStopUsesHarnessCommand(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{}}}
	client := &Client{Runtime: runtime}

	if err := client.Stop(t.Context(), "sbx_123", "task-1", "/tmp/runs"); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}

	got := strings.Join(runtime.argsHistory[0], " ")
	if !strings.Contains(got, "python3 /app/run_with_harness.py --runs-dir /tmp/runs stop --task-id task-1") {
		t.Fatalf("args = %q", got)
	}
}

func TestLogsReadsHarnessLogForDefaultSandbox(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: "===== harness =====\nharness line\n"}}}
	client := &Client{Runtime: runtime}

	output, err := client.Logs(t.Context(), "sbx_123", "task-1", "", "", 0)
	if err != nil {
		t.Fatalf("Logs() error = %v", err)
	}
	if output != "===== harness =====\nharness line" {
		t.Fatalf("output = %q", output)
	}
	got := strings.Join(runtime.argsHistory[0], " ")
	if !strings.Contains(got, "cat \"$path\"") || !strings.Contains(got, DefaultLogPath) {
		t.Fatalf("args = %q", got)
	}
	for _, arg := range runtime.argsHistory[0] {
		if strings.ContainsAny(arg, "\n\r") {
			t.Fatalf("args contain newline/carriage return: %#v", runtime.argsHistory[0])
		}
	}
	if strings.Contains(got, "manifest.json") {
		t.Fatalf("default logs should not read manifest: %q", got)
	}
}

func TestLogsReadsCodexManifestLogRefs(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: "===== harness =====\nharness\n===== codex stdout =====\nout\n===== codex stderr =====\nerr\n"}}}
	client := &Client{Runtime: runtime}

	output, err := client.Logs(t.Context(), "sbx_123", "task-1", "/runs", "codex", 0)
	if err != nil {
		t.Fatalf("Logs() error = %v", err)
	}
	for _, want := range []string{"===== harness =====", "===== codex stdout =====", "===== codex stderr ====="} {
		if !strings.Contains(output, want) {
			t.Fatalf("output missing %q: %q", want, output)
		}
	}
	got := strings.Join(runtime.argsHistory[0], " ")
	if !strings.Contains(got, "/runs/task-1/manifest.json") {
		t.Fatalf("args = %q", got)
	}
	if !strings.Contains(got, "latest_log_ref") || !strings.Contains(got, "stdout_path") || !strings.Contains(got, "stderr_path") {
		t.Fatalf("args = %q", got)
	}
}

func TestLogsTailsCombinedOutput(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: "one\ntwo\nthree\n"}}}
	client := &Client{Runtime: runtime}

	output, err := client.Logs(t.Context(), "sbx_123", "task-1", "", "", 2)
	if err != nil {
		t.Fatalf("Logs() error = %v", err)
	}
	if output != "two\nthree" {
		t.Fatalf("output = %q, want tail", output)
	}
}

func TestLogsAllowsMissingFilesToProduceEmptyOutput(t *testing.T) {
	runtime := &fakeRuntime{results: []openshell.Result{{Stdout: "\n"}}}
	client := &Client{Runtime: runtime}

	output, err := client.Logs(t.Context(), "sbx_123", "task-1", "/runs", "codex", 0)
	if err != nil {
		t.Fatalf("Logs() error = %v", err)
	}
	if output != "" {
		t.Fatalf("output = %q, want empty", output)
	}
}

func TestListFiltersByTargetMetadata(t *testing.T) {
	listJSON := `{"tasks":[{"task_id":"task-1","state":"running"},{"task_id":"task-2","state":"completed"}]}`
	runtime := &fakeRuntime{
		results: []openshell.Result{
			{Stdout: listJSON},
			{Stdout: `{"target_id":"sbx_123"}`},
			{Stdout: `{"target_id":"other"}`},
		},
	}
	client := &Client{Runtime: runtime}

	raw, err := client.List(t.Context(), "sbx_123", "")
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	var payload struct {
		Tasks []map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if len(payload.Tasks) != 1 {
		t.Fatalf("len(tasks) = %d, want 1", len(payload.Tasks))
	}
}

func TestActiveTaskReturnsRunningTask(t *testing.T) {
	listJSON := `{"tasks":[{"task_id":"task-1","state":"running","original_query":"hello"}]}`
	runtime := &fakeRuntime{
		results: []openshell.Result{
			{Stdout: listJSON},
			{Stdout: `{"target_id":"sbx_123"}`},
		},
	}
	client := &Client{Runtime: runtime}

	task, err := client.ActiveTask(t.Context(), "sbx_123", "")
	if err != nil {
		t.Fatalf("ActiveTask() error = %v", err)
	}
	if task == nil || task.TaskID != "task-1" {
		t.Fatalf("task = %#v", task)
	}
}

func TestActiveTaskIgnoresPausedTaskStoppedByOperator(t *testing.T) {
	listJSON := `{"tasks":[{"task_id":"task-1","state":"paused","reason":"stopped","original_query":"hello"}]}`
	runtime := &fakeRuntime{
		results: []openshell.Result{
			{Stdout: listJSON},
			{Stdout: `{"target_id":"sbx_123"}`},
		},
	}
	client := &Client{Runtime: runtime}

	task, err := client.ActiveTask(t.Context(), "sbx_123", "")
	if err != nil {
		t.Fatalf("ActiveTask() error = %v", err)
	}
	if task != nil {
		t.Fatalf("task = %#v, want nil", task)
	}
}
