// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ciconfig_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type actionsWorkflow struct {
	On          map[string]any        `yaml:"on"`
	Permissions map[string]string     `yaml:"permissions"`
	Env         map[string]string     `yaml:"env"`
	Jobs        map[string]actionsJob `yaml:"jobs"`
}

type actionsJob struct {
	If          string            `yaml:"if"`
	RunsOn      any               `yaml:"runs-on"`
	Needs       []string          `yaml:"needs"`
	Permissions map[string]string `yaml:"permissions"`
	Steps       []actionsStep     `yaml:"steps"`
	Strategy    struct {
		Matrix struct {
			Include []releaseTarget `yaml:"include"`
		} `yaml:"matrix"`
	} `yaml:"strategy"`
}

type actionsStep struct {
	Name string `yaml:"name"`
	If   string `yaml:"if"`
	Uses string `yaml:"uses"`
	Run  string `yaml:"run"`
}

type releaseTarget struct {
	GOOS   string `yaml:"goos"`
	GOARCH string `yaml:"goarch"`
	Runner string `yaml:"runner"`
}

const repositoryURL = "https://github.com/NVIDIA/NemoCUA"
const docsPlaceholderURL = "https://docs-migration-pending.invalid/nemocua-cli"

func TestGitHubCIRunsGoAndDocumentationChecks(t *testing.T) {
	workflow := readActionsWorkflow(t, "ci.yml")
	if workflow.Permissions["contents"] != "read" {
		t.Fatal("CI must use read-only contents permission")
	}
	for _, event := range []string{"push", "pull_request", "workflow_dispatch"} {
		if _, ok := workflow.On[event]; !ok {
			t.Fatalf("CI trigger %q missing", event)
		}
	}
	assertWorkflowFragments(t, actionsJobScript(t, workflow, "go"), []string{
		"go test ./...", "go vet ./...", "go build ./...",
		"golang.org/x/vuln/cmd/govulncheck@v1.8.0",
		"github.com/uudashr/gocognit/cmd/gocognit@v1.2.1",
		"-test -over 15", "git ls-files '*.go'",
	})
	assertWorkflowFragments(t, actionsJobScript(t, workflow, "docs"), []string{
		"npm ci", "npm run audit:ci", "npm run check:braces-depth",
		"npm run check:fast-uri-host", "npm run check:image-size-parsers", "npm run build",
	})
	var uses []string
	for _, step := range workflow.Jobs["go"].Steps {
		uses = append(uses, step.Uses)
	}
	assertWorkflowFragments(t, strings.Join(uses, "\n"), []string{"golangci/golangci-lint-action@v8"})
	if workflow.Env["GOLANGCI_LINT_VERSION"] != "v2.11.3" {
		t.Fatalf("lint version = %q", workflow.Env["GOLANGCI_LINT_VERSION"])
	}
}

func TestGitHubReleaseBuildsAllCLIArchitectures(t *testing.T) {
	workflow := readActionsWorkflow(t, "release.yml")
	build := workflow.Jobs["build"]
	targets := make(map[string]bool)
	for _, target := range build.Strategy.Matrix.Include {
		targets[target.GOOS+"/"+target.GOARCH] = true
		if !strings.Contains(target.Runner, "self-hosted") {
			t.Fatalf("runner for %+v is not self-hosted", target)
		}
	}
	expected := map[string]bool{"linux/amd64": true, "linux/arm64": true, "darwin/amd64": true, "darwin/arm64": true}
	if !reflect.DeepEqual(targets, expected) || len(build.Strategy.Matrix.Include) != 4 {
		t.Fatalf("release targets = %#v, want %#v", targets, expected)
	}
	assertWorkflowFragments(t, actionsJobScript(t, workflow, "build"), []string{
		"go run ./tools/releasecheck -mode build", "TARGET_GOOS", "TARGET_GOARCH",
		"-tag", "RELEASE_TAG", "-date", "RELEASE_CREATED_AT", "-out dist",
	})
}

func TestGitHubReleasePublishesAssetsAfterAllBuilds(t *testing.T) {
	workflow := readActionsWorkflow(t, "release.yml")
	release, ok := workflow.On["release"].(map[string]any)
	if !ok || !reflect.DeepEqual(release["types"], []any{"published"}) {
		t.Fatalf("release trigger = %#v, want published release", workflow.On["release"])
	}
	publish := workflow.Jobs["publish"]
	if !reflect.DeepEqual(publish.Needs, []string{"build"}) {
		t.Fatalf("publish dependencies = %#v, want build", publish.Needs)
	}
	if workflow.Permissions["contents"] != "read" || publish.Permissions["contents"] != "write" {
		t.Fatal("only the publishing job should have contents write permission")
	}
	assertWorkflowFragments(t, actionsJobScript(t, workflow, "publish"), []string{
		"go run ./tools/releasecheck -mode assemble", "go run ./tools/releasecheck -mode smoke",
		"gh release upload", "dist/checksums.txt", "dist/install.sh", "dist/install-agent-skill.sh",
	})
}

func TestGitHubReleaseDryRunNeverUploads(t *testing.T) {
	workflow := readActionsWorkflow(t, "release.yml")
	if _, ok := workflow.On["workflow_dispatch"]; !ok {
		t.Fatal("release workflow needs a manual dry-run trigger")
	}
	for _, step := range workflow.Jobs["publish"].Steps {
		if strings.Contains(step.Run, "gh release upload") && step.If != "github.event_name == 'release'" {
			t.Fatalf("upload step condition = %q; manual runs must not publish", step.If)
		}
	}
}

