// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/harnesscli"
	"github.com/nvidia/nemocua-cli/internal/sandbox"
)

var taskCmd = &cobra.Command{
	Use:   "task",
	Short: "Manage persisted harness tasks and lightweight service requests",
}

var taskRunsDir = harnesscli.DefaultRunsDir

var taskListCmd = &cobra.Command{
	Use:   "list <target>",
	Short: "List persisted tasks for a target",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskList(cmd, args[0])
	},
}

var taskStartCmd = &cobra.Command{
	Use:   "start <target> --task-id <id> [--query \"...\"]",
	Short: "Start a new task with --query, or resume an existing task without it",
	Long:  "Start a persisted harness task. Use --query when creating a brand-new task, and omit --query when resuming an existing task with the same --task-id.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskStart(cmd, args[0])
	},
}

var taskPauseCmd = &cobra.Command{
	Use:   "pause <target>",
	Short: "Pause a running task cooperatively",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskPause(cmd, args[0])
	},
}

var taskStopCmd = &cobra.Command{
	Use:   "stop <target>",
	Short: "Stop a running task cooperatively",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskStop(cmd, args[0])
	},
}

var taskStatusCmd = &cobra.Command{
	Use:   "status <target>",
	Short: "Query persisted task state",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskStatus(cmd, args[0])
	},
}

var taskResultCmd = &cobra.Command{
	Use:   "result <target>",
	Short: "Read persisted task result",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskResult(cmd, args[0])
	},
}

var taskEventsCmd = &cobra.Command{
	Use:   "events <target> --task-id <id> [--limit N]",
	Short: "Read persisted task events for a required --task-id",
	Long:  "Read persisted task events. --task-id is required. If --limit is provided, it must be a positive integer.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskEvents(cmd, args[0])
	},
}

var taskLogsCmd = &cobra.Command{
	Use:   "logs <target> --task-id <id> [--limit N]",
	Short: "Read raw sandbox task logs",
	Long:  "Read raw sandbox task logs. --task-id is required. If --limit is provided, it must be a positive integer.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskLogs(cmd, args[0])
	},
}

var taskInjectCmd = &cobra.Command{
	Use:   "inject <target> --task-id <id> --message \"...\"",
	Short: "Inject a required user correction message and trigger replanning",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskInject(cmd, args[0])
	},
}

var taskViewCmd = &cobra.Command{
	Use:   "view <target> [--segment]",
	Short: "Capture a lightweight view of the target without persisted task state",
	Long:  "Capture a lightweight stateless view of the target. This command does not use --task-id and does not read or mutate persisted harness task state.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskView(cmd, args[0])
	},
}

var taskSendCmd = &cobra.Command{
	Use:   "send <target> --service <computer|browser|terminal> --method <HTTP_METHOD> --path <service-path> [--json '<body>'] [--param key=value]...",
	Short: "Send one lightweight stateless service request to the target",
	Long:  "Send one lightweight stateless service request to the target. This command does not use --task-id and does not read or mutate persisted harness task state.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskSend(cmd, args[0])
	},
}

var taskSessionCmd = &cobra.Command{
	Use:   "session",
	Short: "Manage lightweight Lite sessions for a target",
}

var taskSessionStartCmd = &cobra.Command{
	Use:   "start <target> [--session-id <id>] [--force]",
	Short: "Start a lightweight Lite session",
	Long:  "Start a lightweight Lite session for a target. If --session-id is omitted, Lite mode generates one. Use --force to replace an existing running Lite session.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskSessionStart(cmd, args[0])
	},
}

var taskSessionTerminateCmd = &cobra.Command{
	Use:   "terminate <target> [--status success|failed|interrupted] [--cleanup-policy preserve|reset|destroy]",
	Short: "Terminate a lightweight Lite session",
	Long:  "Terminate a lightweight Lite session, finalize observability artifacts, and apply the requested cleanup policy.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskSessionTerminate(cmd, args[0])
	},
}

var taskRespondCmd = &cobra.Command{
	Use:   "respond <target> --task-id <id> --request-id <id> --message \"...\"",
	Short: "Answer a pending feedback request with required request and message flags",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskRespond(cmd, args[0])
	},
}

