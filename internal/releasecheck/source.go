// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package releasecheck

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// SourceFingerprint identifies the Git-visible checkout, including local source edits.
// Ignored files are excluded; release payload trees use tracked files only.
func SourceFingerprint(root string) (string, bool, error) {
	status, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
	if err != nil {
		return "", false, err
	}
	names, err := sourceFiles(root, "--cached", "--others", "--exclude-standard")
	if err != nil {
		return "", false, err
	}
	digest := sha256.New()
	for _, name := range names {
		if err := hashSourceFile(digest, root, name); err != nil {
			return "", false, err
		}
	}
	return fmt.Sprintf("%x", digest.Sum(nil)), len(status) != 0, nil
}

func sourceFiles(root string, args ...string) ([]string, error) {
	command := exec.Command("git", append([]string{"-C", root, "ls-files", "-z"}, args...)...)
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("list release source files: %w", err)
	}
	names := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00")
	if len(output) == 0 {
		return nil, nil
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func hashSourceFile(digest io.Writer, root, name string) error {
	file, err := os.Open(filepath.Join(root, filepath.FromSlash(name)))
	if os.IsNotExist(err) {
		_, err = fmt.Fprintf(digest, "%s\x00deleted\x00", name)
		return err
	}
	if err != nil {
		return err
	}
	defer file.Close() //nolint:errcheck // Read-only source snapshot.
	content := sha256.New()
	if _, err := io.Copy(content, file); err != nil {
		return err
	}
	_, err = fmt.Fprintf(digest, "%s\x00%x\x00", name, content.Sum(nil))
	return err
}
