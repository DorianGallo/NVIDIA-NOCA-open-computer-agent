// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandboxpkg

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nvidia/nemocua-cli/internal/config"
)

//go:embed assets/*
var embeddedAssets embed.FS

type ExtractedPackage struct {
	Name string
	Hash string
	Path string
}

const (
	SandboxImageRepository = "ghcr.io/nvidia/nemocua"
	SandboxBaseImage       = SandboxImageRepository + ":latest"
	CodexSandboxBaseImage  = SandboxImageRepository + ":codex-v1"
	AWSSandboxBaseImage    = "nemocua/agent:latest"
)

func SandboxImageForTag(tag string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return SandboxBaseImage
	}
	return SandboxImageRepository + ":" + tag
}

type PackageConfig struct {
	BaseImage   string
	SandboxName string
}

type Manager struct {
	CommandRunner DockerCommandRunner
	Stdout        io.Writer
}

type DockerCommandRunner func(context.Context, map[string]string, io.Reader, io.Writer, ...string) ([]byte, []byte, error)

type PullPolicy string

const (
	PullPolicyAlways  PullPolicy = "always"
	PullPolicyMissing PullPolicy = "missing"
	PullPolicyNever   PullPolicy = "never"
)

func ParsePullPolicy(value string) (PullPolicy, error) {
	policy := PullPolicy(strings.ToLower(strings.TrimSpace(value)))
	switch policy {
	case "":
		return "", nil
	case PullPolicyAlways, PullPolicyMissing, PullPolicyNever:
		return policy, nil
	default:
		return "", fmt.Errorf("invalid sandbox image pull policy %q; expected always, missing, or never", value)
	}
}

func DefaultPullPolicy(image string) PullPolicy {
	image = strings.TrimSpace(image)
	if strings.Contains(image, "@") {
		return PullPolicyMissing
	}
	lastSlash := strings.LastIndex(image, "/")
	lastColon := strings.LastIndex(image, ":")
	if lastColon <= lastSlash || strings.EqualFold(strings.TrimSpace(image[lastColon+1:]), "latest") {
		return PullPolicyAlways
	}
	return PullPolicyMissing
}

func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) PrepareImage(ctx context.Context, image string, requestedPolicy PullPolicy) error {
	image = strings.TrimSpace(image)
	if image == "" {
		return errors.New("prepare sandbox image: image is required")
	}
	policy, err := ParsePullPolicy(string(requestedPolicy))
	if err != nil {
		return err
	}
	if policy == "" {
		policy = DefaultPullPolicy(image)
	}
	m.progressf("  [progress] sandbox image pull policy is %s for %s\n", policy, image)

	if policy != PullPolicyAlways {
		m.progressf("  [progress] checking for sandbox base image %s\n", image)
		_, inspectStderr, inspectErr := m.runDocker(ctx, nil, nil, nil, "image", "inspect", image)
		if inspectErr == nil {
			m.progressf("  [progress] sandbox base image already exists locally; skipping pull\n")
			return nil
		}
		if !dockerImageInspectReportsMissing(inspectStderr) {
			return dockerCommandError("docker image inspect", image, inspectStderr, inspectErr)
		}
		if policy == PullPolicyNever {
			return fmt.Errorf("sandbox base image %s is not available locally and pull policy is never", image)
		}
		m.progressf("  [progress] sandbox base image not found locally; pull required\n")
	} else {
		m.progressf("  [progress] refreshing sandbox base image from the registry\n")
	}

	m.progressf("  [progress] pulling sandbox base image %s\n", image)
	if _, stderr, err := m.runDocker(ctx, nil, nil, m.Stdout, "pull", image); err != nil {
		return dockerCommandError("docker pull", image, stderr, err)
	}
	m.progressf("  [progress] sandbox base image is available locally\n")
	return nil
}

func (m *Manager) runDocker(ctx context.Context, env map[string]string, stdin io.Reader, output io.Writer, args ...string) ([]byte, []byte, error) {
	runner := m.CommandRunner
	if runner == nil {
		runner = runDockerCommand
	}
	return runner(ctx, env, stdin, output, args...)
}