var taskDestroyCmd = &cobra.Command{
	Use:   "destroy <target>",
	Short: "Destroy a persisted task and its artifacts",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskDestroy(cmd, args[0])
	},
}

var taskFeedbackCmd = &cobra.Command{
	Use:   "feedback",
	Short: "Inspect persisted feedback requests",
}

var taskFeedbackListCmd = &cobra.Command{
	Use:   "list <target>",
	Short: "List feedback requests for a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskFeedbackList(cmd, args[0])
	},
}

var taskFeedbackShowCmd = &cobra.Command{
	Use:   "show <target> --task-id <id> --request-id <id>",
	Short: "Show a specific feedback request using required task and request IDs",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskFeedbackShow(cmd, args[0])
	},
}

var taskPlanCmd = &cobra.Command{
	Use:   "plan",
	Short: "Inspect persisted task plans",
}

var taskPlanListCmd = &cobra.Command{
	Use:   "list <target>",
	Short: "List plan versions for a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskPlanList(cmd, args[0])
	},
}

var taskPlanShowCmd = &cobra.Command{
	Use:   "show <target> --task-id <id> (--latest | --version <v>)",
	Short: "Show the latest plan or one specific version; exactly one selector is required",
	Long:  "Show a persisted plan. --task-id is required, and exactly one of --latest or --version must be provided.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTaskPlanShow(cmd, args[0])
	},
}

func init() {
	addTaskIDFlag(taskStartCmd, true)
	taskStartCmd.Flags().String("query", "", "Task description for a brand-new task (required for new tasks, omit for resume)")

	for _, command := range []*cobra.Command{
		taskPauseCmd,
		taskStopCmd,
		taskStatusCmd,
		taskResultCmd,
		taskEventsCmd,
		taskLogsCmd,
		taskInjectCmd,
		taskRespondCmd,
		taskDestroyCmd,
		taskFeedbackListCmd,
		taskFeedbackShowCmd,
		taskPlanListCmd,
		taskPlanShowCmd,
	} {
		addTaskIDFlag(command, true)
	}

	taskEventsCmd.Flags().Int("limit", 0, "Return only the most recent N events (must be positive if provided)")
	taskLogsCmd.Flags().Int("limit", 0, "Return only the most recent N lines (must be positive if provided)")
	taskInjectCmd.Flags().String("message", "", "Injected user correction (required)")
	taskViewCmd.Flags().Bool("segment", false, "Reserved for parsed-screen enrichment when lightweight mode supports it")
	taskSendCmd.Flags().String("action", "", "Deprecated lightweight action string; use --service, --method, --path, and --json")
	_ = taskSendCmd.Flags().MarkDeprecated("action", "use --service, --method, --path, and --json")
	taskSendCmd.Flags().String("service", "", "Lite service group (computer|browser|terminal)")
	taskSendCmd.Flags().String("method", "", "HTTP method for the Lite service request")
	taskSendCmd.Flags().String("path", "", "Lite service endpoint path")
	taskSendCmd.Flags().String("json", "", "JSON request body for the Lite service request")
	taskSendCmd.Flags().StringArray("param", nil, "Query parameter for the Lite service request (key=value); may be repeated")
	taskSendCmd.Flags().Bool("segment", false, "Reserved for parsed-screen enrichment when lightweight mode supports it")
	taskSessionStartCmd.Flags().String("session-id", "", "Lite session identifier; generated by Lite mode when omitted")
	taskSessionStartCmd.Flags().Bool("force", false, "Replace an existing running Lite session before starting the new session")
	taskSessionTerminateCmd.Flags().String("status", "success", "Lite session final status (success|failed|interrupted)")
	taskSessionTerminateCmd.Flags().String("cleanup-policy", "preserve", "Lite cleanup policy (preserve|reset|destroy)")
	taskRespondCmd.Flags().String("request-id", "", "Feedback request ID (required)")
	taskRespondCmd.Flags().String("message", "", "Human response message (required)")
	taskFeedbackShowCmd.Flags().String("request-id", "", "Feedback request ID (required)")
	taskPlanShowCmd.Flags().Bool("latest", false, "Show the latest plan (exactly one of --latest or --version is required)")
	taskPlanShowCmd.Flags().String("version", "", "Specific plan version to show (exactly one of --latest or --version is required)")

	_ = taskInjectCmd.MarkFlagRequired("message")
	_ = taskRespondCmd.MarkFlagRequired("request-id")
	_ = taskRespondCmd.MarkFlagRequired("message")
	_ = taskFeedbackShowCmd.MarkFlagRequired("request-id")

	taskFeedbackCmd.AddCommand(taskFeedbackListCmd)
	taskFeedbackCmd.AddCommand(taskFeedbackShowCmd)
	taskPlanCmd.AddCommand(taskPlanListCmd)
	taskPlanCmd.AddCommand(taskPlanShowCmd)
	taskSessionCmd.AddCommand(taskSessionStartCmd)
	taskSessionCmd.AddCommand(taskSessionTerminateCmd)

	taskCmd.AddCommand(taskListCmd)
	taskCmd.AddCommand(taskStartCmd)
	taskCmd.AddCommand(taskPauseCmd)
	taskCmd.AddCommand(taskStopCmd)
	taskCmd.AddCommand(taskStatusCmd)
	taskCmd.AddCommand(taskResultCmd)
	taskCmd.AddCommand(taskEventsCmd)
	taskCmd.AddCommand(taskLogsCmd)
	taskCmd.AddCommand(taskInjectCmd)
	taskCmd.AddCommand(taskViewCmd)
	taskCmd.AddCommand(taskSendCmd)
	taskCmd.AddCommand(taskSessionCmd)
	taskCmd.AddCommand(taskRespondCmd)
	taskCmd.AddCommand(taskDestroyCmd)
	taskCmd.AddCommand(taskFeedbackCmd)
	taskCmd.AddCommand(taskPlanCmd)

	rootCmd.AddCommand(taskCmd)
}

