// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package releasecheck

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type Asset struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

type member struct {
	digest string
	mode   int64
}

// Validate checks all assets against checksums, source payloads, and build metadata.
func Validate(o Options) ([]Asset, error) {
	if err := o.Check(); err != nil {
		return nil, err
	}
	if err := validateToolchainNotices(o); err != nil {
		return nil, err
	}
	assets, err := validateManifest(o)
	if err != nil {
		return nil, err
	}
	fingerprint, _, err := SourceFingerprint(o.Root)
	if err != nil {
		return assets, err
	}
	for _, target := range Targets {
		if err := validateCLI(o, target, fingerprint); err != nil {
			return assets, fmt.Errorf("%s: %w", target, err)
		}
	}
	files, err := skillPayload(o.Root)
	if err != nil {
		return assets, err
	}
	members, err := scanArchive(filepath.Join(o.Out, "nemocua-cli.tar.gz"), "")
	if err != nil {
		return assets, err
	}
	if err := comparePayload(members, files); err != nil {
		return assets, fmt.Errorf("skill archive: %w", err)
	}
	return assets, validateInstallerSources(o)
}

func validateManifest(o Options) ([]Asset, error) {
	content, err := os.ReadFile(filepath.Join(o.Out, "checksums.txt"))
	if err != nil {
		return nil, err
	}
	entries, err := parseManifest(content)
	if err != nil {
		return nil, err
	}
	expected := Assets(o)
	if len(entries) != len(expected) {
		return nil, fmt.Errorf("checksum manifest has %d entries, expected %d", len(entries), len(expected))
	}
	if err := rejectUnexpectedAssets(o.Out, expected); err != nil {
		return nil, err
	}
	var assets []Asset
	for _, name := range expected {
		digest, err := hashFile(filepath.Join(o.Out, name))
		if err != nil {
			return assets, err
		}
		if entries[name] != digest {
			return assets, fmt.Errorf("missing or incorrect checksum for %s", name)
		}
		assets = append(assets, Asset{Name: name, SHA256: digest})
	}
	return assets, nil
}

func rejectUnexpectedAssets(directory string, expected []string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == "checksums.txt" || strings.HasSuffix(name, ".json") || contains(expected, name) {
			continue
		}
		return fmt.Errorf("unexpected release asset %s; use a fresh output directory", name)
	}
	return nil
}

func parseManifest(content []byte) (map[string]string, error) {
	entries := make(map[string]string)
	pattern := regexp.MustCompile(`^([0-9a-f]{64})  ([A-Za-z0-9_.-]+)$`)
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		match := pattern.FindStringSubmatch(scanner.Text())
		if match == nil {
			return nil, fmt.Errorf("invalid checksum line %q", scanner.Text())
		}
		if _, duplicate := entries[match[2]]; duplicate {
			return nil, fmt.Errorf("duplicate checksum for %s", match[2])
		}
		entries[match[2]] = match[1]
	}
	return entries, scanner.Err()
}

func validateCLI(o Options, target, fingerprint string) error {
	temporary, err := os.MkdirTemp("", "nemocua-inspect-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary) //nolint:errcheck // Temporary inspection directory.
	binary := filepath.Join(temporary, "nemocua")
	members, err := scanArchive(filepath.Join(o.Out, o.Archive(target)), binary)
	if err != nil {
		return err
	}
	if members["nemocua"].mode != 0755 {
		return fmt.Errorf("CLI executable mode = %o, expected 755", members["nemocua"].mode)
	}
	if err := validateBuildProvenance(o, target, fingerprint, members); err != nil {
		return err
	}
	delete(members, "nemocua")
	files, err := cliPayload(o.Root)
	if err != nil {
		return err
	}
	if err := comparePayload(members, files); err != nil {
		return err
	}
	if err := validateBinary(binary, target); err != nil {
		return err
	}
	return validateBuildInfo(binary, target, o)
}

func scanArchive(filename, binary string) (map[string]member, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close() //nolint:errcheck // Read-only file.
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer compressed.Close() //nolint:errcheck // Read-only stream.
	members, err := readMembers(tar.NewReader(compressed), binary)
	if err != nil {
		return nil, err
	}
	// Reading through gzip EOF verifies the footer, even after tar's end marker.
	_, err = io.Copy(io.Discard, compressed)
	return members, err
}

func readMembers(archive *tar.Reader, binary string) (map[string]member, error) {
	members := make(map[string]member)
	seen := make(map[string]bool)
	var total int64
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return members, nil
		}
		if err != nil {
			return nil, err
		}
		name, err := safeMember(header, seen)
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeDir {
			continue
		}
		total += header.Size
		if header.Size > 256<<20 || total > 1<<30 {
			return nil, fmt.Errorf("archive exceeds inspection size limit")
		}
		entry, err := readMember(archive, header, name, binary)
		if err != nil {
			return nil, err
		}
		members[name] = entry
	}
}

func safeMember(header *tar.Header, seen map[string]bool) (string, error) {
	name := path.Clean(header.Name)
	if path.IsAbs(header.Name) || strings.Contains(header.Name, "\\") || contains(strings.Split(header.Name, "/"), "..") {
		return "", fmt.Errorf("unsafe archive path %q", header.Name)
	}
	if name == "." && header.Typeflag != tar.TypeDir {
		return "", fmt.Errorf("invalid archive member %q", header.Name)
	}
	if seen[name] {
		return "", fmt.Errorf("duplicate archive path %q", name)
	}
	seen[name] = true
	if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir {
		return "", fmt.Errorf("archive contains link or special member %q", name)
	}
	if header.Mode&07000 != 0 {
		return "", fmt.Errorf("archive has privileged permissions on %q", name)
	}
	return name, nil
}

