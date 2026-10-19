// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package releasecheck

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type SmokeResult struct {
	Target   string `json:"target"`
	Script   string `json:"script"`
	Scenario string `json:"scenario"`
	Passed   bool   `json:"passed"`
	Detail   string `json:"detail"`
}

// Smoke exercises real release assets on the executing OS/architecture. It uses
// a loopback server and temporary homes; it does not contact GitHub or the gateway.
func Smoke(o Options) ([]SmokeResult, error) {
	target := runtime.GOOS + "/" + runtime.GOARCH
	if !contains(Targets, target) {
		return nil, fmt.Errorf("unsupported installer runtime %s", target)
	}
	var results []SmokeResult
	for _, script := range []string{"install.sh", "install-agent-skill.sh"} {
		for _, scenario := range []string{"pinned", "prefixed", "latest", "tampered", "missing_checksum", "duplicate_checksum", "missing_manifest", "service_release"} {
			detail, err := smokeInstaller(o, script, scenario)
			result := SmokeResult{Target: target, Script: script, Scenario: scenario, Passed: err == nil, Detail: detail}
			if err != nil {
				result.Detail += "\n" + err.Error()
			}
			results = append(results, result)
		}
	}
	for _, result := range results {
		if !result.Passed {
			return results, fmt.Errorf("installer qualification failed: %s/%s", result.Script, result.Scenario)
		}
	}
	return results, nil
}

func smokeInstaller(o Options, script, scenario string) (string, error) {
	home, err := os.MkdirTemp("", "nemocua-install-check-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(home) //nolint:errcheck // Isolated temporary installation.
	target := installerTarget(home, script)
	if err := prepareExisting(home, script); err != nil {
		return "", err
	}
	server := httptest.NewServer(installerHandler(o, script, scenario))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", filepath.Join(o.Out, script))
	command.Env = installerEnvironment(o, home, server.URL, scenario)
	output, runErr := command.CombinedOutput()
	if ctx.Err() != nil {
		return string(output), fmt.Errorf("installer timed out: %w", ctx.Err())
	}
	if !contains([]string{"pinned", "prefixed", "latest"}, scenario) {
		return string(output), checkRejectedInstalls(home, script, scenario, string(output), runErr)
	}
	if runErr != nil {
		return string(output), runErr
	}
	detail, err := checkInstalled(o, home, script, target)
	return string(output) + detail, err
}

func installerTargets(home, script string) []string {
	if script == "install.sh" {
		return []string{installerTarget(home, script)}
	}
	var targets []string
	for _, agent := range []string{".codex", ".claude", ".agents"} {
		targets = append(targets, filepath.Join(home, agent, "skills", "nemocua-cli", "SKILL.md"))
	}
	return targets
}

func prepareExisting(home, script string) error {
	for _, target := range installerTargets(home, script) {
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte("existing-installation"), 0644); err != nil {
			return err
		}
	}
	return nil
}

func installerTarget(home, script string) string {
	if script == "install.sh" {
		return filepath.Join(home, "bin", "nemocua")
	}
	return filepath.Join(home, ".codex", "skills", "nemocua-cli", "SKILL.md")
}

func installerEnvironment(o Options, home, base, scenario string) []string {
	version := o.Version()
	if scenario == "prefixed" {
		version = o.Tag
	}
	if servesLatest(scenario) {
		version = "latest"
	}
	return []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + os.TempDir(),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"NEMOCUA_INSTALL_DIR=" + filepath.Join(home, "bin"),
		"NEMOCUA_INSTALL_BASE_URL=" + base, "NEMOCUA_INSTALL_VERSION=" + version,
		"NEMOCUA_AGENT_SKILL_BASE_URL=" + base, "NEMOCUA_AGENT_SKILL_VERSION=" + version,
		"NEMOCUA_AGENT_SKILL_AGENT=all",
	}
}

func installerHandler(o Options, script, scenario string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := "/releases/download/" + o.Tag + "/"
		if servesLatest(scenario) {
			prefix = "/releases/latest/download/"
		}
		name := strings.TrimPrefix(r.URL.Path, prefix)
		if name == r.URL.Path || !published(o, scenario, name) {
			http.NotFound(w, r)
			return
		}
		content, err := os.ReadFile(filepath.Join(o.Out, name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if name == "checksums.txt" {
			content = alteredChecksums(o, script, scenario, content)
		}
		if scenario == "tampered" && strings.HasSuffix(name, ".tar.gz") {
			content = append(content, '!')
		}
		_, _ = w.Write(content)
	})
}

func published(o Options, scenario, name string) bool {
	switch {
	case name == "checksums.txt":
		return scenario != "missing_manifest"
	case scenario == "service_release":
		// A services-only release publishes its own manifest but no CLI or skill assets.
		return false
	default:
		return contains(Assets(o), name)
	}
}

