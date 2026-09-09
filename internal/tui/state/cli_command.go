// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package state

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

type commandRunner interface {
	Run(context.Context, ProgressFunc, ...string) ([]byte, error)
}

type stdinCommandRunner interface {
	RunWithStdin(context.Context, ProgressFunc, string, ...string) ([]byte, error)
}

type streamingCommandRunner interface {
	RunStreaming(context.Context, ProgressFunc, ...string) ([]byte, error)
}

type subprocessCommandRunner struct {
	Binary   string
	BaseArgs []string
}

func (r subprocessCommandRunner) Run(ctx context.Context, progress ProgressFunc, args ...string) ([]byte, error) {
	return r.run(ctx, progress, false, "", args...)
}

func (r subprocessCommandRunner) RunWithStdin(ctx context.Context, progress ProgressFunc, stdin string, args ...string) ([]byte, error) {
	return r.run(ctx, progress, false, stdin, args...)
}

func (r subprocessCommandRunner) RunStreaming(ctx context.Context, progress ProgressFunc, args ...string) ([]byte, error) {
	return r.run(ctx, progress, true, "", args...)
}

func (r subprocessCommandRunner) run(ctx context.Context, progress ProgressFunc, streamStdout bool, stdin string, args ...string) ([]byte, error) {
	if strings.TrimSpace(r.Binary) == "" {
		return nil, fmt.Errorf("nemocua binary path is empty")
	}
	fullArgs := append(append([]string{}, r.BaseArgs...), args...)
	cmd := exec.CommandContext(ctx, r.Binary, fullArgs...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	var stdout bytes.Buffer
	var stdoutPipe io.ReadCloser
	if streamStdout {
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		stdoutPipe = pipe
	} else {
		cmd.Stdout = &stdout
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	var stderr strings.Builder
	stderrDone := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stderrPipe)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.TrimSpace(line) != "" && progress != nil {
				progress(line)
			}
			stderr.WriteString(line)
			stderr.WriteByte('\n')
		}
		stderrDone <- scanner.Err()
	}()
	stdoutDone := make(chan error, 1)
	if streamStdout {
		go func() {
			scanner := bufio.NewScanner(stdoutPipe)
			for scanner.Scan() {
				line := scanner.Text()
				if strings.TrimSpace(line) != "" && progress != nil {
					progress(line)
				}
				stdout.WriteString(line)
				stdout.WriteByte('\n')
			}
			stdoutDone <- scanner.Err()
		}()
	}

	waitErr := cmd.Wait()
	stderrScanErr := <-stderrDone
	var stdoutScanErr error
	if streamStdout {
		stdoutScanErr = <-stdoutDone
	}
	if waitErr != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			detail = strings.TrimSpace(stdout.String())
		}
		if detail != "" {
			return stdout.Bytes(), fmt.Errorf("nemocua %s failed: %w: %s", strings.Join(fullArgs, " "), waitErr, detail)
		}
		return stdout.Bytes(), fmt.Errorf("nemocua %s failed: %w", strings.Join(fullArgs, " "), waitErr)
	}
	if stderrScanErr != nil {
		return stdout.Bytes(), fmt.Errorf("read command stderr: %w", stderrScanErr)
	}
	if stdoutScanErr != nil {
		return stdout.Bytes(), fmt.Errorf("read command stdout: %w", stdoutScanErr)
	}
	return stdout.Bytes(), nil
}

func (b *CLIBackend) runCLIJSON(ctx context.Context, progress ProgressFunc, out any, args ...string) error {
	return b.runCLIJSONWithGlobalOutput(ctx, progress, out, args...)
}

func (b *CLIBackend) runCLI(ctx context.Context, progress ProgressFunc, args ...string) ([]byte, error) {
	if b == nil || b.Commands == nil {
		return nil, fmt.Errorf("CLI command runner is not configured")
	}
	return b.Commands.Run(ctx, progress, args...)
}

func (b *CLIBackend) runCLIWithStdin(ctx context.Context, progress ProgressFunc, stdin string, args ...string) ([]byte, error) {
	if b == nil || b.Commands == nil {
		return nil, fmt.Errorf("CLI command runner is not configured")
	}
	runner, ok := b.Commands.(stdinCommandRunner)
	if !ok {
		return nil, fmt.Errorf("CLI command runner does not support stdin")
	}
	return runner.RunWithStdin(ctx, progress, stdin, args...)
}

func (b *CLIBackend) runCLIStreaming(ctx context.Context, progress ProgressFunc, args ...string) ([]byte, error) {
	if b == nil || b.Commands == nil {
		return nil, fmt.Errorf("CLI command runner is not configured")
	}
	if runner, ok := b.Commands.(streamingCommandRunner); ok {
		return runner.RunStreaming(ctx, progress, args...)
	}
	return b.Commands.Run(ctx, progress, args...)
}

func (b *CLIBackend) runCLIJSONWithGlobalOutput(ctx context.Context, progress ProgressFunc, out any, args ...string) error {
	if b == nil || b.Commands == nil {
		return fmt.Errorf("CLI command runner is not configured")
	}
	fullArgs := append([]string{"--output", "json"}, args...)
	data, err := b.Commands.Run(ctx, progress, fullArgs...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode nemocua %s JSON: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(data)))
	}
	return nil
}
