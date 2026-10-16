//go:build !darwin

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

func newSystemCredentialStore(legacyPath string) credentialStore {
	return newFileCredentialStore(legacyPath)
}
