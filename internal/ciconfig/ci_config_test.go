// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ciconfig_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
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
		"npm ci", "npm run build",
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

func TestGitHubCIRunsNativeMacOSChecksForTrustedEvents(t *testing.T) {
	workflow := readActionsWorkflow(t, "ci.yml")
	job := workflow.Jobs["macos"]
	if !reflect.DeepEqual(job.RunsOn, []any{"self-hosted", "macOS", "ARM64"}) {
		t.Fatalf("macOS runner labels = %#v", job.RunsOn)
	}
	const trustedEvents = "github.event_name != 'pull_request' || github.event.pull_request.head.repo.full_name == github.repository"
	if job.If != trustedEvents {
		t.Fatal("self-hosted macOS checks must exclude fork pull requests")
	}
	assertWorkflowFragments(t, actionsJobScript(t, workflow, "macos"), []string{
		"go test ./...", "go vet ./...", "go build -trimpath",
		`"${RUNNER_TEMP}/nemocua-macos" version`, `"${RUNNER_TEMP}/nemocua-macos" --help`,
	})
}

func TestGitHubReleaseBuildsAllCLIArchitectures(t *testing.T) {
	workflow := readActionsWorkflow(t, "release.yml")
	build := workflow.Jobs["build"]
	targets := make(map[string]bool)
	for _, target := range build.Strategy.Matrix.Include {
		targets[target.GOOS+"/"+target.GOARCH] = true
		var labels []string
		if err := json.Unmarshal([]byte(target.Runner), &labels); err != nil {
			t.Fatalf("invalid runner labels for %+v: %v", target, err)
		}
		want := []string{"self-hosted", "macOS", "ARM64"}
		if target.GOOS == "linux" {
			want = []string{"self-hosted", "Linux", "ARM64"}
			if target.GOARCH == "amd64" {
				want = []string{"self-hosted", "Linux", "X64", "amd64"}
			}
		}
		if !reflect.DeepEqual(labels, want) {
			t.Fatalf("runner labels for %s/%s = %v, want %v", target.GOOS, target.GOARCH, labels, want)
		}
	}
	expected := map[string]bool{"linux/amd64": true, "linux/arm64": true, "darwin/amd64": true, "darwin/arm64": true}
	if !reflect.DeepEqual(targets, expected) || len(build.Strategy.Matrix.Include) != 4 {
		t.Fatalf("release targets = %#v, want %#v", targets, expected)
	}
	assertWorkflowFragments(t, actionsJobScript(t, workflow, "build"), []string{
		"go build -trimpath -ldflags", "CGO_ENABLED=0", "TARGET_GOOS", "TARGET_GOARCH",
		"buildinfo.Version", "buildinfo.Commit", "buildinfo.Date", "nemocua_",
		"cp LICENSE NOTICE THIRD-PARTY.txt THIRD_PARTY_NOTICES.md",
		"nemocua LICENSE NOTICE THIRD-PARTY.txt THIRD_PARTY_NOTICES.md", "THIRD_PARTY_DEPENDENCIES.csv",
		"THIRD_PARTY_NPM_DEPENDENCIES.csv", "cp -R third_party", "tar -C package -czf",
	})
}

func TestGitHubReleaseChecksOnlyNativeMacOSBinary(t *testing.T) {
	workflow := readActionsWorkflow(t, "release.yml")
	for _, step := range workflow.Jobs["build"].Steps {
		if !strings.Contains(step.Run, "./package/nemocua version") {
			continue
		}
		if step.If != "matrix.goos == 'darwin' && matrix.goarch == 'arm64'" {
			t.Fatal("macOS startup check must run only on the native ARM64 target")
		}
		if !strings.Contains(step.Run, "./package/nemocua --help") {
			t.Fatal("macOS startup check must include --help")
		}
		return
	}
	t.Fatal("release workflow must check the native macOS binary")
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
		"sha256sum nemocua_*.tar.gz nemocua-cli.tar.gz install.sh install-agent-skill.sh > checksums.txt",
		"tar -czf dist/nemocua-cli.tar.gz", "LICENSE NOTICE", "cp scripts/install.sh scripts/install-agent-skill.sh dist/",
		"gh release upload", "dist/checksums.txt", "dist/install.sh", "dist/install-agent-skill.sh",
	})
}

