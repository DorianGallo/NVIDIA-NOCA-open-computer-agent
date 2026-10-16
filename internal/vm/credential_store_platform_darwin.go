//go:build darwin

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"bytes"
	"os/exec"
	"strings"
)

const macOSKeychainExecutable = "/usr/bin/security"

func newSystemCredentialStore(legacyPath string) credentialStore {
	return newMacOSKeychainCredentialStore(legacyPath, newMacOSKeychainClient())
}

func newMacOSKeychainClient() *macOSKeychainClient {
	return &macOSKeychainClient{run: runSecurityCommand}
}

func runSecurityCommand(args []string, input string) ([]byte, error) {
	command := exec.Command(macOSKeychainExecutable, args...)
	command.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return stderr.Bytes(), err
	}
	return output, nil
}