func runDockerCommand(ctx context.Context, env map[string]string, stdin io.Reader, output io.Writer, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = os.Environ()
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if output == nil {
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
	} else {
		cmd.Stdout = io.MultiWriter(&stdout, output)
		cmd.Stderr = io.MultiWriter(&stderr, output)
	}
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func (m *Manager) progressf(format string, args ...any) {
	if m.Stdout == nil {
		return
	}
	_, _ = fmt.Fprintf(m.Stdout, format, args...)
}

func dockerCommandError(action, target string, stderr []byte, err error) error {
	message := strings.TrimSpace(string(stderr))
	if message == "" {
		return fmt.Errorf("%s %s: %w", action, target, err)
	}
	return fmt.Errorf("%s %s: %w: %s", action, target, err, message)
}

func dockerImageInspectReportsMissing(stderr []byte) bool {
	message := strings.ToLower(string(stderr))
	return strings.Contains(message, "no such image") || strings.Contains(message, "no such object")
}

func (m *Manager) EnsureExtracted(cfg PackageConfig) (ExtractedPackage, error) {
	files, err := EmbeddedFiles(cfg)
	if err != nil {
		return ExtractedPackage{}, err
	}

	hash := packageHash(files)
	dstDir, err := config.EnsureDir(config.SandboxPackageCacheDir(hash))
	if err != nil {
		return ExtractedPackage{}, err
	}

	if existingHash, err := DirectoryHash(dstDir); err == nil && existingHash == hash {
		return ExtractedPackage{
			Name: "nemocua-ubuntu-24.04",
			Hash: hash,
			Path: dstDir,
		}, nil
	}

	for name, contents := range files {
		fullPath := filepath.Join(dstDir, name)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			return ExtractedPackage{}, fmt.Errorf("create sandbox package dir for %s: %w", name, err)
		}
		if err := os.WriteFile(fullPath, []byte(contents), 0o644); err != nil {
			return ExtractedPackage{}, fmt.Errorf("write sandbox package file %s: %w", name, err)
		}
	}

	return ExtractedPackage{
		Name: "nemocua-ubuntu-24.04",
		Hash: hash,
		Path: dstDir,
	}, nil
}

func packageHash(files map[string]string) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	h := sha256.New()
	for _, name := range names {
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write([]byte(files[name]))
		h.Write([]byte{0})
	}

	return hex.EncodeToString(h.Sum(nil))
}

func DirectoryHash(root string) (string, error) {
	entries := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		bytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		entries[filepath.ToSlash(rel)] = string(bytes)
		return nil
	})
	if err != nil {
		return "", err
	}

	if len(entries) == 0 {
		return "", fmt.Errorf("sandbox package directory %s was empty", root)
	}

	return packageHash(entries), nil
}

func EmbeddedFiles(cfg PackageConfig) (map[string]string, error) {
	files := make(map[string]string)
	err := fs.WalkDir(embeddedAssets, "assets", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		bytes, err := embeddedAssets.ReadFile(path)
		if err != nil {
			return err
		}

		name := strings.TrimPrefix(filepath.ToSlash(path), "assets/")
		files[name] = strings.TrimSuffix(string(bytes), "\n") + "\n"
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("load embedded sandbox assets: %w", err)
	}
	files["Dockerfile"] = dockerfileWithBaseImage(files["Dockerfile"], baseImage(cfg))
	files["codex_config.toml"] = codexConfig(cfg, files["codex_config.toml"])
	if strings.TrimSpace(files["codex_config.toml"]) != "" {
		files[".codex/config.toml"] = files["codex_config.toml"]
	}
	files["runtime.env"] = runtimeEnv(cfg)
	return files, nil
}

func baseImage(cfg PackageConfig) string {
	if strings.TrimSpace(cfg.BaseImage) != "" {
		return strings.TrimSpace(cfg.BaseImage)
	}
	return SandboxBaseImage
}

func dockerfileWithBaseImage(contents, image string) string {
	return strings.Replace(contents, "ARG BASE_IMAGE="+SandboxBaseImage, "ARG BASE_IMAGE="+image, 1)
}

func codexConfig(cfg PackageConfig, contents string) string {
	if baseImage(cfg) == CodexSandboxBaseImage {
		return contents
	}
	return ""
}

func runtimeEnv(cfg PackageConfig) string {
	lines := []string{
		`export NEMOCUA_WORKTREE="/app"`,
		`export NEMOCUA_TASK_LOG="/sandbox/logs/run_with_harness.log"`,
		`export PYTHONPATH="/app:${PYTHONPATH:-}"`,
		`if [ -n "${ALL_PROXY:-}" ] && [ -z "${all_proxy:-}" ]; then export all_proxy="$ALL_PROXY"; fi`,
		`if [ -n "${HTTP_PROXY:-}" ] && [ -z "${http_proxy:-}" ]; then export http_proxy="$HTTP_PROXY"; fi`,
		`if [ -n "${HTTPS_PROXY:-}" ] && [ -z "${https_proxy:-}" ]; then export https_proxy="$HTTPS_PROXY"; fi`,
	}
	if baseImage(cfg) == CodexSandboxBaseImage {
		lines = append(lines, `export LUMINA_PROVIDER_API_KEY="dummy"`)
	}
	return strings.Join(lines, "\n") + "\n"
}
