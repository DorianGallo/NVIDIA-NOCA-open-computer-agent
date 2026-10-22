// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"context"
	"strings"
	"testing"
)

func TestRelayListenerPermissionDiagnosticDoesNotExposeStderr(t *testing.T) {
	d := &relayDiagnostic{}
	for _, chunk := range []string{"PRIVATE SSH DIAGNOSTIC\nmcp_relay_unavailable: Perm", "issionError\nPRIVATE REMOTE DIAGNOSTIC\n"} {
		if _, err := d.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	err := d.failure(failure("relay_unavailable"))
	if errorCode(err) != "mcp_relay_listener_permission_denied" || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatalf("incorrect or unsafe diagnostic: %v", err)
	}
	if d.failure(context.Canceled) != context.Canceled {
		t.Fatal("listener stderr replaced cancellation")
	}
}

func TestRelayDiagnosticIsBoundedAndRejectsUnknownMessages(t *testing.T) {
	d := &relayDiagnostic{}
	message := strings.Repeat("PRIVATE", 4096)
	if n, err := d.Write([]byte(message)); err != nil || n != len(message) {
		t.Fatalf("stderr writer: %d, %v", n, err)
	}
	if len(d.buffer) != 8192 {
		t.Fatal("unbounded stderr capture")
	}
	original := failure("relay_unavailable")
	if d.failure(original) != original {
		t.Fatal("unknown stderr changed diagnostic")
	}
}
