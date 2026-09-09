// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package harnesscli

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/nvidia/nemocua-cli/internal/openshell"
)

const (
	DefaultRunsDir    = "/app/.nemocua_runs"
	DefaultLogPath    = "/sandbox/logs/run_with_harness.log"
	targetMetadataRel = ".nemocua_cli_target.json"
)

var activeStates = map[string]struct{}{
	"starting":          {},
	"running":           {},
	"awaiting_feedback": {},
	"paused":            {},
}

type Runtime interface {
	Run(context.Context, ...string) (openshell.Result, error)
}

type Client struct {
	Runtime Runtime
}

type TaskSummary struct {
	TaskID        string `json:"task_id"`
	State         string `json:"state"`
	OriginalQuery string `json:"original_query"`
}

type LiteRequest struct {
	Service string
	Method  string
	Path    string
	JSON    string
	Params  []string
}

type LiteSessionStartOptions struct {
	SessionID string
	Force     bool
}

type LiteSessionTerminateOptions struct {
	Status        string
	CleanupPolicy string
}

type listResponse struct {
	Tasks []map[string]any `json:"tasks"`
}

type statusResponse struct {
	TaskID string `json:"task_id"`
	State  string `json:"state"`
}

func (c *Client) Start(ctx context.Context, target, taskID, query, runsDir string) error {
	runsDir = normalizeRunsDir(runsDir)
	if err := c.rejectConflictingActiveTask(ctx, target, taskID, runsDir); err != nil {
		return err
	}
	if query == "" {
		ok, err := c.taskExists(ctx, target, taskID, runsDir)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("task %s does not exist; pass --query to create a new task", taskID)
		}
	}

	command := buildBackgroundStartCommand(target, taskID, query, runsDir)
	if _, err := c.execShell(ctx, target, 5, command); err != nil {
		return err
	}

	_, err := c.waitForRunnableStatus(ctx, target, taskID, runsDir)
	return err
}

func (c *Client) Pause(ctx context.Context, target, taskID, runsDir string) error {
	_, err := c.execHarness(ctx, target, 30, runsDir, "pause", "--task-id", taskID)
	return err
}

func (c *Client) Stop(ctx context.Context, target, taskID, runsDir string) error {
	_, err := c.execHarness(ctx, target, 30, runsDir, "stop", "--task-id", taskID)
	return err
}

func (c *Client) Inject(ctx context.Context, target, taskID, message, runsDir string) error {
	_, err := c.execHarness(ctx, target, 30, runsDir, "inject", "--task-id", taskID, "--message", message)
	return err
}

func (c *Client) Respond(ctx context.Context, target, taskID, requestID, message, runsDir string) error {
	_, err := c.execHarness(ctx, target, 30, runsDir, "respond", "--task-id", taskID, "--request-id", requestID, "--message", message)
	return err
}

func (c *Client) Destroy(ctx context.Context, target, taskID, runsDir string) error {
	_, err := c.execHarness(ctx, target, 30, runsDir, "destroy", "--task-id", taskID)
	return err
}

func (c *Client) List(ctx context.Context, target, runsDir string) (json.RawMessage, error) {
	raw, err := c.readHarnessJSON(ctx, target, runsDir, "list")
	if err != nil {
		return nil, err
	}

	var payload listResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("decode harness list response: %w", err)
	}

	filtered := make([]map[string]any, 0, len(payload.Tasks))
	for _, task := range payload.Tasks {
		taskID, _ := task["task_id"].(string)
		if taskID == "" {
			continue
		}
		taskTarget, err := c.readTaskTarget(ctx, target, runsDir, taskID)
		if err != nil {
			return nil, err
		}
		if taskTarget == target {
			filtered = append(filtered, task)
		}
	}

	out, err := json.Marshal(listResponse{Tasks: filtered})
	if err != nil {
		return nil, fmt.Errorf("encode filtered harness list response: %w", err)
	}
	return out, nil
}

func (c *Client) Status(ctx context.Context, target, taskID, runsDir string) (json.RawMessage, error) {
	return c.readHarnessJSON(ctx, target, runsDir, "status", "--task-id", taskID)
}

func (c *Client) Result(ctx context.Context, target, taskID, runsDir string) (json.RawMessage, error) {
	return c.readHarnessJSON(ctx, target, runsDir, "result", "--task-id", taskID)
}

func (c *Client) Events(ctx context.Context, target, taskID string, limit int, runsDir string) (json.RawMessage, error) {
	args := []string{"events", "--task-id", taskID}
	if limit > 0 {
		args = append(args, "--limit", fmt.Sprintf("%d", limit))
	}
	return c.readHarnessJSON(ctx, target, runsDir, args...)
}