func runTaskList(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.List(cmd.Context(), target, taskRunsDirForExistingTask(target))
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskStart(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	if err := ensureLinkedTarget(target); err != nil {
		return err
	}
	taskID := mustGetString(cmd, "task-id")
	query := mustGetString(cmd, "query")
	if err := client.Start(cmd.Context(), target, taskID, query, taskRunsDir); err != nil {
		return err
	}
	if err := updateSandboxActiveTask(target, taskID, taskRunsDir); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Started harness task %s in sandbox %s\n", taskID, target)
	return err
}

func runTaskPause(cmd *cobra.Command, target string) error {
	taskID := mustGetString(cmd, "task-id")
	runsDir := taskRunsDirForExistingTask(target)
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	if err := client.Pause(cmd.Context(), target, taskID, runsDir); err != nil {
		return err
	}
	raw, err := client.Status(cmd.Context(), target, taskID, runsDir)
	if err != nil {
		return err
	}
	return writeTaskState(cmd.OutOrStdout(), raw)
}

func runTaskStop(cmd *cobra.Command, target string) error {
	taskID := mustGetString(cmd, "task-id")
	runsDir := taskRunsDirForExistingTask(target)
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	if err := client.Stop(cmd.Context(), target, taskID, runsDir); err != nil {
		return err
	}
	if err := clearSandboxActiveTask(target, taskID); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), "Stopped")
	return err
}

func runTaskStatus(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.Status(cmd.Context(), target, mustGetString(cmd, "task-id"), taskRunsDirForExistingTask(target))
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskResult(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.Result(cmd.Context(), target, mustGetString(cmd, "task-id"), taskRunsDirForExistingTask(target))
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskEvents(cmd *cobra.Command, target string) error {
	limit, _ := cmd.Flags().GetInt("limit")
	if limit < 0 || limit == 0 && cmd.Flags().Changed("limit") {
		return errors.New("task events --limit must be a positive integer")
	}
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.Events(cmd.Context(), target, mustGetString(cmd, "task-id"), limit, taskRunsDirForExistingTask(target))
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskLogs(cmd *cobra.Command, target string) error {
	limit, _ := cmd.Flags().GetInt("limit")
	if limit < 0 || limit == 0 && cmd.Flags().Changed("limit") {
		return errors.New("task logs --limit must be a positive integer")
	}
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	record, err := sandbox.NewStore(configPathSandboxes()).GetSandbox(target)
	if err != nil {
		return err
	}
	output, err := client.Logs(cmd.Context(), target, mustGetString(cmd, "task-id"), taskRunsDirForExistingTask(target), record.AgentRuntime, limit)
	if err != nil {
		return err
	}
	if output == "" {
		return nil
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), output)
	return err
}

func runTaskInject(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	if err := client.Inject(cmd.Context(), target, mustGetString(cmd, "task-id"), mustGetString(cmd, "message"), taskRunsDirForExistingTask(target)); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), "Injected")
	return err
}

