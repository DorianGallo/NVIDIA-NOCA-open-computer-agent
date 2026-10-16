//go:build darwin

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"path/filepath"
	"testing"
)

func TestNewSystemStoreUsesMacOSKeychain(t *testing.T) {
	store := NewSystemStore(filepath.Join(t.TempDir(), "vms.yaml"))
	if _, ok := store.credentials.(*macOSKeychainCredentialStore); !ok {
		t.Fatalf("NewSystemStore() credentials = %T, want macOS Keychain store", store.credentials)
	}
}
