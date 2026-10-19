// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package releasecheck

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const provenanceName = "BUILD_PROVENANCE.json"

type buildProvenance struct {
	SchemaVersion int    `json:"schema_version"`
	SourceCommit  string `json:"source_commit"`
	SourceSHA256  string `json:"source_sha256"`
	Target        string `json:"target"`
	Tag           string `json:"tag"`
	BuildDate     string `json:"build_date"`
	GoVersion     string `json:"go_version"`
	BinarySHA256  string `json:"binary_sha256"`
}

func provenanceContent(o Options, target, fingerprint, binaryHash string) ([]byte, error) {
	content, err := json.MarshalIndent(buildProvenance{
		SchemaVersion: 1, SourceCommit: o.Commit, SourceSHA256: fingerprint,
		Target: target, Tag: o.Tag, BuildDate: o.Date, GoVersion: o.GoVersion, BinarySHA256: binaryHash,
	}, "", "  ")
	return append(content, '\n'), err
}

func addBuildProvenance(o Options, target, stage, fingerprint string, files map[string]string) error {
	binaryHash, err := hashFile(files["nemocua"])
	if err != nil {
		return err
	}
	content, err := provenanceContent(o, target, fingerprint, binaryHash)
	if err != nil {
		return err
	}
	filename := filepath.Join(stage, provenanceName)
	if err := os.WriteFile(filename, content, 0644); err != nil {
		return err
	}
	files[provenanceName] = filename
	return nil
}

func validateBuildProvenance(o Options, target, fingerprint string, members map[string]member) error {
	content, err := provenanceContent(o, target, fingerprint, members["nemocua"].digest)
	if err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(content))
	if members[provenanceName].digest != digest {
		return fmt.Errorf("build provenance does not match current source, metadata, or binary; rebuild %s", target)
	}
	delete(members, provenanceName)
	return nil
}
