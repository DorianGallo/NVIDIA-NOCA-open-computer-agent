// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package releasecheck

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveProvenanceRejectsStaleSourceAndChangedBinary(t *testing.T) {
	root := fixtureSource(t)
	o := Options{Root: root, Out: filepath.Join(root, "dist"), Tag: "v1.2.3", Commit: strings.Repeat("a", 40), Date: "2026-10-15T00:00:00Z", GoVersion: "1.26.9"}
	if err := os.MkdirAll(o.Out, 0755); err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	writeSource(t, stage, "nemocua", "original binary")
	fingerprint := fingerprintSource(t, root)
	if err := packageCLI(o, "linux/amd64", stage, fingerprint); err != nil {
		t.Fatal(err)
	}
	members, err := scanArchive(filepath.Join(o.Out, o.Archive("linux/amd64")), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateBuildProvenance(o, "linux/amd64", fingerprint, maps.Clone(members)); err != nil {
		t.Fatalf("valid build receipt: %v", err)
	}
	writeSource(t, root, "cmd/version.go", "changed source\n")
	current := fingerprintSource(t, root)
	if err := validateCLI(o, "linux/amd64", current); err == nil || !strings.Contains(err.Error(), "build provenance") {
		t.Fatalf("stale binary qualification: %v", err)
	}
	if err := packageCLI(o, "linux/amd64", stage, fingerprint); err == nil || !strings.Contains(err.Error(), "source changed during build") {
		t.Fatalf("source drift during build: %v", err)
	}
	// Recompute the archive after replacing the binary, retaining its original build receipt.
	writeSource(t, stage, "nemocua", "replacement binary")
	files := map[string]string{"nemocua": filepath.Join(stage, "nemocua"), provenanceName: filepath.Join(stage, provenanceName)}
	archive := filepath.Join(stage, "repacked.tar.gz")
	if err := writeArchive(archive, files, o.Date); err != nil {
		t.Fatal(err)
	}
	repacked, err := scanArchive(archive, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateBuildProvenance(o, "linux/amd64", fingerprint, repacked); err == nil {
		t.Fatal("accepted a replacement binary with an old build receipt")
	}
}

func TestArchiveProvenanceRequiresMatchingMetadataAndReceipt(t *testing.T) {
	root := fixtureSource(t)
	o := Options{Root: root, Tag: "v1.2.3", Commit: strings.Repeat("a", 40), Date: "2026-10-15T00:00:00Z", GoVersion: "1.26.9"}
	stage := t.TempDir()
	writeSource(t, stage, "nemocua", "binary")
	files := map[string]string{"nemocua": filepath.Join(stage, "nemocua")}
	fingerprint := fingerprintSource(t, root)
	if err := addBuildProvenance(o, "linux/amd64", stage, fingerprint, files); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(stage, "receipt.tar.gz")
	if err := writeArchive(archive, files, o.Date); err != nil {
		t.Fatal(err)
	}
	members, err := scanArchive(archive, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Options){
		"tag":       func(o *Options) { o.Tag = "v1.2.4" },
		"commit":    func(o *Options) { o.Commit = strings.Repeat("b", 40) },
		"date":      func(o *Options) { o.Date = "2026-10-16T00:00:00Z" },
		"toolchain": func(o *Options) { o.GoVersion = "1.26.8" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := o
			change(&changed)
			if err := validateBuildProvenance(changed, "linux/amd64", fingerprint, maps.Clone(members)); err == nil {
				t.Fatal("accepted mismatched candidate metadata")
			}
		})
	}
	if err := validateBuildProvenance(o, "linux/arm64", fingerprint, maps.Clone(members)); err == nil {
		t.Fatal("accepted a receipt for a different target")
	}
	delete(members, provenanceName)
	if err := validateBuildProvenance(o, "linux/amd64", fingerprint, members); err == nil {
		t.Fatal("accepted a missing build receipt")
	}
}