func alteredChecksums(o Options, script, scenario string, content []byte) []byte {
	name := "nemocua-cli.tar.gz"
	if script == "install.sh" {
		name = o.Archive(runtime.GOOS + "/" + runtime.GOARCH)
	}
	var selected string
	var kept []string
	for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
		if strings.HasSuffix(line, "  "+name) {
			selected = line
		} else {
			kept = append(kept, line)
		}
	}
	switch scenario {
	case "missing_checksum":
		return []byte(strings.Join(kept, "\n") + "\n")
	case "duplicate_checksum":
		return append(content, []byte(selected+"\n")...)
	case "service_release":
		return []byte(strings.Repeat("0", 64) + "  nemocua-services-linux-arm64.tar.gz\n")
	default:
		return content
	}
}

func servesLatest(scenario string) bool {
	return scenario == "latest" || scenario == "service_release"
}

// rejectionReasons holds installer messages that identify the check that must
// reject each scenario. Download failures are omitted: curl and wget word them differently.
var rejectionReasons = map[string]string{
	"install.sh/tampered":                       "FAILED",
	"install.sh/missing_checksum":               "Release checksum is missing or ambiguous",
	"install.sh/duplicate_checksum":             "Release checksum is missing or ambiguous",
	"install.sh/service_release":                "Release has no unique CLI archive",
	"install-agent-skill.sh/tampered":           "FAILED",
	"install-agent-skill.sh/missing_checksum":   "Release checksum is missing or ambiguous",
	"install-agent-skill.sh/duplicate_checksum": "Release checksum is missing or ambiguous",
}

func checkRejectedInstalls(home, script, scenario, output string, runErr error) error {
	if runErr == nil {
		return fmt.Errorf("installer accepted invalid release assets")
	}
	if reason := rejectionReasons[script+"/"+scenario]; reason != "" && !strings.Contains(output, reason) {
		return fmt.Errorf("installer failed without reporting %q", reason)
	}
	for _, target := range installerTargets(home, script) {
		if err := checkUnchanged(target); err != nil {
			return err
		}
	}
	return nil
}

func checkUnchanged(target string) error {
	content, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	if string(content) != "existing-installation" {
		return fmt.Errorf("failed installer changed the existing installation")
	}
	return nil
}

func checkInstalled(o Options, home, script, target string) (string, error) {
	if script != "install.sh" {
		return "skill installed for Codex, Claude, and generic agents\n", checkInstalledSkills(o, home)
	}
	temporary, err := os.MkdirTemp("", "nemocua-expected-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temporary) //nolint:errcheck // Temporary expected binary.
	expected := filepath.Join(temporary, "nemocua")
	if _, err := scanArchive(filepath.Join(o.Out, o.Archive(runtime.GOOS+"/"+runtime.GOARCH)), expected); err != nil {
		return "", err
	}
	if err := equalFiles(target, expected); err != nil {
		return "", err
	}
	return executeCLI(o, home, target)
}

func checkInstalledSkills(o Options, home string) error {
	files, err := skillPayload(o.Root)
	if err != nil {
		return err
	}
	for _, agent := range []string{".codex", ".claude", ".agents"} {
		for _, name := range sortedKeys(files) {
			target := filepath.Join(home, agent, "skills", "nemocua-cli", filepath.FromSlash(name))
			if err := equalFiles(target, files[name]); err != nil {
				return err
			}
		}
	}
	return nil
}

func equalFiles(got, want string) error {
	a, err := hashFile(got)
	if err != nil {
		return err
	}
	b, err := hashFile(want)
	if err != nil {
		return err
	}
	if a != b {
		return fmt.Errorf("installed bytes differ: %s", got)
	}
	return nil
}

func executeCLI(o Options, home, target string) (string, error) {
	want := fmt.Sprintf("nemocua %s (commit: %s, built: %s)\n", o.Version(), o.Commit, o.Date)
	output, err := runCLI(o, home, target, "version")
	if err != nil {
		return string(output), err
	}
	if !bytes.Equal(output, []byte(want)) {
		return string(output), fmt.Errorf("unexpected version output, want %q", want)
	}
	help, err := runCLI(o, home, target, "--help")
	if err != nil || !bytes.Contains(help, []byte("Usage:")) {
		return string(output) + string(help), fmt.Errorf("CLI help failed: %v", err)
	}
	return string(output) + "--help passed\n", nil
}

func runCLI(o Options, home, target, argument string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, target, argument)
	command.Env = installerEnvironment(o, home, "http://127.0.0.1", "pinned")
	return command.CombinedOutput()
}
