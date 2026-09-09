// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package tui

import (
	"regexp"
	"testing"
)

func TestSandboxNameIsRFC1123Friendly(t *testing.T) {
	generator := NewNameGeneratorWithSeed(7)

	name := generator.SandboxName()
	matched, err := regexp.MatchString(`^[a-z0-9]([-a-z0-9]*[a-z0-9])$`, name)
	if err != nil {
		t.Fatalf("MatchString() error = %v", err)
	}
	if !matched {
		t.Fatalf("name = %q, want RFC1123-friendly name", name)
	}
	if len(name) > 19 {
		t.Fatalf("name = %q has length %d, want OpenShell maximum 19", name, len(name))
	}
}

func TestSandboxNameIsDeterministicForSeed(t *testing.T) {
	generator := NewNameGeneratorWithSeed(7)

	if got := generator.SandboxName(); got != "kine-beam-3d02d195" {
		t.Fatalf("SandboxName() = %q", got)
	}
}
