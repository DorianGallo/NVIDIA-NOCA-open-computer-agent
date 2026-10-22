// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package mcphost

import (
	"errors"
	"strings"
)

// Keep a bounded startup diagnostic, but never expose SSH or remote stderr.
// Only exact listener error codes can select a fixed operator-facing message.
type relayDiagnostic struct {
	buffer []byte
}

func (d *relayDiagnostic) Write(p []byte) (int, error) {
	n := len(p)
	if remaining := 8192 - len(d.buffer); remaining > 0 {
		d.buffer = append(d.buffer, p[:min(remaining, len(p))]...)
	}
	return n, nil
}

func (d *relayDiagnostic) failure(err error) error {
	var failureCode *Error
	if !errors.As(err, &failureCode) || failureCode.Code != "mcp_relay_unavailable" {
		return err
	}
	for _, line := range strings.Split(string(d.buffer), "\n") {
		if line == "mcp_relay_unavailable: PermissionError" {
			return failure("relay_listener_permission_denied")
		}
	}
	return err
}
