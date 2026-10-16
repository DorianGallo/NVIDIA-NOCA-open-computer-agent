// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
)

type credentialStore interface {
	Load(vmIDs []string) (credentialFile, bool, error)
	Stage(credentials map[string]vmCredentials) error
	Prune(credentials map[string]vmCredentials, previousVMIDs []string) error
}

type fileCredentialStore struct {
	path string
}

func newFileCredentialStore(path string) *fileCredentialStore {
	return &fileCredentialStore{path: path}
}

func (s *fileCredentialStore) Load(_ []string) (credentialFile, bool, error) {
	file, _, err := readCredentialFile(s.path)
	return file, false, err
}

func (s *fileCredentialStore) Stage(credentials map[string]vmCredentials) error {
	current, _, err := readCredentialFile(s.path)
	if err != nil {
		return err
	}
	staged := maps.Clone(current.VMs)
	for id, credential := range credentials {
		staged[id] = credential
	}
	return writeCredentialFile(s.path, staged)
}

func (s *fileCredentialStore) Prune(credentials map[string]vmCredentials, _ []string) error {
	return writeCredentialFile(s.path, credentials)
}

func readCredentialFile(path string) (credentialFile, bool, error) {
	if err := os.Chmod(path, 0o600); os.IsNotExist(err) {
		return credentialFile{VMs: make(map[string]vmCredentials)}, false, nil
	} else if err != nil {
		return credentialFile{}, false, fmt.Errorf("restrict vm credentials permissions: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return credentialFile{}, true, fmt.Errorf("read vm credentials: %w", err)
	}

	var file credentialFile
	if err := json.Unmarshal(data, &file); err != nil {
		return credentialFile{}, true, fmt.Errorf("decode vm credentials: %w", err)
	}
	if file.VMs == nil {
		file.VMs = make(map[string]vmCredentials)
	}
	return file, true, nil
}

func writeCredentialFile(path string, credentials map[string]vmCredentials) error {
	file := credentialFile{VMs: credentials}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode vm credentials: %w", err)
	}
	data = append(data, '\n')
	return writeAtomicPrivateFile(path, data, "vm credentials")
}
