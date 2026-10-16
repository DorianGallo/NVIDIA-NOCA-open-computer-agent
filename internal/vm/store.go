// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gofrs/flock"
	"go.yaml.in/yaml/v3"
)

type registryFile struct {
	VMs []Record `yaml:"vms"`
}

type credentialFile struct {
	VMs map[string]vmCredentials `json:"vms"`
}

type vmCredentials struct {
	SSHPassword      string `json:"ssh_password"`
	DesktopPassword  string `json:"desktop_password"`
	ServiceAuthToken string `json:"service_auth_token"`
}

type Store struct {
	path        string
	credentials credentialStore
}

var (
	lockAcquireTimeout = 2 * time.Second
	lockPollInterval   = 10 * time.Millisecond
	registryGates      sync.Map
)

type pathGate struct {
	ch chan struct{}
}

func newPathGate() *pathGate {
	ch := make(chan struct{}, 1)
	ch <- struct{}{}
	return &pathGate{ch: ch}
}

func (g *pathGate) acquire(ctx context.Context) error {
	select {
	case <-g.ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *pathGate) release() {
	select {
	case g.ch <- struct{}{}:
	default:
	}
}

func NewStore(path string) *Store {
	credentialsPath := filepath.Join(filepath.Dir(path), "credentials.json")
	return &Store{
		path:        path,
		credentials: newFileCredentialStore(credentialsPath),
	}
}

// NewSystemStore uses the native credential store when the host platform
// provides one. Other platforms use the private credential file.
func NewSystemStore(path string) *Store {
	credentialsPath := filepath.Join(filepath.Dir(path), "credentials.json")
	return &Store{
		path:        path,
		credentials: newSystemCredentialStore(credentialsPath),
	}
}

func (s *Store) Load() ([]Record, error) {
	var records []Record
	err := s.withLock(func() error {
		loaded, legacyCredentials, err := s.loadLocked()
		if err != nil {
			return err
		}
		if legacyCredentials {
			if err := s.saveLocked(loaded, recordIDs(loaded)); err != nil {
				return fmt.Errorf("migrate vm credentials: %w", err)
			}
		}
		records = loaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	return records, nil
}

func (s *Store) Save(records []Record) error {
	return s.withLock(func() error {
		previousVMIDs, err := s.storedVMIDsLocked()
		if err != nil {
			return err
		}
		return s.saveLocked(records, previousVMIDs)
	})
}

func (s *Store) saveLocked(records []Record, previousVMIDs []string) error {
	dir := filepath.Dir(s.path)
	if err := ensurePrivateDirectory(dir); err != nil {
		return fmt.Errorf("create vm registry directory: %w", err)
	}

	currentCredentials, _, err := s.credentials.Load(previousVMIDs)
	if err != nil {
		return err
	}
	stagedCredentials := maps.Clone(currentCredentials.VMs)
	for _, record := range records {
		credentials := credentialsFromRecord(record)
		if credentials.empty() {
			continue
		}
		if record.ID == "" {
			return fmt.Errorf("store vm credentials: vm ID is required")
		}
		stagedCredentials[record.ID] = credentials
	}
	if err := s.credentials.Stage(stagedCredentials); err != nil {
		return err
	}

	metadataRecords := make([]Record, len(records))
	for i, record := range records {
		metadataRecords[i] = record
		clearRecordCredentials(&metadataRecords[i])
	}
	data, err := yaml.Marshal(registryFile{VMs: metadataRecords})
	if err != nil {
		return fmt.Errorf("encode vm registry: %w", err)
	}
	if err := writeAtomicPrivateFile(s.path, data, "vm registry"); err != nil {
		return err
	}

	activeCredentials := make(map[string]vmCredentials)
	for _, record := range records {
		credentials := credentialsFromRecord(record)
		if !credentials.empty() {
			activeCredentials[record.ID] = credentials
		}
	}
	if err := s.credentials.Prune(activeCredentials, previousVMIDs); err != nil {
		return fmt.Errorf("prune removed vm credentials: %w", err)
	}
	return nil
}

func (s *Store) loadLocked() ([]Record, bool, error) {
	if err := os.Chmod(s.path, 0o600); os.IsNotExist(err) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, fmt.Errorf("restrict vm registry permissions: %w", err)
	}

	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, false, fmt.Errorf("read vm registry: %w", err)
	}

	var file registryFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, false, fmt.Errorf("decode vm registry: %w", err)
	}
	credentials, credentialMigration, err := s.credentials.Load(recordIDs(file.VMs))
	if err != nil {
		return nil, false, err
	}

	legacyCredentials := credentialMigration
	for i := range file.VMs {
		legacy := credentialsFromRecord(file.VMs[i])
		if !legacy.empty() {
			legacyCredentials = true
		}
		if stored, ok := credentials.VMs[file.VMs[i].ID]; ok {
			applyRecordCredentials(&file.VMs[i], stored)
		}
	}
	return file.VMs, legacyCredentials, nil
}

func (s *Store) storedVMIDsLocked() ([]string, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read vm registry: %w", err)
	}
	var file registryFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode vm registry: %w", err)
	}
	return recordIDs(file.VMs), nil
}

func recordIDs(records []Record) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		if record.ID != "" {
			ids = append(ids, record.ID)
		}
	}
	return ids
}

func credentialsFromRecord(record Record) vmCredentials {
	return vmCredentials{
		SSHPassword:      record.Password,
		DesktopPassword:  record.DesktopPassword,
		ServiceAuthToken: record.ServiceAuthToken,
	}
}