func (c *Client) Logs(ctx context.Context, target, taskID, runsDir, agentRuntime string, limit int) (string, error) {
	result, err := c.execShell(ctx, target, 5, buildLogsCommand(taskID, runsDir, agentRuntime))
	if err != nil {
		return "", err
	}
	output := strings.TrimRight(result.Stdout, "\n")
	if limit > 0 {
		output = tailLines(output, limit)
	}
	return output, nil
}

func (c *Client) LiteRequest(ctx context.Context, target string, req LiteRequest) (json.RawMessage, error) {
	req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
	req.Service = strings.TrimSpace(req.Service)
	req.Path = strings.TrimSpace(req.Path)

	if err := ValidateLiteRequest(req); err != nil {
		return nil, err
	}

	args := liteExecArgs(
		target,
		"request",
		"--service", req.Service,
		"--method", req.Method,
		"--path", req.Path,
	)
	if strings.TrimSpace(req.JSON) != "" {
		args = append(args, "--json", req.JSON)
	}
	for _, param := range req.Params {
		args = append(args, "--param", param)
	}

	result, err := c.Runtime.Run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(strings.TrimSpace(result.Stdout)), nil
}

func (c *Client) LiteSessionStart(ctx context.Context, target string, opts LiteSessionStartOptions) (json.RawMessage, error) {
	args := liteExecArgs(target, "start")
	if sessionID := strings.TrimSpace(opts.SessionID); sessionID != "" {
		args = append(args, "--session-id", sessionID)
	}
	if opts.Force {
		args = append(args, "--force")
	}

	result, err := c.Runtime.Run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(strings.TrimSpace(result.Stdout)), nil
}

func (c *Client) LiteSessionTerminate(ctx context.Context, target string, opts LiteSessionTerminateOptions) (json.RawMessage, error) {
	opts.Status = strings.TrimSpace(opts.Status)
	opts.CleanupPolicy = strings.TrimSpace(opts.CleanupPolicy)
	if err := ValidateLiteSessionTerminate(opts); err != nil {
		return nil, err
	}

	args := liteExecArgs(
		target,
		"terminate",
		"--status", opts.Status,
		"--cleanup-policy", opts.CleanupPolicy,
	)
	result, err := c.Runtime.Run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(strings.TrimSpace(result.Stdout)), nil
}

func (c *Client) ToolCatalog(ctx context.Context, target string, lightweight bool) (json.RawMessage, error) {
	var args []string
	if lightweight {
		args = liteExecArgs(target, "tools")
	} else {
		args = []string{
			"sandbox", "exec",
			"-n", target,
			"--no-tty",
			"--timeout", "30",
			"--",
			"python3", "/app/run.py", "--tools",
		}
	}

	result, err := c.Runtime.Run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(strings.TrimSpace(result.Stdout)), nil
}

func liteExecArgs(target string, runLiteArgs ...string) []string {
	args := []string{
		"sandbox", "exec",
		"-n", target,
		"--no-tty",
		"--timeout", "30",
		"--",
		"python3", "/app/run_lite.py",
	}
	args = append(args, runLiteArgs...)
	return args
}

func (c *Client) FeedbackList(ctx context.Context, target, taskID, runsDir string) (json.RawMessage, error) {
	return c.readHarnessJSON(ctx, target, runsDir, "feedback", "list", "--task-id", taskID)
}

func (c *Client) FeedbackShow(ctx context.Context, target, taskID, requestID, runsDir string) (json.RawMessage, error) {
	return c.readHarnessJSON(ctx, target, runsDir, "feedback", "show", "--task-id", taskID, "--request-id", requestID)
}

func (c *Client) PlanList(ctx context.Context, target, taskID, runsDir string) (json.RawMessage, error) {
	return c.readHarnessJSON(ctx, target, runsDir, "plan", "list", "--task-id", taskID)
}

func (c *Client) PlanShowLatest(ctx context.Context, target, taskID, runsDir string) (json.RawMessage, error) {
	return c.readHarnessJSON(ctx, target, runsDir, "plan", "show", "--task-id", taskID, "--latest")
}

func (c *Client) PlanShowVersion(ctx context.Context, target, taskID, version, runsDir string) (json.RawMessage, error) {
	return c.readHarnessJSON(ctx, target, runsDir, "plan", "show", "--task-id", taskID, "--version", version)
}

