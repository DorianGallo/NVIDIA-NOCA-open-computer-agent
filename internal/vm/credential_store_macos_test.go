// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type fakeKeychainClient struct {
	credentials map[string]vmCredentials
	setErr      error
	getErr      error
	deleteErr   error
	corruptSet  bool
	setIDs      []string
	deletedIDs  []string
}

func newFakeKeychainClient() *fakeKeychainClient {
	return &fakeKeychainClient{credentials: make(map[string]vmCredentials)}
}

func (f *fakeKeychainClient) Get(vmID string) (vmCredentials, error) {
	if f.getErr != nil {
		return vmCredentials{}, f.getErr
	}
	credentials, ok := f.credentials[vmID]
	if !ok {
		return vmCredentials{}, errKeychainCredentialNotFound
	}
	return credentials, nil
}

func (f *fakeKeychainClient) Set(vmID string, credentials vmCredentials) error {
	if f.setErr != nil {
		return f.setErr
	}
	stored := credentials
	if f.corruptSet {
		stored.SSHPassword += "-corrupt"
	}
	f.credentials[vmID] = stored
	f.setIDs = append(f.setIDs, vmID)
	return nil
}

func (f *fakeKeychainClient) Delete(vmID string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.credentials, vmID)
	f.deletedIDs = append(f.deletedIDs, vmID)
	return nil
}

func TestMacOSKeychainClientRoundTripEncoding(t *testing.T) {
	want := vmCredentials{
		SSHPassword:      "ssh-secret with spaces",
		DesktopPassword:  "vnc-secret",
		ServiceAuthToken: "service-secret",
	}
	var stored string
	var setArgs []string
	client := &macOSKeychainClient{run: func(args []string, input string) ([]byte, error) {
		switch args[0] {
		case "-i":
			setArgs = slices.Clone(args)
			fields := strings.Fields(input)
			if len(fields) != 8 || fields[0] != "add-generic-password" || fields[1] != "-U" || fields[2] != "-s" || fields[4] != "-a" || fields[6] != "-w" {
				t.Fatalf("interactive security command = %q", input)
			}
			stored = fields[7]
			return nil, nil
		case "find-generic-password":
			return []byte(stored + "\n"), nil
		default:
			t.Fatalf("unexpected security args: %q", args)
			return nil, nil
		}
	}}

	vmID := "vm-id with shell;characters\n"
	if err := client.Set(vmID, want); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	if strings.Contains(strings.Join(setArgs, " "), "secret") || strings.Contains(strings.Join(setArgs, " "), vmID) {
		t.Fatalf("Set() process arguments contain sensitive or untrusted data: %q", setArgs)
	}
	if strings.Contains(stored, "ssh-secret") || !strings.HasPrefix(stored, macOSKeychainDataPrefix) {
		t.Fatalf("stored Keychain payload is not encoded: %q", stored)
	}

	got, err := client.Get(vmID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != want {
		t.Fatalf("Get() = %#v, want %#v", got, want)
	}
}

func TestMacOSKeychainClientRejectsUnknownDataFormat(t *testing.T) {
	client := &macOSKeychainClient{run: func(_ []string, _ string) ([]byte, error) {
		return []byte("unknown-data\n"), nil
	}}
	if _, err := client.Get("vm-alpha"); err == nil || !strings.Contains(err.Error(), "unsupported data format") {
		t.Fatalf("Get() error = %v, want unsupported data format", err)
	}
}

func TestMacOSKeychainClientReportsMissingItem(t *testing.T) {
	client := &macOSKeychainClient{run: func(_ []string, _ string) ([]byte, error) {
		return []byte("security: item could not be found in the keychain"), errors.New("exit status 44")
	}}
	if _, err := client.Get("vm-alpha"); !errors.Is(err, errKeychainCredentialNotFound) {
		t.Fatalf("Get() error = %v, want errKeychainCredentialNotFound", err)
	}
	if err := client.Delete("vm-alpha"); err != nil {
		t.Fatalf("Delete() missing item error = %v", err)
	}
}

func TestMacOSKeychainStoreMigratesPlaintextCredentials(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "credentials.json")
	legacyCredentials := vmCredentials{SSHPassword: "legacy-ssh", DesktopPassword: "legacy-vnc", ServiceAuthToken: "legacy-token"}
	data, err := json.Marshal(credentialFile{VMs: map[string]vmCredentials{"vm-alpha": legacyCredentials}})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if err := os.WriteFile(legacyPath, data, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	keychain := newFakeKeychainClient()
	keychainCredentials := vmCredentials{SSHPassword: "keychain-ssh", ServiceAuthToken: "keychain-token"}
	keychain.credentials["vm-beta"] = keychainCredentials
	keychain.credentials["vm-removed"] = vmCredentials{SSHPassword: "removed"}
	store := newMacOSKeychainCredentialStore(legacyPath, keychain)

	loaded, migration, err := store.Load([]string{"vm-alpha", "vm-beta"})
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !migration {
		t.Fatal("Load() migration = false, want true")
	}
	if loaded.VMs["vm-alpha"] != legacyCredentials {
		t.Fatalf("vm-alpha credentials = %#v, want plaintext fallback", loaded.VMs["vm-alpha"])
	}
	if loaded.VMs["vm-beta"] != keychainCredentials {
		t.Fatalf("vm-beta credentials = %#v, want Keychain value", loaded.VMs["vm-beta"])
	}

	if err := store.Stage(loaded.VMs); err != nil {
		t.Fatalf("Stage() error = %v", err)
	}
	if err := store.Prune(loaded.VMs, []string{"vm-alpha", "vm-beta", "vm-removed"}); err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("plaintext credential file still exists: %v", err)
	}
	if !slices.Equal(keychain.setIDs, []string{"vm-alpha", "vm-beta"}) {
		t.Fatalf("Set IDs = %q, want sorted active IDs", keychain.setIDs)
	}
	if !slices.Equal(keychain.deletedIDs, []string{"vm-removed"}) {
		t.Fatalf("deleted IDs = %q, want removed VM", keychain.deletedIDs)
	}
}

