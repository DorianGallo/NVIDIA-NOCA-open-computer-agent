// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandboxpkg

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestEnsureExtractedWritesEmbeddedPackage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	manager := NewManager()
	pkg, err := manager.EnsureExtracted(PackageConfig{})
	if err != nil {
		t.Fatalf("EnsureExtracted() error = %v", err)
	}

	if pkg.Name != "nemocua-ubuntu-24.04" {
		t.Fatalf("pkg.Name = %q", pkg.Name)
	}

	files, err := EmbeddedFiles(PackageConfig{})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	for name := range files {
		if _, err := os.Stat(filepath.Join(pkg.Path, name)); err != nil {
			t.Fatalf("expected %s to exist: %v", name, err)
		}
	}
}

func TestEnsureExtractedHashMatchesDirectory(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	manager := NewManager()
	pkg, err := manager.EnsureExtracted(PackageConfig{})
	if err != nil {
		t.Fatalf("EnsureExtracted() error = %v", err)
	}

	gotHash, err := DirectoryHash(pkg.Path)
	if err != nil {
		t.Fatalf("DirectoryHash() error = %v", err)
	}

	if gotHash != pkg.Hash {
		t.Fatalf("directory hash = %q, want %q", gotHash, pkg.Hash)
	}
}

func TestEmbeddedFilesIncludeRuntimeEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{
		SandboxName: "sbx_123",
	})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	runtimeEnv, ok := files["runtime.env"]
	if !ok {
		t.Fatal("runtime.env was not generated")
	}
	if runtimeEnv == "" {
		t.Fatal("runtime.env was empty")
	}
	if !strings.Contains(runtimeEnv, `export NEMOCUA_WORKTREE="/app"`) {
		t.Fatalf("runtime.env = %q", runtimeEnv)
	}
	if !strings.Contains(runtimeEnv, `export NEMOCUA_TASK_LOG="/sandbox/logs/run_with_harness.log"`) {
		t.Fatalf("runtime.env = %q", runtimeEnv)
	}
	if !strings.Contains(runtimeEnv, `export PYTHONPATH="/app:${PYTHONPATH:-}"`) {
		t.Fatalf("runtime.env should prioritize the linked /app config package: %q", runtimeEnv)
	}
	if strings.Contains(runtimeEnv, "SANDBOX_NAME") {
		t.Fatalf("runtime.env should not include sandbox-specific values: %q", runtimeEnv)
	}
	if strings.Contains(runtimeEnv, "LUMINA_PROVIDER_API_KEY") {
		t.Fatalf("runtime.env should not include Codex provider key by default: %q", runtimeEnv)
	}
	if !strings.Contains(runtimeEnv, `export all_proxy="$ALL_PROXY"`) {
		t.Fatalf("runtime.env should normalize proxy env casing: %q", runtimeEnv)
	}
}

func TestEmbeddedFilesIncludeConfigToml(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	if _, ok := files["config.toml"]; !ok {
		t.Fatal("expected config.toml to be included in embedded files")
	}
	if strings.TrimSpace(files["codex_config.toml"]) != "" {
		t.Fatalf("default package should leave codex_config.toml empty: %q", files["codex_config.toml"])
	}
	if _, ok := files[".codex/config.toml"]; ok {
		t.Fatal("default package should not include .codex/config.toml")
	}
}

func TestEmbeddedPolicyAllowsBroadFilesystemAndScopedNetworkBinaryAccess(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	policy := files["policy.yaml"]
	for _, want := range []string{
		"read_only:\n    - /\n",
		"read_write:\n    - /tmp\n",
		"- path: /usr/local/bin/codex*",
		"- path: /usr/local/lib/node_modules/@openai/codex/bin/codex.js",
		"- path: /usr/local/bin/python*",
		"- path: /usr/bin/curl",
	} {
		if !strings.Contains(policy, want) {
			t.Fatalf("policy.yaml missing %q:\n%s", want, policy)
		}
	}
	if strings.Contains(policy, `- path: "*"`) {
		t.Fatalf("policy.yaml should not allow all binaries for network access:\n%s", policy)
	}
}

func TestEmbeddedPolicyOmitsDefaultLocalMCP(t *testing.T) {
	files, err := EmbeddedFiles(PackageConfig{})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	var policy struct {
		NetworkPolicies map[string]any `yaml:"network_policies"`
	}
	if err := yaml.Unmarshal([]byte(files["policy.yaml"]), &policy); err != nil {
		t.Fatalf("decode policy.yaml: %v", err)
	}
	if _, ok := policy.NetworkPolicies["allow_local_mcp"]; ok {
		t.Fatalf("policy.yaml should omit allow_local_mcp:\n%s", files["policy.yaml"])
	}
}