func TestHostedDocsLinkToGitHubRepository(t *testing.T) {
	for _, path := range []string{
		"src/pages/index.tsx",
		"docs/docs/vm-byovm.md",
		"docs/quickstart/index.md",
		"docs/quickstart/installation.md",
	} {
		t.Run(path, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "..", "hosted_docs", filepath.FromSlash(path)))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(content), repositoryURL) {
				t.Fatal("hosted docs must link to the GitHub repository")
			}
		})
	}
}

func TestHostedDocsContentUsesMigrationPlaceholders(t *testing.T) {
	indexPath := filepath.Join("..", "..", "hosted_docs", "src", "pages", "index.tsx")
	indexContent, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", indexPath, err)
	}
	index := string(indexContent)
	for _, want := range []string{
		docsPlaceholderURL,
		"curl -LsSf " + docsPlaceholderURL + "/install.sh | sh",
		"placeholders pending GitHub migration",
		"https://github.com/NVIDIA/NemoCUA/releases",
		"--base-url https://integrate.api.nvidia.com",
		"NeMoCUA CLI",
		"A desktop for every agent",
		"Give each agent a desktop it can control.",
		"OpenShell",
		"Docs",
		"installStack",
		"Computer Use Agent",
		"/videos/nemocua.mp4",
		"install-agent-skill.sh",
		"nemocua agent-skill install",
		"/docs/docs/agent-skills",
		"Computer use demo",
		"BYOVM",
		"Inference Management",
		"Linux amd64",
		"Linux arm64",
		"macOS Intel",
		"macOS Apple Silicon",
	} {
		if !strings.Contains(index, want) {
			t.Fatalf("hosted_docs/src/pages/index.tsx missing %q", want)
		}
	}
	if strings.Contains(index, "Agentic task automation") {
		t.Fatal("hosted docs homepage should focus on computer use, not generic agentic task automation")
	}
}

func TestGitHubMigrationDocsExplainDistribution(t *testing.T) {
	for path, fragments := range map[string][]string{
		"README.md": {
			"git clone https://github.com/NVIDIA/NemoCUA.git",
			"ghcr.io/nvidia/nemocua",
			"services-v<version>",
			"ghcr.io/nvidia/nemocua:v0.1.0-dev-codex-v1",
		},
		"hosted_docs/docs/docs/vm-byovm.md":  {"GitHub", "GH_TOKEN", "GITHUB_TOKEN", ".manifest.json"},
		"hosted_docs/docs/docs/managed.md":   {"ghcr.io/nvidia/nemocua:latest", "Cosign", "signature"},
		"hosted_docs/docs/docs/inference.md": {"--base-url https://integrate.api.nvidia.com", "internal Inference Hub"},
	} {
		t.Run(path, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
			if err != nil {
				t.Fatal(err)
			}
			for _, fragment := range fragments {
				if !strings.Contains(string(content), fragment) {
					t.Errorf("migration docs missing %q", fragment)
				}
			}
		})
	}
}

func TestInstallerScriptUsesGitHubReleaseArtifacts(t *testing.T) {
	path := filepath.Join("..", "..", "scripts", "install.sh")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	script := string(content)
	for _, want := range []string{
		"nemocua_${tag#v}_${os}_${arch}.tar.gz",
		"/releases/latest/download",
		"/releases/download/${tag}",
		"checksums.txt",
		"sha256sum -c",
		"NEMOCUA_INSTALL_BASE_URL",
		repositoryURL,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("install.sh missing %q", want)
		}
	}
}

func TestAgentSkillInstallerScriptDocumentsPublishedSkill(t *testing.T) {
	path := filepath.Join("..", "..", "scripts", "install-agent-skill.sh")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	script := string(content)
	for _, want := range []string{
		"$skill_name.tar.gz",
		"NEMOCUA_AGENT_SKILL_BASE_URL",
		repositoryURL,
		"NEMOCUA_AGENT_SKILL_VERSION",
		"/releases/latest/download",
		"/releases/download/${tag}",
		"checksums.txt",
		"sha256sum -c",
		"$HOME/.codex/skills/$skill_name",
		"$HOME/.claude/skills/$skill_name",
		"$HOME/.agents/skills/$skill_name",
		"--uninstall",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("install-agent-skill.sh missing %q", want)
		}
	}
}

func TestAgentSkillsConfigurationPageDocumentsInstallFlow(t *testing.T) {
	path := filepath.Join("..", "..", "hosted_docs", "docs", "docs", "agent-skills.md")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	page := string(content)
	for _, want := range []string{
		"Agent Skills",
		"nemocua agent-skill install",
		"install-agent-skill.sh",
		"~/.codex/skills/nemocua-cli",
		"nemocua agent-skill uninstall",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("hosted_docs/docs/docs/agent-skills.md missing %q", want)
		}
	}
}

func readActionsWorkflow(t *testing.T, name string) actionsWorkflow {
	t.Helper()
	path := filepath.Join("..", "..", ".github", "workflows", name)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var workflow actionsWorkflow
	if err := yaml.Unmarshal(content, &workflow); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return workflow
}

func actionsJobScript(t *testing.T, workflow actionsWorkflow, name string) string {
	t.Helper()
	job, ok := workflow.Jobs[name]
	if !ok {
		t.Fatalf("workflow job %q missing", name)
	}
	var scripts []string
	for _, step := range job.Steps {
		scripts = append(scripts, step.Run)
	}
	return strings.Join(scripts, "\n")
}

func assertWorkflowFragments(t *testing.T, content string, fragments []string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(content, fragment) {
			t.Fatalf("workflow missing %q", fragment)
		}
	}
}