func readMember(archive io.Reader, header *tar.Header, name, binary string) (member, error) {
	digest := sha256.New()
	var writer io.Writer = digest
	if name == "nemocua" && binary != "" {
		file, err := os.OpenFile(binary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
		if err != nil {
			return member{}, err
		}
		defer file.Close() //nolint:errcheck // Temporary inspection copy; checked on copy.
		writer = io.MultiWriter(digest, file)
	}
	_, err := io.Copy(writer, archive)
	return member{digest: fmt.Sprintf("%x", digest.Sum(nil)), mode: header.Mode}, err
}

func comparePayload(members map[string]member, expected map[string]string) error {
	if len(members) != len(expected) {
		return fmt.Errorf("payload has %d files, expected %d", len(members), len(expected))
	}
	for _, name := range sortedKeys(expected) {
		digest, err := hashFile(expected[name])
		if err != nil {
			return err
		}
		if members[name].digest != digest {
			return fmt.Errorf("missing or changed payload file %s", name)
		}
	}
	return nil
}

func validateBinary(binary, target string) error {
	parts := strings.Split(target, "/")
	if parts[0] == "linux" {
		file, err := elf.Open(binary)
		if err != nil {
			return err
		}
		defer file.Close() //nolint:errcheck // Read-only file.
		want := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[parts[1]]
		if file.Class != elf.ELFCLASS64 || file.Machine != want {
			return fmt.Errorf("unexpected ELF architecture %s/%s", file.Class, file.Machine)
		}
		return nil
	}
	file, err := macho.Open(binary)
	if err != nil {
		return err
	}
	defer file.Close() //nolint:errcheck // Read-only file.
	want := map[string]macho.Cpu{"amd64": macho.CpuAmd64, "arm64": macho.CpuArm64}[parts[1]]
	if file.Cpu != want {
		return fmt.Errorf("unexpected Mach-O architecture %s", file.Cpu)
	}
	return nil
}

func validateBuildInfo(binary, target string, o Options) error {
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return err
	}
	if info.GoVersion != "go"+o.GoVersion {
		return fmt.Errorf("toolchain %s, expected go%s", info.GoVersion, o.GoVersion)
	}
	settings := make(map[string]string)
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	parts := strings.Split(target, "/")
	for key, want := range map[string]string{"GOOS": parts[0], "GOARCH": parts[1], "CGO_ENABLED": "0", "-trimpath": "true"} {
		if settings[key] != want {
			return fmt.Errorf("build setting %s=%q, expected %q", key, settings[key], want)
		}
	}
	if revision := settings["vcs.revision"]; revision != "" && revision != o.Commit {
		return fmt.Errorf("VCS revision %s differs from candidate %s", revision, o.Commit)
	}
	if info.Path != "github.com/NVIDIA/NemoCUA" {
		return fmt.Errorf("unexpected main package %s", info.Path)
	}
	// Go omits linker flags from build info with -trimpath. String presence is
	// only a preflight: Smoke checks the actual version/commit/date output.
	content, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	for key, want := range map[string]string{"version": o.Version(), "commit": o.Commit, "date": o.Date} {
		if !bytes.Contains(content, []byte(want)) {
			return fmt.Errorf("missing embedded %s string %s", key, want)
		}
	}
	return nil
}

func validateToolchainNotices(o Options) error {
	for _, name := range []string{"LICENSE", "PATENTS", "THIRD_PARTY_NOTICES"} {
		file := filepath.Join(o.Root, "third_party", "licenses", "go-stdlib", "go"+o.GoVersion, name)
		if _, err := os.Stat(file); err != nil {
			return fmt.Errorf("toolchain go%s notices: %w", o.GoVersion, err)
		}
	}
	notice, err := os.ReadFile(filepath.Join(o.Root, "THIRD_PARTY_NOTICES.md"))
	if err != nil {
		return err
	}
	links := regexp.MustCompile(`go-stdlib/go([0-9.]+)`).FindAllSubmatch(notice, -1)
	if len(links) == 0 {
		return fmt.Errorf("third-party notice has no toolchain notice link")
	}
	for _, link := range links {
		if string(link[1]) != o.GoVersion {
			return fmt.Errorf("notice references Go %s; release uses %s", link[1], o.GoVersion)
		}
	}
	return validateToolchainInventory(o)
}

func validateToolchainInventory(o Options) error {
	file, err := os.Open(filepath.Join(o.Root, "THIRD_PARTY_DEPENDENCIES.csv"))
	if err != nil {
		return err
	}
	defer file.Close() //nolint:errcheck // Read-only inventory.
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return err
	}
	for _, row := range rows {
		if len(row) >= 2 && row[0] == "Go runtime and standard library" && row[1] == o.GoVersion {
			return nil
		}
	}
	return fmt.Errorf("dependency inventory does not identify Go %s", o.GoVersion)
}

func validateInstallerSources(o Options) error {
	for _, name := range []string{"install.sh", "install-agent-skill.sh"} {
		got, err := hashFile(filepath.Join(o.Out, name))
		if err != nil {
			return err
		}
		want, err := hashFile(filepath.Join(o.Root, "scripts", name))
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("published installer differs from source: %s", name)
		}
	}
	return nil
}