func TestEmbeddedDockerfileUsesGHCRBaseImage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	dockerfile := files["Dockerfile"]
	if !strings.Contains(dockerfile, "ARG BASE_IMAGE="+SandboxBaseImage) {
		t.Fatalf("Dockerfile missing GHCR base image %q:\n%s", SandboxBaseImage, dockerfile)
	}
}

func TestEmbeddedDockerfileUsesCodexBaseImageWhenConfigured(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{BaseImage: CodexSandboxBaseImage})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	dockerfile := files["Dockerfile"]
	if !strings.Contains(dockerfile, "ARG BASE_IMAGE="+CodexSandboxBaseImage) {
		t.Fatalf("Dockerfile missing Codex base image %q:\n%s", CodexSandboxBaseImage, dockerfile)
	}
	if strings.Contains(dockerfile, "ARG BASE_IMAGE="+SandboxBaseImage) {
		t.Fatalf("Dockerfile should not keep GHCR base image:\n%s", dockerfile)
	}
}

func TestEmbeddedDockerfileUsesAWSBaseImageWhenConfigured(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{BaseImage: AWSSandboxBaseImage})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	dockerfile := files["Dockerfile"]
	if !strings.Contains(dockerfile, "ARG BASE_IMAGE="+AWSSandboxBaseImage) {
		t.Fatalf("Dockerfile missing AWS base image %q:\n%s", AWSSandboxBaseImage, dockerfile)
	}
	if strings.Contains(dockerfile, "ARG BASE_IMAGE="+SandboxBaseImage) {
		t.Fatalf("Dockerfile should not keep GHCR base image:\n%s", dockerfile)
	}
}

func TestEmbeddedFilesIncludeCodexConfigWhenConfigured(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{BaseImage: CodexSandboxBaseImage})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	codexConfig := files[".codex/config.toml"]
	for _, want := range []string{
		`model = "nemocua/general"`,
		`base_url = "https://inference.local/v1"`,
		`env_key = "LUMINA_PROVIDER_API_KEY"`,
		`sandbox_mode = "danger-full-access"`,
	} {
		if !strings.Contains(codexConfig, want) {
			t.Fatalf(".codex/config.toml missing %q:\n%s", want, codexConfig)
		}
	}
	if files["codex_config.toml"] != codexConfig {
		t.Fatal("codex_config.toml and .codex/config.toml should match")
	}
}

func TestEmbeddedRuntimeEnvIncludesDummyProviderKeyForCodex(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{BaseImage: CodexSandboxBaseImage})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	runtimeEnv := files["runtime.env"]
	if !strings.Contains(runtimeEnv, `export LUMINA_PROVIDER_API_KEY="dummy"`) {
		t.Fatalf("runtime.env missing dummy provider key:\n%s", runtimeEnv)
	}
}

func TestEmbeddedConfigDefaultsParserThroughRouter(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	configToml := files["config.toml"]
	for _, want := range []string{
		"[parser]",
		"enabled = false",
		`model = "nemocua/parser"`,
		`base_url = "https://inference.local/v1/completions"`,
		`api_key = "dummy"`,
	} {
		if !strings.Contains(configToml, want) {
			t.Fatalf("config.toml missing %q:\n%s", want, configToml)
		}
	}
}

func TestSandboxImageForTag(t *testing.T) {
	if got := SandboxImageForTag(""); got != SandboxBaseImage {
		t.Fatalf("SandboxImageForTag(empty) = %q, want %q", got, SandboxBaseImage)
	}
	if got := SandboxImageForTag(" v1.2.3 "); got != "ghcr.io/nvidia/nemocua:v1.2.3" {
		t.Fatalf("SandboxImageForTag(version) = %q", got)
	}
}

func TestPrepareImagePullsLatestDirectly(t *testing.T) {
	var calls []dockerCall
	var stdout bytes.Buffer
	manager := &Manager{
		CommandRunner: func(_ context.Context, env map[string]string, stdin io.Reader, output io.Writer, args ...string) ([]byte, []byte, error) {
			if len(env) != 0 {
				t.Fatalf("docker env = %#v, want the user's normal Docker environment", env)
			}
			if stdin != nil {
				t.Fatal("docker pull stdin should be nil")
			}
			if output == nil {
				t.Fatal("docker pull output writer was nil")
			}
			calls = append(calls, dockerCall{Args: append([]string(nil), args...)})
			_, _ = io.WriteString(output, "pull progress\n")
			return nil, nil, nil
		},
		Stdout: &stdout,
	}

	if err := manager.PrepareImage(context.Background(), SandboxBaseImage, ""); err != nil {
		t.Fatalf("PrepareImage() error = %v", err)
	}
	wantCalls := []dockerCall{{Args: []string{"pull", SandboxBaseImage}}}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("docker calls = %#v, want %#v", calls, wantCalls)
	}
	output := stdout.String()
	for _, want := range []string{
		"sandbox image pull policy is always",
		"refreshing sandbox base image from the registry",
		"pulling sandbox base image ghcr.io/nvidia/nemocua:latest",
		"pull progress",
		"sandbox base image is available locally",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("stdout missing %q:\n%s", want, output)
		}
	}
	if strings.Contains(strings.ToLower(output), "credential") || strings.Contains(strings.ToLower(output), "login") {
		t.Fatalf("stdout unexpectedly described registry authentication:\n%s", output)
	}
}