func (c *Client) ActiveTask(ctx context.Context, target, runsDir string) (*TaskSummary, error) {
	raw, err := c.List(ctx, target, runsDir)
	if err != nil {
		return nil, err
	}

	var payload listResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("decode filtered task list: %w", err)
	}

	for _, task := range payload.Tasks {
		taskID, _ := task["task_id"].(string)
		state, _ := task["state"].(string)
		query, _ := task["original_query"].(string)
		reason, _ := task["reason"].(string)
		if isActiveTaskState(state, reason) {
			return &TaskSummary{
				TaskID:        taskID,
				State:         state,
				OriginalQuery: query,
			}, nil
		}
	}
	return nil, nil
}

func isActiveTaskState(state, reason string) bool {
	state = strings.ToLower(strings.TrimSpace(state))
	reason = strings.ToLower(strings.TrimSpace(reason))
	if state == "paused" && reason == "stopped" {
		return false
	}
	_, ok := activeStates[state]
	return ok
}

func (c *Client) rejectConflictingActiveTask(ctx context.Context, target, taskID, runsDir string) error {
	active, err := c.ActiveTask(ctx, target, runsDir)
	if err != nil {
		return err
	}
	if active == nil || active.TaskID == "" || active.TaskID == taskID {
		return nil
	}
	return fmt.Errorf("sandbox %s already has active task %s in state %s; stop, destroy, or resume that task before starting %s", target, active.TaskID, active.State, taskID)
}

func (c *Client) taskExists(ctx context.Context, target, taskID, runsDir string) (bool, error) {
	raw, err := c.List(ctx, target, runsDir)
	if err != nil {
		return false, err
	}

	var payload listResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false, fmt.Errorf("decode filtered task list: %w", err)
	}
	for _, task := range payload.Tasks {
		if got, _ := task["task_id"].(string); got == taskID {
			return true, nil
		}
	}
	return false, nil
}

func (c *Client) waitForRunnableStatus(ctx context.Context, target, taskID, runsDir string) (json.RawMessage, error) {
	deadline := time.Now().Add(3 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		raw, err := c.Status(ctx, target, taskID, runsDir)
		if err == nil {
			var payload statusResponse
			if json.Unmarshal(raw, &payload) == nil {
				if _, ok := activeStates[payload.State]; ok || payload.State == "completed" || payload.State == "failed" || payload.State == "stopped" {
					return raw, nil
				}
			}
		}
		lastErr = err
		time.Sleep(200 * time.Millisecond)
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("task %s did not become visible in harness status before timeout", taskID)
}

func (c *Client) readTaskTarget(ctx context.Context, target, runsDir, taskID string) (string, error) {
	script := fmt.Sprintf(
		"if [ -f %s ]; then cat %s; fi",
		shellQuote(taskMetadataPath(runsDir, taskID)),
		shellQuote(taskMetadataPath(runsDir, taskID)),
	)
	result, err := c.execShell(ctx, target, 5, script)
	if err != nil {
		return "", err
	}

	type taskMetadata struct {
		TargetID string `json:"target_id"`
	}
	var metadata taskMetadata
	if strings.TrimSpace(result.Stdout) == "" {
		return "", nil
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(result.Stdout)), &metadata); err != nil {
		return "", fmt.Errorf("decode task target metadata for %s: %w", taskID, err)
	}
	return metadata.TargetID, nil
}

func (c *Client) readHarnessJSON(ctx context.Context, target, runsDir string, harnessArgs ...string) (json.RawMessage, error) {
	result, err := c.execHarness(ctx, target, 30, runsDir, harnessArgs...)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(strings.TrimSpace(result.Stdout)), nil
}

func (c *Client) execHarness(ctx context.Context, target string, timeoutSeconds int, runsDir string, harnessArgs ...string) (openshell.Result, error) {
	args := []string{
		"sandbox", "exec",
		"-n", target,
		"--no-tty",
		"--timeout", fmt.Sprintf("%d", timeoutSeconds),
		"--",
		"python3",
		"/app/run_with_harness.py",
		"--runs-dir", normalizeRunsDir(runsDir),
	}
	args = append(args, harnessArgs...)
	return c.Runtime.Run(ctx, args...)
}

func (c *Client) execShell(ctx context.Context, target string, timeoutSeconds int, command string) (openshell.Result, error) {
	return c.Runtime.Run(
		ctx,
		"sandbox", "exec",
		"-n", target,
		"--no-tty",
		"--timeout", fmt.Sprintf("%d", timeoutSeconds),
		"--",
		"sh", "-lc", command,
	)
}