func TestStoreMigratesPlaintextCredentialsToMacOSKeychain(t *testing.T) {
	dir := t.TempDir()
	registryPath := filepath.Join(dir, "vms.yaml")
	registry := `vms:
  - id: vm-alpha
    kind: multipass
    display_name: vm-alpha
    address: 192.168.64.8
    port: 22
    username: ubuntu
`
	if err := os.WriteFile(registryPath, []byte(registry), 0o600); err != nil {
		t.Fatalf("WriteFile(vms.yaml) error = %v", err)
	}
	legacyPath := filepath.Join(dir, "credentials.json")
	want := vmCredentials{SSHPassword: "ssh-secret", DesktopPassword: "vnc-secret", ServiceAuthToken: "service-token"}
	data, err := json.Marshal(credentialFile{VMs: map[string]vmCredentials{"vm-alpha": want}})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if err := os.WriteFile(legacyPath, data, 0o600); err != nil {
		t.Fatalf("WriteFile(credentials.json) error = %v", err)
	}

	keychain := newFakeKeychainClient()
	store := &Store{
		path:        registryPath,
		credentials: newMacOSKeychainCredentialStore(legacyPath, keychain),
	}
	records, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(records) != 1 || credentialsFromRecord(records[0]) != want {
		t.Fatalf("Load() credentials = %#v, want %#v", records, want)
	}
	if keychain.credentials["vm-alpha"] != want {
		t.Fatalf("Keychain credentials = %#v, want %#v", keychain.credentials["vm-alpha"], want)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("plaintext credentials still exist after migration: %v", err)
	}

	registryData, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(vms.yaml) error = %v", err)
	}
	for _, secret := range []string{want.SSHPassword, want.DesktopPassword, want.ServiceAuthToken} {
		if strings.Contains(string(registryData), secret) {
			t.Fatalf("vms.yaml contains credential %q after migration", secret)
		}
	}

	loaded, err := store.Get("vm-alpha")
	if err != nil {
		t.Fatalf("Get() after migration error = %v", err)
	}
	if credentialsFromRecord(loaded) != want {
		t.Fatalf("Get() credentials = %#v, want %#v", credentialsFromRecord(loaded), want)
	}
}

func TestMacOSKeychainStorePreservesPlaintextOnMigrationFailure(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "credentials.json")
	if err := os.WriteFile(legacyPath, []byte("{\"vms\":{}}\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	keychain := newFakeKeychainClient()
	keychain.setErr = errors.New("keychain is locked")
	store := newMacOSKeychainCredentialStore(legacyPath, keychain)
	credentials := map[string]vmCredentials{"vm-alpha": {SSHPassword: "secret"}}
	if err := store.Stage(credentials); err == nil {
		t.Fatal("Stage() error = nil, want locked Keychain error")
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("plaintext credential file was not preserved: %v", err)
	}
}

func TestMacOSKeychainStoreVerifiesBeforePlaintextRemoval(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "credentials.json")
	if err := os.WriteFile(legacyPath, []byte("{\"vms\":{}}\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	keychain := newFakeKeychainClient()
	keychain.corruptSet = true
	store := newMacOSKeychainCredentialStore(legacyPath, keychain)
	credentials := map[string]vmCredentials{"vm-alpha": {SSHPassword: "secret"}}
	if err := store.Stage(credentials); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("Stage() error = %v, want verification failure", err)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("plaintext credential file was not preserved: %v", err)
	}
}

func TestMacOSKeychainAccountIsSafeForInteractiveCommand(t *testing.T) {
	account := macOSKeychainAccount("vm id; $(unsafe)\n")
	if !strings.HasPrefix(account, "vm:") {
		t.Fatalf("account = %q, want vm prefix", account)
	}
	encoded := strings.TrimPrefix(account, "vm:")
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("DecodeString() error = %v", err)
	}
	if string(decoded) != "vm id; $(unsafe)\n" {
		t.Fatalf("decoded account = %q", decoded)
	}
	if strings.ContainsAny(account, " ;$()\n\t") {
		t.Fatalf("account contains interactive command metacharacters: %q", account)
	}
}