func TestGitHubCLIReleaseTagRuleAcceptsStableAndDevBuildTags(t *testing.T) {
	workflow := readActionsWorkflow(t, "release.yml")
	script := actionsJobScript(t, workflow, "build")
	_, expression, ok := strings.Cut(script, " =~ ")
	if !ok {
		t.Fatal("release build must validate tag syntax")
	}
	expression, _, ok = strings.Cut(expression, " ]]; then")
	if !ok {
		t.Fatal("release tag validation expression is incomplete")
	}
	pattern, err := regexp.Compile(expression)
	if err != nil {
		t.Fatalf("compile release tag rule: %v", err)
	}
	for _, tag := range []string{"v0.0.20", "v0.0.20-dev-v0", "v0.0.20-dev-v20", "v0.0.20-dev-v21", "v12.34.56-dev-v999"} {
		if !pattern.MatchString(tag) {
			t.Errorf("release tag rule does not match %q", tag)
		}
	}
	for _, tag := range []string{"0.0.20-dev-v0", "v0.0.20-dev", "v0.0.20-dev-v", "v0.0.20-rc1", "v0.0.20-dev-v1-extra", "services-v0.0.20"} {
		if pattern.MatchString(tag) {
			t.Errorf("release tag rule unexpectedly matches %q", tag)
		}
	}
}

func TestHostedDocsLinkToGitHubRepository(t *testing.T) {
	for _, path := range []string{
		"docs/overview.mdx",
		"fern/docs.yml",
		"docs/docs/vm-byovm.mdx",
		"docs/quickstart/index.mdx",
		"docs/quickstart/installation.mdx",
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

func TestFernDocsCommandsValidateConfigurationMDXAndLinks(t *testing.T) {
	var pkg struct {
		Scripts         map[string]string `json:"scripts"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	content := readRepositoryFile(t, "hosted_docs/package.json")
	if err := json.Unmarshal([]byte(content), &pkg); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"start":       "fern docs dev --port 3000",
		"check":       "fern check --local",
		"check:mdx":   "fern docs md check",
		"check:links": "fern docs broken-links --strict",
		"build":       "npm run check && npm run check:mdx && npm run check:links",
	} {
		if pkg.Scripts[name] != want {
			t.Errorf("docs script %q = %q, want %q", name, pkg.Scripts[name], want)
		}
	}
	var config struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(readRepositoryFile(t, "hosted_docs/fern/fern.config.json")), &config); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(config.Version) || pkg.DevDependencies["fern-api"] != config.Version {
		t.Fatal("Fern configuration and npm manifest must pin the same exact CLI version")
	}
}

func TestHostedDocsExplainInstallationAndComputerUse(t *testing.T) {
	for path, fragments := range map[string][]string{
		"hosted_docs/docs/overview.mdx": {
			"/docs/quickstart/installation", "/docs/quickstart", "/docs/docs/tui",
			"OpenShell", "Desktop", "Browser", "Terminal", "Chrome DevTools Protocol",
			"../assets/videos/nemocua.mp4", repositoryURL + "/releases",
		},
		"hosted_docs/docs/quickstart/installation.mdx": {
			"nemocua_<version>_<os>_<arch>.tar.gz", "checksums.txt", "nemocua version",
			"Linux amd64", "Linux arm64", "macOS Intel", "macOS Apple Silicon",
			"nemocua agent-skill install", "/docs/docs/agent-skills",
		},
	} {
		t.Run(path, func(t *testing.T) {
			content := readRepositoryFile(t, path)
			for _, fragment := range fragments {
				if !strings.Contains(content, fragment) {
					t.Errorf("%s missing %q", path, fragment)
				}
			}
		})
	}
}

func TestGitHubDocsExplainDistribution(t *testing.T) {
	for path, fragments := range map[string][]string{
		"README.md": {
			"git clone https://github.com/NVIDIA/NemoCUA.git",
			"ghcr.io/nvidia/nemocua",
			"services-v<version>",
			"ghcr.io/nvidia/nemocua:v0.1.0-dev-codex-v1",
		},
		"hosted_docs/docs/docs/vm-byovm.mdx":  {"GitHub", "--service-tag", ".manifest.json", "verifies"},
		"hosted_docs/docs/docs/managed.mdx":   {"ghcr.io/nvidia/nemocua:latest", "Cosign", "signature"},
		"hosted_docs/docs/docs/inference.mdx": {"--base-url https://integrate.api.nvidia.com", "For public NVIDIA API access"},
	} {
		t.Run(path, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
			if err != nil {
				t.Fatal(err)
			}
			for _, fragment := range fragments {
				if !strings.Contains(string(content), fragment) {
					t.Errorf("distribution docs missing %q", fragment)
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
	path := filepath.Join("..", "..", "hosted_docs", "docs", "docs", "agent-skills.mdx")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	page := string(content)
	for _, want := range []string{
		"Agent Skills",
		"nemocua agent-skill install",
		"--agent codex",
		"--dry-run",
		"~/.codex/skills/nemocua-cli",
		"~/.claude/skills/nemocua-cli",
		"~/.agents/skills/nemocua-cli",
		"nemocua agent-skill uninstall",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("hosted_docs/docs/docs/agent-skills.mdx missing %q", want)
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

func readRepositoryFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(content)
}