func TestPrepareImageMissingPolicySkipsPullWhenImageExistsLocally(t *testing.T) {
	var calls []dockerCall
	var stdout bytes.Buffer
	manager := &Manager{
		CommandRunner: func(_ context.Context, env map[string]string, stdin io.Reader, output io.Writer, args ...string) ([]byte, []byte, error) {
			if len(env) != 0 || stdin != nil || output != nil {
				t.Fatalf("unexpected inspect inputs: env=%#v stdin=%v output=%v", env, stdin, output)
			}
			calls = append(calls, dockerCall{Args: append([]string(nil), args...)})
			return []byte("image exists"), nil, nil
		},
		Stdout: &stdout,
	}

	if err := manager.PrepareImage(context.Background(), SandboxBaseImage, PullPolicyMissing); err != nil {
		t.Fatalf("PrepareImage() error = %v", err)
	}
	wantCalls := []dockerCall{{Args: []string{"image", "inspect", SandboxBaseImage}}}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("docker calls = %#v, want %#v", calls, wantCalls)
	}
	if !strings.Contains(stdout.String(), "sandbox base image already exists locally; skipping pull") {
		t.Fatalf("stdout missing local-hit progress:\n%s", stdout.String())
	}
}

func TestPrepareImageMissingPolicyPullsWhenAbsent(t *testing.T) {
	var calls []dockerCall
	manager := &Manager{
		CommandRunner: func(_ context.Context, env map[string]string, stdin io.Reader, _ io.Writer, args ...string) ([]byte, []byte, error) {
			if len(env) != 0 || stdin != nil {
				t.Fatalf("unexpected docker inputs: env=%#v stdin=%v", env, stdin)
			}
			calls = append(calls, dockerCall{Args: append([]string(nil), args...)})
			if args[0] == "image" {
				return nil, []byte("Error response from daemon: No such image: " + SandboxBaseImage), errors.New("exit status 1")
			}
			return nil, nil, nil
		},
	}

	if err := manager.PrepareImage(context.Background(), SandboxBaseImage, PullPolicyMissing); err != nil {
		t.Fatalf("PrepareImage() error = %v", err)
	}
	wantCalls := []dockerCall{
		{Args: []string{"image", "inspect", SandboxBaseImage}},
		{Args: []string{"pull", SandboxBaseImage}},
	}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("docker calls = %#v, want %#v", calls, wantCalls)
	}
}

func TestDefaultPullPolicy(t *testing.T) {
	tests := map[string]PullPolicy{
		"registry.example/agent":                     PullPolicyAlways,
		"registry.example/agent:latest":              PullPolicyAlways,
		"registry.example/agent:LATEST":              PullPolicyAlways,
		"registry.example:5005/team/agent:v1.2.3":    PullPolicyMissing,
		"registry.example/agent@sha256:0123456789ab": PullPolicyMissing,
	}
	for image, want := range tests {
		if got := DefaultPullPolicy(image); got != want {
			t.Errorf("DefaultPullPolicy(%q) = %q, want %q", image, got, want)
		}
	}
}

func TestParsePullPolicy(t *testing.T) {
	for input, want := range map[string]PullPolicy{
		"":         "",
		" ALWAYS ": PullPolicyAlways,
		"missing":  PullPolicyMissing,
		"never":    PullPolicyNever,
	} {
		got, err := ParsePullPolicy(input)
		if err != nil {
			t.Fatalf("ParsePullPolicy(%q) error = %v", input, err)
		}
		if got != want {
			t.Fatalf("ParsePullPolicy(%q) = %q, want %q", input, got, want)
		}
	}
	if _, err := ParsePullPolicy("sometimes"); err == nil || !strings.Contains(err.Error(), "always, missing, or never") {
		t.Fatalf("ParsePullPolicy(invalid) error = %v", err)
	}
}

