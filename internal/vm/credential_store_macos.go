// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const (
	macOSKeychainService    = "com.nvidia.NemoCUA.vm-credentials.v1"
	macOSKeychainDataPrefix = "nemocua-vm-credentials-v1:"
	macOSKeychainMaxCommand = 4096
)

var errKeychainCredentialNotFound = errors.New("macOS Keychain credential not found")

type keychainClient interface {
	Get(vmID string) (vmCredentials, error)
	Set(vmID string, credentials vmCredentials) error
	Delete(vmID string) error
}

type securityCommandRunner func(args []string, input string) ([]byte, error)

type macOSKeychainClient struct {
	run securityCommandRunner
}

type macOSKeychainCredentialStore struct {
	legacyPath string
	keychain   keychainClient
}

func newMacOSKeychainCredentialStore(legacyPath string, keychain keychainClient) *macOSKeychainCredentialStore {
	return &macOSKeychainCredentialStore{legacyPath: legacyPath, keychain: keychain}
}

func (c *macOSKeychainClient) Get(vmID string) (vmCredentials, error) {
	output, err := c.run([]string{
		"find-generic-password",
		"-s", macOSKeychainService,
		"-a", macOSKeychainAccount(vmID),
		"-w",
	}, "")
	if err != nil {
		if keychainItemNotFound(output, err) {
			return vmCredentials{}, errKeychainCredentialNotFound
		}
		return vmCredentials{}, fmt.Errorf("read VM credentials from macOS Keychain: %w", err)
	}

	encoded := strings.TrimSpace(string(output))
	if !strings.HasPrefix(encoded, macOSKeychainDataPrefix) {
		return vmCredentials{}, errors.New("decode VM credentials from macOS Keychain: unsupported data format")
	}
	payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, macOSKeychainDataPrefix))
	if err != nil {
		return vmCredentials{}, fmt.Errorf("decode VM credentials from macOS Keychain: %w", err)
	}
	var credentials vmCredentials
	if err := json.Unmarshal(payload, &credentials); err != nil {
		return vmCredentials{}, fmt.Errorf("decode VM credentials from macOS Keychain: %w", err)
	}
	return credentials, nil
}

func (c *macOSKeychainClient) Set(vmID string, credentials vmCredentials) error {
	payload, err := json.Marshal(credentials)
	if err != nil {
		return fmt.Errorf("encode VM credentials for macOS Keychain: %w", err)
	}
	encoded := macOSKeychainDataPrefix + base64.StdEncoding.EncodeToString(payload)
	interactiveCommand := fmt.Sprintf(
		"add-generic-password -U -s %s -a %s -w %s\n",
		macOSKeychainService,
		macOSKeychainAccount(vmID),
		encoded,
	)
	if len(interactiveCommand) > macOSKeychainMaxCommand {
		return fmt.Errorf("store VM credentials in macOS Keychain: encoded credential is too large")
	}
	if _, err := c.run([]string{"-i"}, interactiveCommand); err != nil {
		return fmt.Errorf("store VM credentials in macOS Keychain: %w", err)
	}
	return nil
}

func (c *macOSKeychainClient) Delete(vmID string) error {
	output, err := c.run([]string{
		"delete-generic-password",
		"-s", macOSKeychainService,
		"-a", macOSKeychainAccount(vmID),
	}, "")
	if err == nil || keychainItemNotFound(output, err) {
		return nil
	}
	return fmt.Errorf("delete VM credentials from macOS Keychain: %w", err)
}

func macOSKeychainAccount(vmID string) string {
	return "vm:" + base64.RawURLEncoding.EncodeToString([]byte(vmID))
}

func keychainItemNotFound(output []byte, err error) bool {
	var exitError *exec.ExitError
	if errors.As(err, &exitError) && exitError.ExitCode() == 44 {
		return true
	}
	return strings.Contains(strings.ToLower(string(output)), "could not be found")
}

func (s *macOSKeychainCredentialStore) Load(vmIDs []string) (credentialFile, bool, error) {
	legacy, legacyExists, err := readCredentialFile(s.legacyPath)
	if err != nil {
		return credentialFile{}, false, err
	}

	credentials := make(map[string]vmCredentials)
	for _, id := range vmIDs {
		stored, err := s.keychain.Get(id)
		switch {
		case err == nil:
			credentials[id] = stored
		case errors.Is(err, errKeychainCredentialNotFound):
			if legacyCredential, ok := legacy.VMs[id]; ok {
				credentials[id] = legacyCredential
			}
		default:
			return credentialFile{}, legacyExists, err
		}
	}
	return credentialFile{VMs: credentials}, legacyExists, nil
}

func (s *macOSKeychainCredentialStore) Stage(credentials map[string]vmCredentials) error {
	ids := sortedCredentialIDs(credentials)
	for _, id := range ids {
		if err := s.keychain.Set(id, credentials[id]); err != nil {
			return err
		}
	}
	for _, id := range ids {
		stored, err := s.keychain.Get(id)
		if err != nil {
			return fmt.Errorf("verify VM credentials in macOS Keychain: %w", err)
		}
		if stored != credentials[id] {
			return errors.New("verify VM credentials in macOS Keychain: stored credential does not match")
		}
	}
	return nil
}

func (s *macOSKeychainCredentialStore) Prune(credentials map[string]vmCredentials, previousVMIDs []string) error {
	for _, id := range previousVMIDs {
		if _, active := credentials[id]; active {
			continue
		}
		if err := s.keychain.Delete(id); err != nil {
			return err
		}
	}
	if err := os.Remove(s.legacyPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove migrated plaintext VM credentials: %w", err)
	}
	return nil
}

func sortedCredentialIDs(credentials map[string]vmCredentials) []string {
	ids := make([]string, 0, len(credentials))
	for id := range credentials {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
