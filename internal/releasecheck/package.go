// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package releasecheck builds and qualifies the CLI's release assets without publishing them.
package releasecheck

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var Targets = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"}

var legalFiles = []string{"LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md", "THIRD_PARTY_DEPENDENCIES.csv", "THIRD_PARTY_DEPENDENCIES.csv.license", "THIRD_PARTY_NPM_DEPENDENCIES.csv", "THIRD_PARTY_NPM_DEPENDENCIES.csv.license"}

// Options identifies the source and the exact candidate metadata used by every stage.
type Options struct {
	Root, Out, Tag, Commit, Date, GoVersion string
}

func (o Options) Version() string { return strings.TrimPrefix(o.Tag, "v") }

func (o Options) Archive(target string) string {
	return "nemocua_" + o.Version() + "_" + strings.ReplaceAll(target, "/", "_") + ".tar.gz"
}

func (o Options) Check() error {
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-dev-v[0-9]+)?$`).MatchString(o.Tag) {
		return fmt.Errorf("invalid CLI release tag %q", o.Tag)
	}
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(o.Commit) {
		return fmt.Errorf("expected full source commit, got %q", o.Commit)
	}
	_, err := time.Parse(time.RFC3339, o.Date)
	return err
}

// Build creates the same binary and archive for local qualification and GitHub Actions.
func Build(o Options, target string) error {
	if err := o.Check(); err != nil {
		return err
	}
	if !contains(Targets, target) {
		return fmt.Errorf("unsupported release target %q", target)
	}
	if err := os.MkdirAll(o.Out, 0755); err != nil {
		return err
	}
	fingerprint, _, err := SourceFingerprint(o.Root)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp("", "nemocua-package-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage) //nolint:errcheck // Temporary build directory.
	parts := strings.Split(target, "/")
	flags := "-s -w -X github.com/NVIDIA/NemoCUA/internal/buildinfo.Version=" + o.Version() +
		" -X github.com/NVIDIA/NemoCUA/internal/buildinfo.Commit=" + o.Commit +
		" -X github.com/NVIDIA/NemoCUA/internal/buildinfo.Date=" + o.Date
	command := exec.Command("go", "build", "-mod=readonly", "-buildvcs=true", "-trimpath", "-ldflags", flags, "-o", filepath.Join(stage, "nemocua"), ".")
	command.Dir = o.Root
	command.Env = environment(map[string]string{"GOOS": parts[0], "GOARCH": parts[1], "CGO_ENABLED": "0", "GOTOOLCHAIN": "go" + o.GoVersion})
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("build %s: %w", target, err)
	}
	return packageCLI(o, target, stage, fingerprint)
}

func packageCLI(o Options, target, stage, fingerprint string) error {
	files, err := cliPayload(o.Root)
	if err != nil {
		return err
	}
	files["nemocua"] = filepath.Join(stage, "nemocua")
	if err := addBuildProvenance(o, target, stage, fingerprint, files); err != nil {
		return err
	}
	archive := filepath.Join(stage, o.Archive(target))
	if err := writeArchive(archive, files, o.Date); err != nil {
		return err
	}
	current, _, err := SourceFingerprint(o.Root)
	if err != nil {
		return err
	}
	if current != fingerprint {
		return fmt.Errorf("source changed during build; rebuild %s", target)
	}
	// Copy only the completed, checked archive; the temporary stage may be on another filesystem.
	content, err := os.ReadFile(archive)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(o.Out, o.Archive(target)), content, 0644)
}

func cliPayload(root string) (map[string]string, error) {
	files := make(map[string]string)
	for _, name := range legalFiles {
		files[name] = filepath.Join(root, name)
	}
	err := addTree(files, root, "third_party")
	return files, err
}

func skillPayload(root string) (map[string]string, error) {
	files := map[string]string{"LICENSE": filepath.Join(root, "LICENSE"), "NOTICE": filepath.Join(root, "NOTICE")}
	err := addTree(files, filepath.Join(root, "agent_skills", "nemocua-cli"), ".")
	return files, err
}

func addTree(files map[string]string, root, relative string) error {
	names, err := sourceFiles(root, "--cached", "--", relative)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("no tracked release files under %s", filepath.Join(root, relative))
	}
	for _, name := range names {
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := regularSource(root, name); err != nil {
			return err
		}
		files[name] = filename
	}
	return nil
}

func regularSource(root, name string) error {
	root = filepath.Clean(root)
	filename := filepath.Join(root, filepath.FromSlash(name))
	for current := filename; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if (current == filename && !info.Mode().IsRegular()) || (current != filename && !info.IsDir()) {
			return fmt.Errorf("release source is not a regular file or directory: %s", current)
		}
		if current == root {
			return nil
		}
	}
}

func writeArchive(destination string, files map[string]string, date string) (err error) {
	output, err := os.Create(destination)
	if err != nil {
		return err
	}
	defer func() { err = firstError(err, output.Close()) }()
	compressed := gzip.NewWriter(output)
	defer func() { err = firstError(err, compressed.Close()) }()
	archive := tar.NewWriter(compressed)
	defer func() { err = firstError(err, archive.Close()) }()
	stamp, err := time.Parse(time.RFC3339, date)
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(files) {
		if err := writeMember(archive, name, files[name], stamp); err != nil {
			return err
		}
	}
	return nil
}

func writeMember(archive *tar.Writer, name, source string, stamp time.Time) error {
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close() //nolint:errcheck // Read-only file.
	info, err := file.Stat()
	if err != nil {
		return err
	}
	mode := int64(0644)
	if name == "nemocua" || info.Mode()&0111 != 0 {
		mode = 0755
	}
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: info.Size(), ModTime: stamp, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.Copy(archive, file)
	return err
}

func Assets(o Options) []string {
	names := []string{"nemocua-cli.tar.gz", "install.sh", "install-agent-skill.sh"}
	for _, target := range Targets {
		names = append(names, o.Archive(target))
	}
	sort.Strings(names)
	return names
}

// Assemble adds the skill/installers and emits an exact manifest for the seven assets.
func Assemble(o Options) error {
	if err := o.Check(); err != nil {
		return err
	}
	files, err := skillPayload(o.Root)
	if err != nil {
		return err
	}
	if err := writeArchive(filepath.Join(o.Out, "nemocua-cli.tar.gz"), files, o.Date); err != nil {
		return err
	}
	for _, name := range []string{"install.sh", "install-agent-skill.sh"} {
		content, err := os.ReadFile(filepath.Join(o.Root, "scripts", name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(o.Out, name), content, 0755); err != nil {
			return err
		}
	}
	var manifest strings.Builder
	for _, name := range Assets(o) {
		digest, err := hashFile(filepath.Join(o.Out, name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&manifest, "%s  %s\n", digest, name)
	}
	return os.WriteFile(filepath.Join(o.Out, "checksums.txt"), []byte(manifest.String()), 0644)
}

func hashFile(name string) (string, error) {
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close() //nolint:errcheck // Read-only file.
	digest := sha256.New()
	_, err = io.Copy(digest, file)
	return fmt.Sprintf("%x", digest.Sum(nil)), err
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func environment(overrides map[string]string) []string {
	var result []string
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		if _, overridden := overrides[name]; !overridden {
			result = append(result, item)
		}
	}
	for _, name := range sortedKeys(overrides) {
		result = append(result, name+"="+overrides[name])
	}
	return result
}

func firstError(first, second error) error {
	if first != nil {
		return first
	}
	return second
}