func applyRecordCredentials(record *Record, credentials vmCredentials) {
	record.Password = credentials.SSHPassword
	record.DesktopPassword = credentials.DesktopPassword
	record.ServiceAuthToken = credentials.ServiceAuthToken
}

func clearRecordCredentials(record *Record) {
	applyRecordCredentials(record, vmCredentials{})
}

func (c vmCredentials) empty() bool {
	return c.SSHPassword == "" && c.DesktopPassword == "" && c.ServiceAuthToken == ""
}

func writeAtomicPrivateFile(path string, data []byte, label string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", label, err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("restrict temp %s permissions: %w", label, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp %s: %w", label, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp %s: %w", label, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp %s: %w", label, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", label, err)
	}
	return nil
}

func ensurePrivateDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

func (s *Store) List() ([]Record, error) {
	return s.Load()
}

func (s *Store) Get(id string) (Record, error) {
	records, err := s.Load()
	if err != nil {
		return Record{}, err
	}
	for _, record := range records {
		if record.ID == id {
			return record, nil
		}
	}
	var matched *Record
	for i := range records {
		if records[i].DisplayName != id {
			continue
		}
		if matched != nil {
			return Record{}, errVMAmbiguousDisplayName(id)
		}
		matched = &records[i]
	}
	if matched != nil {
		return *matched, nil
	}
	return Record{}, errVMNotFound(id)
}

func (s *Store) EnsureNameAvailable(displayName, excludeID string) error {
	return s.withLock(func() error {
		records, legacyCredentials, err := s.loadLocked()
		if err != nil {
			return err
		}
		if legacyCredentials {
			if err := s.saveLocked(records, recordIDs(records)); err != nil {
				return fmt.Errorf("migrate vm credentials: %w", err)
			}
		}
		for _, record := range records {
			if record.DisplayName == displayName && record.ID != excludeID {
				return fmt.Errorf("vm name %q already exists", displayName)
			}
		}
		return nil
	})
}

func (s *Store) Upsert(record Record) error {
	return s.withLock(func() error {
		records, _, err := s.loadLocked()
		if err != nil {
			return err
		}
		previousVMIDs := recordIDs(records)
		for _, existing := range records {
			if existing.DisplayName == record.DisplayName && existing.ID != record.ID {
				return fmt.Errorf("vm name %q already exists", record.DisplayName)
			}
		}

		replaced := false
		for i := range records {
			if records[i].ID == record.ID {
				records[i] = record
				replaced = true
				break
			}
		}
		if !replaced {
			records = append(records, record)
		}

		return s.saveLocked(records, previousVMIDs)
	})
}

func (s *Store) Delete(id string) error {
	return s.withLock(func() error {
		records, _, err := s.loadLocked()
		if err != nil {
			return err
		}
		matchIndex, err := vmDeleteIndex(records, id)
		if err != nil {
			return err
		}
		previousVMIDs := recordIDs(records)
		records = append(records[:matchIndex], records[matchIndex+1:]...)
		return s.saveLocked(records, previousVMIDs)
	})
}

func vmDeleteIndex(records []Record, id string) (int, error) {
	for i := range records {
		if records[i].ID == id {
			return i, nil
		}
	}
	matchIndex := -1
	for i := range records {
		if records[i].DisplayName != id {
			continue
		}
		if matchIndex >= 0 {
			return -1, errVMAmbiguousDisplayName(id)
		}
		matchIndex = i
	}
	if matchIndex < 0 {
		return -1, errVMNotFound(id)
	}
	return matchIndex, nil
}

func errVMNotFound(id string) error {
	return fmt.Errorf("vm %q was not found in the local registry", id)
}

func errVMAmbiguousDisplayName(displayName string) error {
	return fmt.Errorf("vm name %q matches multiple records; use the explicit VM ID", displayName)
}

func (s *Store) withLock(fn func() error) error {
	if err := ensurePrivateDirectory(filepath.Dir(s.path)); err != nil {
		return fmt.Errorf("create vm registry directory: %w", err)
	}

	lockPath := filepath.Join(filepath.Dir(s.path), filepath.Base(s.path)+".lock")
	gate := registryGateForPath(lockPath)

	ctx, cancel := context.WithTimeout(context.Background(), lockAcquireTimeout)
	defer cancel()

	if err := gate.acquire(ctx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("acquire vm registry gate: timed out after %s", lockAcquireTimeout)
		}
		return fmt.Errorf("acquire vm registry gate: %w", err)
	}
	defer gate.release()

	lock := flock.New(lockPath, flock.SetPermissions(0o600))
	locked, err := lock.TryLockContext(ctx, lockPollInterval)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("acquire vm registry lock: timed out after %s", lockAcquireTimeout)
		}
		return fmt.Errorf("acquire vm registry lock: %w", err)
	}
	if !locked {
		return fmt.Errorf("acquire vm registry lock: timed out after %s", lockAcquireTimeout)
	}
	defer func() {
		_ = lock.Unlock()
	}()

	return fn()
}

func registryGateForPath(path string) *pathGate {
	canonical := filepath.Clean(path)
	if existing, ok := registryGates.Load(canonical); ok {
		return existing.(*pathGate)
	}

	gate := newPathGate()
	actual, _ := registryGates.LoadOrStore(canonical, gate)
	return actual.(*pathGate)
}
