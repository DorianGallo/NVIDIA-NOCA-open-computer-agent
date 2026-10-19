// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package releasecheck

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBinaryRejectsMislabeledArchitecture(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("release binaries target Linux and macOS")
	}
	if !contains([]string{"amd64", "arm64"}, runtime.GOARCH) {
		t.Skip("release binaries target amd64 and arm64")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateBinary(binary, runtime.GOOS+"/"+runtime.GOARCH); err != nil {
		t.Fatal(err)
	}
	otherArch := "amd64"
	if runtime.GOARCH == otherArch {
		otherArch = "arm64"
	}
	if err := validateBinary(binary, runtime.GOOS+"/"+otherArch); err == nil {
		t.Fatal("accepted a binary labeled with the wrong architecture")
	}
}

func TestArchiveRejectsUnsafeEntries(t *testing.T) {
	cases := map[string][]tar.Header{
		"traversal":  {{Name: "../nemocua", Typeflag: tar.TypeReg}},
		"absolute":   {{Name: "/nemocua", Typeflag: tar.TypeReg}},
		"backslash":  {{Name: `..\nemocua`, Typeflag: tar.TypeReg}},
		"symlink":    {{Name: "nemocua", Typeflag: tar.TypeSymlink, Linkname: "/tmp/other"}},
		"hardlink":   {{Name: "nemocua", Typeflag: tar.TypeLink, Linkname: "LICENSE"}},
		"duplicate":  {{Name: "LICENSE", Typeflag: tar.TypeReg}, {Name: "./LICENSE", Typeflag: tar.TypeReg}},
		"privileged": {{Name: "nemocua", Typeflag: tar.TypeReg, Mode: 04755}},
	}
	for name, headers := range cases {
		t.Run(name, func(t *testing.T) {
			filename := fixtureArchive(t, headers)
			if _, err := scanArchive(filename, ""); err == nil {
				t.Fatal("accepted unsafe archive")
			}
		})
	}
}

func fixtureArchive(t *testing.T, headers []tar.Header) string {
	t.Helper()
	var data bytes.Buffer
	compressed := gzip.NewWriter(&data)
	archive := tar.NewWriter(compressed)
	for _, header := range headers {
		if err := archive.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "fixture.tar.gz")
	if err := os.WriteFile(filename, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return filename
}

func TestArchivePayloadMatchesExactSource(t *testing.T) {
	root := t.TempDir()
	license := filepath.Join(root, "LICENSE")
	if err := os.WriteFile(license, []byte("required notice"), 0644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"LICENSE": license}
	archive := filepath.Join(root, "payload.tar.gz")
	if err := writeArchive(archive, files, "2026-10-15T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	members, err := scanArchive(archive, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := comparePayload(members, files); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(license, []byte("changed notice"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := comparePayload(members, files); err == nil {
		t.Fatal("accepted changed source notice")
	}
	delete(members, "LICENSE")
	if err := comparePayload(members, files); err == nil {
		t.Fatal("accepted missing notice")
	}
}

func TestManifestRejectsAmbiguousAndUnsafeNames(t *testing.T) {
	line := strings.Repeat("a", 64) + "  install.sh\n"
	for name, input := range map[string]string{
		"duplicate": line + line,
		"traversal": strings.ReplaceAll(line, "install.sh", "../install.sh"),
		"malformed": "not a checksum\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseManifest([]byte(input)); err == nil {
				t.Fatal("accepted invalid manifest")
			}
		})
	}
}

func TestManifestChecksEveryAssetAndRejectsTampering(t *testing.T) {
	o := Options{Out: t.TempDir(), Tag: "v1.2.3"}
	var manifest strings.Builder
	for _, name := range Assets(o) {
		file := filepath.Join(o.Out, name)
		if err := os.WriteFile(file, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		digest, err := hashFile(file)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&manifest, "%s  %s\n", digest, name)
	}
	if err := os.WriteFile(filepath.Join(o.Out, "checksums.txt"), []byte(manifest.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if assets, err := validateManifest(o); err != nil || len(assets) != 7 {
		t.Fatalf("valid manifest: assets=%v error=%v", assets, err)
	}
	stale := filepath.Join(o.Out, "nemocua_0.0.1_linux_arm64.tar.gz")
	if err := os.WriteFile(stale, []byte("old release"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := validateManifest(o); err == nil {
		t.Fatal("accepted an unlisted stale release archive")
	}
	if err := os.Remove(stale); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.Out, o.Archive("linux/arm64")), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := validateManifest(o); err == nil {
		t.Fatal("accepted tampered asset")
	}
	if err := os.Remove(filepath.Join(o.Out, "install.sh")); err != nil {
		t.Fatal(err)
	}
	if _, err := validateManifest(o); err == nil {
		t.Fatal("accepted missing asset")
	}
}

func TestToolchainNoticeMustMatchReleaseVersion(t *testing.T) {
	o := Options{Root: t.TempDir(), GoVersion: "1.26.9"}
	directory := filepath.Join(o.Root, "third_party", "licenses", "go-stdlib", "go1.26.9")
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"LICENSE", "PATENTS", "THIRD_PARTY_NOTICES"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("notice"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(o.Root, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("THIRD_PARTY_NOTICES.md", "go-stdlib/go1.26.9/")
	write("THIRD_PARTY_DEPENDENCIES.csv", "Go runtime and standard library,1.26.9,BSD-3-Clause\n")
	if err := validateToolchainNotices(o); err != nil {
		t.Fatal(err)
	}
	write("THIRD_PARTY_NOTICES.md", "go-stdlib/go1.26.7/")
	if err := validateToolchainNotices(o); err == nil {
		t.Fatal("accepted notices for a different toolchain")
	}
	write("THIRD_PARTY_NOTICES.md", "go-stdlib/go1.26.9/")
	write("THIRD_PARTY_DEPENDENCIES.csv", "Go runtime and standard library,1.26.7,BSD-3-Clause\n")
	if err := validateToolchainNotices(o); err == nil {
		t.Fatal("accepted inventory for a different toolchain")
	}
}

func TestCandidateRejectsNonCLIAndMalformedTags(t *testing.T) {
	o := Options{Commit: strings.Repeat("a", 40), Date: "2026-10-15T00:00:00Z"}
	for _, tag := range []string{"v1.2.3", "v1.2.3-dev-v0"} {
		o.Tag = tag
		if err := o.Check(); err != nil {
			t.Fatal(err)
		}
	}
	for _, tag := range []string{"services-v1.2.3", "1.2.3", "v1.2.3-rc1", "v1.2.3-dev-v", "v1.2.3;id"} {
		o.Tag = tag
		if err := o.Check(); err == nil {
			t.Fatalf("accepted tag %q", tag)
		}
	}
}