func ValidateLiteRequest(req LiteRequest) error {
	req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
	req.Service = strings.TrimSpace(req.Service)
	req.Path = strings.TrimSpace(req.Path)
	switch req.Service {
	case "computer", "browser", "terminal":
	default:
		return fmt.Errorf("lite request --service must be one of computer, browser, or terminal")
	}
	if req.Method == "" {
		return fmt.Errorf("lite request --method is required")
	}
	if req.Path == "" {
		return fmt.Errorf("lite request --path is required")
	}
	if !strings.HasPrefix(req.Path, "/") {
		return fmt.Errorf("lite request --path must start with /")
	}
	if strings.TrimSpace(req.JSON) != "" && !json.Valid([]byte(req.JSON)) {
		return fmt.Errorf("lite request --json must be valid JSON")
	}
	for _, param := range req.Params {
		if !strings.Contains(param, "=") {
			return fmt.Errorf("lite request --param must use key=value")
		}
	}
	return nil
}

func ValidateLiteSessionTerminate(opts LiteSessionTerminateOptions) error {
	switch strings.TrimSpace(opts.Status) {
	case "success", "failed", "interrupted":
	default:
		return fmt.Errorf("lite session terminate --status must be one of success, failed, or interrupted")
	}
	switch strings.TrimSpace(opts.CleanupPolicy) {
	case "preserve", "reset", "destroy":
	default:
		return fmt.Errorf("lite session terminate --cleanup-policy must be one of preserve, reset, or destroy")
	}
	return nil
}

func buildBackgroundStartCommand(target, taskID, query, runsDir string) string {
	metadataJSON := fmt.Sprintf(`{"target_id":%q}`, target)
	args := []string{
		"python3",
		"/app/run_with_harness.py",
		"--runs-dir", normalizeRunsDir(runsDir),
		"start",
		"--task-id", taskID,
	}
	if query != "" {
		args = append(args, "--query", query)
	}

	quotedArgs := make([]string, 0, len(args))
	for _, arg := range args {
		quotedArgs = append(quotedArgs, shellQuote(arg))
	}

	return fmt.Sprintf(
		"mkdir -p /sandbox/logs %s && printf '%%s\\n' %s > %s && if [ -f /app/runtime.env ]; then . /app/runtime.env; fi && nohup %s >%s 2>&1 </dev/null &",
		shellQuote(path.Join(normalizeRunsDir(runsDir), taskID)),
		shellQuote(metadataJSON),
		shellQuote(taskMetadataPath(runsDir, taskID)),
		strings.Join(quotedArgs, " "),
		shellQuote(DefaultLogPath),
	)
}

func normalizeRunsDir(runsDir string) string {
	if strings.TrimSpace(runsDir) == "" {
		return DefaultRunsDir
	}
	return runsDir
}

func taskMetadataPath(runsDir, taskID string) string {
	return path.Join(normalizeRunsDir(runsDir), taskID, targetMetadataRel)
}

func buildLogsCommand(taskID, runsDir, agentRuntime string) string {
	parts := []string{
		"emit_file() { label=\"$1\"; path=\"$2\"; if [ -f \"$path\" ]; then printf '===== %s =====\\n' \"$label\"; cat \"$path\"; printf '\\n'; fi; }",
		"emit_file 'harness' " + shellQuote(DefaultLogPath),
	}
	if agentRuntime == "codex" {
		manifestPath := path.Join(normalizeRunsDir(runsDir), taskID, "manifest.json")
		python := strings.Join([]string{
			"import json,sys",
			"m=json.load(open(sys.argv[1]))",
			"ref=m.get('latest_log_ref') or {}",
			"pairs=(('codex stdout', ref.get('stdout_path')), ('codex stderr', ref.get('stderr_path')))",
			"[print(label+'\\t'+path) for label,path in pairs if path]",
		}, "; ")
		parts = append(parts,
			"manifest="+shellQuote(manifestPath),
			"if [ -f \"$manifest\" ]; then python3 -c "+shellQuote(python)+" \"$manifest\" | while IFS=\"$(printf '\\t')\" read -r label path; do emit_file \"$label\" \"$path\"; done; fi",
		)
	}
	return strings.Join(parts, "; ")
}

func tailLines(output string, limit int) string {
	if limit <= 0 || output == "" {
		return output
	}
	lines := strings.Split(output, "\n")
	if len(lines) <= limit {
		return output
	}
	return strings.Join(lines[len(lines)-limit:], "\n")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}