func runTaskView(cmd *cobra.Command, target string) error {
	if _, err := ensureLinkedLightweightSandbox(target); err != nil {
		return err
	}
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.LiteRequest(cmd.Context(), target, harnesscli.LiteRequest{
		Service: "computer",
		Method:  "GET",
		Path:    "/screenshot/",
	})
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskSend(cmd *cobra.Command, target string) error {
	if _, err := ensureLightweightSandbox(target); err != nil {
		return err
	}
	if strings.TrimSpace(mustGetString(cmd, "action")) != "" {
		return errors.New("task send --action is deprecated; use --service, --method, --path, and --json")
	}
	params, _ := cmd.Flags().GetStringArray("param")
	req := harnesscli.LiteRequest{
		Service: mustGetString(cmd, "service"),
		Method:  mustGetString(cmd, "method"),
		Path:    mustGetString(cmd, "path"),
		JSON:    mustGetString(cmd, "json"),
		Params:  params,
	}
	if err := harnesscli.ValidateLiteRequest(req); err != nil {
		return err
	}
	if err := ensureLinkedTarget(target); err != nil {
		return err
	}
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.LiteRequest(cmd.Context(), target, req)
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskSessionStart(cmd *cobra.Command, target string) error {
	if _, err := ensureLinkedLightweightSandbox(target); err != nil {
		return err
	}
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	force, _ := cmd.Flags().GetBool("force")
	raw, err := client.LiteSessionStart(cmd.Context(), target, harnesscli.LiteSessionStartOptions{
		SessionID: mustGetString(cmd, "session-id"),
		Force:     force,
	})
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskSessionTerminate(cmd *cobra.Command, target string) error {
	if _, err := ensureLightweightSandbox(target); err != nil {
		return err
	}
	opts := harnesscli.LiteSessionTerminateOptions{
		Status:        mustGetString(cmd, "status"),
		CleanupPolicy: mustGetString(cmd, "cleanup-policy"),
	}
	if err := harnesscli.ValidateLiteSessionTerminate(opts); err != nil {
		return err
	}
	if err := ensureLinkedTarget(target); err != nil {
		return err
	}
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.LiteSessionTerminate(cmd.Context(), target, opts)
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskRespond(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	if err := client.Respond(cmd.Context(), target, mustGetString(cmd, "task-id"), mustGetString(cmd, "request-id"), mustGetString(cmd, "message"), taskRunsDirForExistingTask(target)); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), "Responded")
	return err
}

func runTaskDestroy(cmd *cobra.Command, target string) error {
	taskID := mustGetString(cmd, "task-id")
	runsDir := taskRunsDirForExistingTask(target)
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	if err := client.Destroy(cmd.Context(), target, taskID, runsDir); err != nil {
		return err
	}
	if err := clearSandboxActiveTask(target, taskID); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Destroyed harness task %s in sandbox %s\n", taskID, target)
	return err
}

func runTaskFeedbackList(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.FeedbackList(cmd.Context(), target, mustGetString(cmd, "task-id"), taskRunsDirForExistingTask(target))
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskFeedbackShow(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.FeedbackShow(cmd.Context(), target, mustGetString(cmd, "task-id"), mustGetString(cmd, "request-id"), taskRunsDirForExistingTask(target))
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskPlanList(cmd *cobra.Command, target string) error {
	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}
	raw, err := client.PlanList(cmd.Context(), target, mustGetString(cmd, "task-id"), taskRunsDirForExistingTask(target))
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func runTaskPlanShow(cmd *cobra.Command, target string) error {
	latest, _ := cmd.Flags().GetBool("latest")
	version := mustGetString(cmd, "version")
	if latest == (version != "") {
		return errors.New("task plan show requires exactly one of --latest or --version")
	}

	client, err := newHarnessClient(target)
	if err != nil {
		return err
	}

	var raw json.RawMessage
	if latest {
		raw, err = client.PlanShowLatest(cmd.Context(), target, mustGetString(cmd, "task-id"), taskRunsDirForExistingTask(target))
	} else {
		raw, err = client.PlanShowVersion(cmd.Context(), target, mustGetString(cmd, "task-id"), version, taskRunsDirForExistingTask(target))
	}
	if err != nil {
		return err
	}
	return writeJSONPayload(cmd.OutOrStdout(), raw)
}

func newHarnessClient(target string) (*harnesscli.Client, error) {
	record, err := sandbox.NewStore(configPathSandboxes()).GetSandbox(target)
	if err != nil {
		return nil, err
	}
	runtime, err := resolveRuntimeForSandboxRecord(record, io.Discard)
	if err != nil {
		return nil, err
	}
	return &harnesscli.Client{Runtime: runtime}, nil
}

func addTaskIDFlag(command *cobra.Command, required bool) {
	command.Flags().String("task-id", "", "Stable harness task identifier (required)")
	if required {
		_ = command.MarkFlagRequired("task-id")
	}
}

func ensureLinkedTarget(target string) error {
	linker, err := newSandboxLinker()
	if err != nil {
		return err
	}
	_, err = linker.EnsureLinkedForTask(target)
	return err
}

func ensureLinkedLightweightSandbox(target string) (sandbox.Record, error) {
	record, err := ensureLightweightSandbox(target)
	if err != nil {
		return sandbox.Record{}, err
	}
	if err := ensureLinkedTarget(target); err != nil {
		return sandbox.Record{}, err
	}
	return record, nil
}

func ensureLightweightSandbox(target string) (sandbox.Record, error) {
	record, err := sandbox.NewStore(configPathSandboxes()).GetSandbox(target)
	if err != nil {
		return sandbox.Record{}, err
	}
	if !record.Lightweight {
		return sandbox.Record{}, fmt.Errorf("task lightweight command requires a lightweight sandbox; recreate %s with `nemocua sandbox create --lightweight`", target)
	}
	return record, nil
}

func updateSandboxActiveTask(target, taskID, runsDir string) error {
	store := sandbox.NewStore(configPathSandboxes())
	record, err := store.GetSandbox(target)
	if err != nil {
		return err
	}
	record.ActiveTaskID = taskID
	record.ActiveTaskRunsDir = runsDir
	record.LastTaskStartAt = nowUTC()
	return store.UpsertSandbox(record)
}

func taskRunsDirForExistingTask(target string) string {
	store := sandbox.NewStore(configPathSandboxes())
	record, err := store.GetSandbox(target)
	if err == nil && strings.TrimSpace(record.ActiveTaskRunsDir) != "" {
		return record.ActiveTaskRunsDir
	}
	return taskRunsDir
}

func clearSandboxActiveTask(target, taskID string) error {
	store := sandbox.NewStore(configPathSandboxes())
	record, err := store.GetSandbox(target)
	if err != nil {
		return err
	}
	if record.ActiveTaskID != taskID {
		return nil
	}
	record.ActiveTaskID = ""
	record.ActiveTaskRunsDir = ""
	return store.UpsertSandbox(record)
}

var nowUTC = func() time.Time {
	return time.Now().UTC()
}

var configPathSandboxes = func() string {
	return config.SandboxesPath()
}

func writeJSONPayload(stdout io.Writer, raw json.RawMessage) error {
	if len(raw) == 0 {
		_, err := fmt.Fprintln(stdout, "{}")
		return err
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("decode harness JSON payload: %w", err)
	}
	encoded, err := json.MarshalIndent(parsed, "", "  ")
	if err != nil {
		return fmt.Errorf("re-encode harness JSON payload: %w", err)
	}
	_, err = fmt.Fprintf(stdout, "%s\n", encoded)
	return err
}

func writeTaskState(stdout io.Writer, raw json.RawMessage) error {
	var payload struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("decode harness state payload: %w", err)
	}
	state := strings.TrimSpace(payload.State)
	if state == "" {
		return errors.New("harness status payload is missing state")
	}
	_, err := fmt.Fprintln(stdout, capitalizeTaskState(state))
	return err
}

func capitalizeTaskState(state string) string {
	state = strings.TrimSpace(state)
	if state == "" {
		return ""
	}
	parts := strings.Split(state, "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}
