// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package logview

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/harnesscli"
	"github.com/nvidia/nemocua-cli/internal/openshell"
	"github.com/nvidia/nemocua-cli/internal/sandbox"
)

// Source loads a log dataset for display.
type Source interface {
	Load() (Dataset, error)
}

type ManagedRuntime interface {
	Run(context.Context, ...string) (openshell.Result, error)
}

// ManagedSandboxLogSource loads nohup output directly from a managed sandbox.
type ManagedSandboxLogSource struct {
	target  string
	runtime ManagedRuntime
}

type managedTaskListResponse struct {
	Tasks []struct {
		TaskID    string `json:"task_id"`
		State     string `json:"state"`
		CreatedAt string `json:"created_at"`
	} `json:"tasks"`
}

func NewManagedSandboxLogSource(target string, runtime ManagedRuntime) *ManagedSandboxLogSource {
	return &ManagedSandboxLogSource{target: target, runtime: runtime}
}

func (s *ManagedSandboxLogSource) Load() (Dataset, error) {
	record, err := sandbox.NewStore(config.SandboxesPath()).GetSandbox(s.target)
	if err != nil {
		return Dataset{}, err
	}

	client := harnesscli.Client{Runtime: s.runtime}
	ctx := context.Background()
	output, err := client.Logs(ctx, s.target, record.ActiveTaskID, record.ActiveTaskRunsDir, record.AgentRuntime, 0)
	if err != nil {
		return Dataset{}, fmt.Errorf("load managed sandbox %q logs: %w", s.target, err)
	}

	executions, err := loadManagedExecutionRuns(ctx, client, s.target, record.ActiveTaskRunsDir)
	if err != nil {
		return Dataset{}, fmt.Errorf("load managed sandbox %q executions: %w", s.target, err)
	}

	output = strings.TrimRight(output, "\n")
	lines := []string{}
	if output != "" {
		lines = strings.Split(output, "\n")
	}

	return Dataset{
		Target:         s.target,
		ContainerLines: lines,
		Executions:     executions,
	}, nil
}

func loadManagedExecutionRuns(ctx context.Context, client harnesscli.Client, target, runsDir string) ([]ExecutionRun, error) {
	raw, err := client.List(ctx, target, runsDir)
	if err != nil {
		return nil, fmt.Errorf("list harness tasks: %w", err)
	}

	var response managedTaskListResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("decode harness task list: %w", err)
	}

	seen := make(map[string]struct{}, len(response.Tasks))
	executions := make([]ExecutionRun, 0, len(response.Tasks))
	for _, task := range response.Tasks {
		taskID := strings.TrimSpace(task.TaskID)
		if taskID == "" {
			continue
		}
		if _, ok := seen[taskID]; ok {
			continue
		}
		seen[taskID] = struct{}{}

		rawEvents, err := client.Events(ctx, target, taskID, 0, runsDir)
		if err != nil {
			return nil, fmt.Errorf("load events for task %q: %w", taskID, err)
		}
		events, err := decodeManagedExecutionEvents(rawEvents)
		if err != nil {
			return nil, fmt.Errorf("decode events for task %q: %w", taskID, err)
		}
		run := BuildExecutionRun(taskID, events)
		if state := strings.TrimSpace(task.State); state != "" {
			run.Status = state
		}
		if run.StartedAt == "" {
			run.StartedAt = strings.TrimSpace(task.CreatedAt)
		}
		executions = append(executions, run)
	}

	sortExecutionRuns(executions)
	return executions, nil
}

func decodeManagedExecutionEvents(raw json.RawMessage) ([]ExecutionEvent, error) {
	var events []ExecutionEvent
	if err := json.Unmarshal(raw, &events); err == nil {
		return events, nil
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	taskID := ""
	if taskRaw, ok := envelope["task_id"]; ok {
		var decoded string
		if err := json.Unmarshal(taskRaw, &decoded); err == nil {
			taskID = strings.TrimSpace(decoded)
		}
	}
	eventsRaw, ok := envelope["events"]
	if !ok {
		return nil, fmt.Errorf("missing events field")
	}
	if string(eventsRaw) == "null" {
		return []ExecutionEvent{}, nil
	}
	if err := json.Unmarshal(eventsRaw, &events); err != nil {
		return nil, err
	}
	if taskID != "" {
		for i := range events {
			if events[i].WorkflowContext == nil {
				events[i].WorkflowContext = make(map[string]any)
			}
			if _, ok := events[i].WorkflowContext["task_id"]; !ok {
				events[i].WorkflowContext["task_id"] = taskID
			}
		}
	}
	return events, nil
}

func sortExecutionRuns(executions []ExecutionRun) {
	sort.SliceStable(executions, func(i, j int) bool {
		if executions[i].StartedAt == executions[j].StartedAt {
			return executions[i].ID > executions[j].ID
		}
		return executions[i].StartedAt > executions[j].StartedAt
	})
}

// ExecutionRun groups one execution file and its parsed events.
type ExecutionRun struct {
	ID         string
	Events     []ExecutionEvent
	StartedAt  string
	Status     string
	EventCount int
	Summary    string
}

// Dataset groups the container transcript and execution runs for one sandbox target.
type Dataset struct {
	Target         string
	ContainerLines []string
	Executions     []ExecutionRun
}

// AllExecutionEvents flattens the dataset's execution runs into a single event stream.
func (d Dataset) AllExecutionEvents() []ExecutionEvent {
	total := 0
	for _, execution := range d.Executions {
		total += len(execution.Events)
	}

	events := make([]ExecutionEvent, 0, total)
	// Keep the legacy flat execution view oldest-to-newest so auto-scroll still lands
	// on the latest events even though runs are stored newest-first.
	for i := len(d.Executions) - 1; i >= 0; i-- {
		events = append(events, d.Executions[i].Events...)
	}
	return events
}