func TestPrepareImageNeverPolicyRequiresLocalImage(t *testing.T) {
	var calls []dockerCall
	manager := &Manager{
		CommandRunner: func(_ context.Context, _ map[string]string, _ io.Reader, _ io.Writer, args ...string) ([]byte, []byte, error) {
			calls = append(calls, dockerCall{Args: append([]string(nil), args...)})
			return nil, []byte("Error response from daemon: No such image: " + SandboxBaseImage), errors.New("exit status 1")
		},
	}

	err := manager.PrepareImage(context.Background(), SandboxBaseImage, PullPolicyNever)
	if err == nil || !strings.Contains(err.Error(), "not available locally") || !strings.Contains(err.Error(), "pull policy is never") {
		t.Fatalf("PrepareImage() error = %v", err)
	}
	wantCalls := []dockerCall{{Args: []string{"image", "inspect", SandboxBaseImage}}}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("docker calls = %#v, want %#v", calls, wantCalls)
	}
}

func TestPrepareImageReturnsNonMissingInspectFailures(t *testing.T) {
	for _, policy := range []PullPolicy{PullPolicyMissing, PullPolicyNever} {
		t.Run(string(policy), func(t *testing.T) {
			var calls []dockerCall
			manager := &Manager{
				CommandRunner: func(_ context.Context, _ map[string]string, _ io.Reader, _ io.Writer, args ...string) ([]byte, []byte, error) {
					calls = append(calls, dockerCall{Args: append([]string(nil), args...)})
					return nil, []byte("permission denied while trying to connect to the Docker daemon socket"), errors.New("exit status 1")
				},
			}

			err := manager.PrepareImage(context.Background(), CodexSandboxBaseImage, policy)
			for _, want := range []string{"docker image inspect", CodexSandboxBaseImage, "permission denied"} {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("PrepareImage() error = %v, want %q", err, want)
				}
			}
			wantCalls := []dockerCall{{Args: []string{"image", "inspect", CodexSandboxBaseImage}}}
			if !reflect.DeepEqual(calls, wantCalls) {
				t.Fatalf("docker calls = %#v, want %#v", calls, wantCalls)
			}
		})
	}
}

func TestDockerImageInspectReportsMissing(t *testing.T) {
	for _, stderr := range []string{
		"Error response from daemon: No such image: example/image:v1",
		"Error: No such object: example/image:v1",
	} {
		if !dockerImageInspectReportsMissing([]byte(stderr)) {
			t.Errorf("dockerImageInspectReportsMissing(%q) = false, want true", stderr)
		}
	}
	if dockerImageInspectReportsMissing([]byte("permission denied while connecting to the Docker daemon")) {
		t.Fatal("permission failure was classified as a missing image")
	}
}

func TestPrepareImageReturnsPullFailure(t *testing.T) {
	manager := &Manager{
		CommandRunner: func(_ context.Context, _ map[string]string, _ io.Reader, _ io.Writer, args ...string) ([]byte, []byte, error) {
			if !reflect.DeepEqual(args, []string{"pull", SandboxBaseImage}) {
				t.Fatalf("docker args = %#v", args)
			}
			return nil, []byte("denied"), errors.New("exit status 1")
		},
	}

	err := manager.PrepareImage(context.Background(), SandboxBaseImage, PullPolicyAlways)
	if err == nil || !strings.Contains(err.Error(), "docker pull") || !strings.Contains(err.Error(), SandboxBaseImage) {
		t.Fatalf("PrepareImage() error = %v, want pull failure with image", err)
	}
}

func TestEmbeddedFilesDoNotIncludeLocalExecutables(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	files, err := EmbeddedFiles(PackageConfig{})
	if err != nil {
		t.Fatalf("EmbeddedFiles() error = %v", err)
	}

	for _, name := range []string{
		"dist/computer-use-service",
		"dist/browser-use-service",
		"dist/terminal-use-service",
	} {
		if _, ok := files[name]; ok {
			t.Fatalf("did not expect %s to be included in embedded files", name)
		}
	}
}

func TestEnsureExtractedReusesSameHashAcrossSandboxNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	manager := NewManager()
	first, err := manager.EnsureExtracted(PackageConfig{SandboxName: "sbx_one"})
	if err != nil {
		t.Fatalf("EnsureExtracted() first error = %v", err)
	}
	second, err := manager.EnsureExtracted(PackageConfig{SandboxName: "sbx_two"})
	if err != nil {
		t.Fatalf("EnsureExtracted() second error = %v", err)
	}

	if first.Hash != second.Hash {
		t.Fatalf("hash mismatch: first=%q second=%q", first.Hash, second.Hash)
	}
	if first.Path != second.Path {
		t.Fatalf("path mismatch: first=%q second=%q", first.Path, second.Path)
	}
}

type dockerCall struct {
	Args []string
}
