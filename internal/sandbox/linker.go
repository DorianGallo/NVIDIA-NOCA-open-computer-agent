// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/nvidia/nemocua-cli/internal/sandboxcfg"
	"github.com/nvidia/nemocua-cli/internal/vm"
)

const defaultToolServerBaseHost = sandboxcfg.DefaultToolServerBaseHost

var (
	vmServicePorts   = []int{8000, 8001, 8002}
	vmPolicyMethods  = []string{"GET", "POST", "DELETE"}
	vmPolicyBinaries = []string{
		"*",
		"/usr/bin/bash*",
		"/usr/bin/curl",
		"/usr/bin/node*",
		"/usr/bin/python*",
		"/usr/local/bin/codex*",
		"/usr/local/bin/lumina-*",
		"/usr/local/bin/node*",
		"/usr/local/bin/python*",
		"/usr/local/bin/uvicorn*",
		"/usr/local/lib/node_modules/@openai/codex/bin/codex.js",
	}
)

type ConfigRuntime interface {
	sandboxcfg.Runtime
}

type Linker struct {
	Sandboxes        *Store
	VMs              *vm.Store
	Runtime          ConfigRuntime
	RuntimeForRecord func(Record) (ConfigRuntime, error)
}

var (
	ErrNoRegisteredVMs = errors.New("no registered VMs available")
	ErrNoAvailableVMs  = errors.New("no available VMs")
)

type Suggestion struct {
	VM             vm.Record
	PreferUnlinked bool
}

type LinkResult struct {
	Sandbox Record
	VM      vm.Record
}

type UnlinkResult struct {
	Sandbox    Record
	PreviousVM vm.Record
}

func NewLinker(sandboxes *Store, vms *vm.Store, runtime ConfigRuntime) *Linker {
	return &Linker{Sandboxes: sandboxes, VMs: vms, Runtime: runtime}
}

func (l *Linker) runtimeForRecord(record Record) (ConfigRuntime, error) {
	if l.RuntimeForRecord != nil {
		return l.RuntimeForRecord(record)
	}
	if l.Runtime == nil {
		return nil, errors.New("sandbox runtime is required")
	}
	return l.Runtime, nil
}

func IsSuggestVMUnavailable(err error) bool {
	return errors.Is(err, ErrNoRegisteredVMs) || errors.Is(err, ErrNoAvailableVMs)
}

func (l *Linker) SuggestVM() (Suggestion, error) {
	vmRecords, err := l.VMs.List()
	if err != nil {
		return Suggestion{}, err
	}
	if len(vmRecords) == 0 {
		return Suggestion{}, ErrNoRegisteredVMs
	}
	sandboxRecords, err := l.Sandboxes.ListSandboxes()
	if err != nil {
		return Suggestion{}, err
	}
	linkedSandboxByVM := BuildVMLinkIndex(sandboxRecords)
	sort.Slice(vmRecords, func(i, j int) bool {
		return vmRecords[i].DisplayName < vmRecords[j].DisplayName
	})
	for _, record := range vmRecords {
		if linkedSandboxByVM[record.ID] == "" {
			return Suggestion{VM: record, PreferUnlinked: true}, nil
		}
	}
	return Suggestion{}, fmt.Errorf("%w; unlink an existing sandbox or create another VM", ErrNoAvailableVMs)
}

func (l *Linker) EnsureLinkedForTask(sandboxID string) (Record, error) {
	record, err := l.Sandboxes.GetSandbox(sandboxID)
	if err != nil {
		return Record{}, err
	}
	if strings.TrimSpace(record.LinkedVM) == "" {
		return Record{}, fmt.Errorf("sandbox %s is not linked to a VM; run `nemocua sandbox link %s <vm>` before sending a task", sandboxID, sandboxID)
	}
	host := strings.TrimSpace(record.LinkedVMHost)
	if host == "" {
		return Record{}, fmt.Errorf("sandbox %s is linked to VM %s but has no VM host; run `nemocua sandbox link %s %s` to repair it", sandboxID, record.LinkedVM, sandboxID, record.LinkedVM)
	}
	vmRecords, err := l.VMs.Load()
	if err != nil {
		return Record{}, err
	}
	var linkedVM *vm.Record
	for _, vmRecord := range vmRecords {
		if vmRecord.ID == record.LinkedVM {
			vmCopy := vmRecord
			linkedVM = &vmCopy
			break
		}
	}
	if linkedVM == nil {
		return Record{}, fmt.Errorf("sandbox %s references VM %s, which is missing from the local VM registry; re-add the VM or relink the sandbox to another VM", sandboxID, record.LinkedVM)
	}
	runtime, err := l.runtimeForRecord(record)
	if err != nil {
		return Record{}, err
	}
	if err := l.setSandboxVMToolServers(context.Background(), runtime, sandboxID, *linkedVM); err != nil {
		return Record{}, fmt.Errorf("repair sandbox %s tool-server host for linked VM %s: %w", sandboxID, record.LinkedVM, err)
	}
	return record, nil
}

func (l *Linker) Link(ctx context.Context, sandboxID, vmID string) (LinkResult, error) {
	var result LinkResult
	err := withSandboxPolicyLock(ctx, sandboxID, func() error {
		var err error
		result, err = l.linkUnlocked(ctx, sandboxID, vmID)
		return err
	})
	return result, err
}

func (l *Linker) linkUnlocked(ctx context.Context, sandboxID, vmID string) (LinkResult, error) {
	sandboxRecord, err := l.Sandboxes.GetSandbox(sandboxID)
	if err != nil {
		return LinkResult{}, err
	}
	runtime, err := l.runtimeForRecord(sandboxRecord)
	if err != nil {
		return LinkResult{}, err
	}
	vmRecords, err := l.VMs.Load()
	if err != nil {
		return LinkResult{}, err
	}
	sandboxRecords, err := l.Sandboxes.ListSandboxes()
	if err != nil {
		return LinkResult{}, err
	}
	linkedSandboxByVM := BuildVMLinkIndex(sandboxRecords)

	vmIndex := -1
	for i := range vmRecords {
		if vmRecords[i].ID == vmID {
			vmIndex = i
		}
	}
	if vmIndex < 0 {
		return LinkResult{}, fmt.Errorf("vm %q was not found in the local registry", vmID)
	}

	targetVM := vmRecords[vmIndex]
	oldSandbox := sandboxRecord
	restoreOldSandboxToolServers := func() {
		for _, vmRecord := range vmRecords {
			if vmRecord.ID == oldSandbox.LinkedVM {
				_ = l.setSandboxVMToolServers(ctx, runtime, sandboxID, vmRecord)
				return
			}
		}
		host, authHeader, authToken := oldSandboxToolServers(oldSandbox, vmRecords)
		_ = l.setSandboxToolServers(ctx, runtime, sandboxID, host, authHeader, authToken)
	}

	if linkedSandboxID := linkedSandboxByVM[targetVM.ID]; linkedSandboxID != "" && linkedSandboxID != sandboxID {
		return LinkResult{}, fmt.Errorf("vm %s is already linked to sandbox %s; unlink it first with 'nemocua sandbox unlink %s'", targetVM.DisplayName, linkedSandboxID, linkedSandboxID)
	}

	sandboxRecord.LinkedVM = targetVM.ID
	sandboxRecord.LinkedVMHost = targetVM.Address
	now := time.Now()
	if strings.TrimSpace(oldSandbox.LinkedVM) != targetVM.ID || oldSandbox.LinkedAt.IsZero() {
		sandboxRecord.LinkedAt = now
	}
	sandboxRecord.LastRefreshAt = now

	if err := l.Sandboxes.UpsertSandbox(sandboxRecord); err != nil {
		return LinkResult{}, err
	}

	if err := l.setSandboxVMToolServers(ctx, runtime, sandboxID, targetVM); err != nil {
		_ = l.Sandboxes.UpsertSandbox(oldSandbox)
		return LinkResult{}, err
	}
	if err := l.addSandboxVMPolicy(ctx, runtime, sandboxID, targetVM.Address); err != nil {
		restoreOldSandboxToolServers()
		_ = l.Sandboxes.UpsertSandbox(oldSandbox)
		return LinkResult{}, err
	}
	if oldSandbox.LinkedVMHost != "" && oldSandbox.LinkedVMHost != targetVM.Address {
		if err := l.removeSandboxVMPolicy(ctx, runtime, sandboxID, oldSandbox.LinkedVMHost); err != nil {
			_ = l.removeSandboxVMPolicy(ctx, runtime, sandboxID, targetVM.Address)
			_ = l.addSandboxVMPolicy(ctx, runtime, sandboxID, oldSandbox.LinkedVMHost)
			restoreOldSandboxToolServers()
			_ = l.Sandboxes.UpsertSandbox(oldSandbox)
			return LinkResult{}, err
		}
	}

	return LinkResult{
		Sandbox: sandboxRecord,
		VM:      targetVM,
	}, nil
}

func (l *Linker) Unlink(ctx context.Context, sandboxID string) (UnlinkResult, error) {
	var result UnlinkResult
	err := withSandboxPolicyLock(ctx, sandboxID, func() error {
		var err error
		result, err = l.unlinkUnlocked(ctx, sandboxID)
		return err
	})
	return result, err
}

func (l *Linker) unlinkUnlocked(ctx context.Context, sandboxID string) (UnlinkResult, error) {
	sandboxRecord, err := l.Sandboxes.GetSandbox(sandboxID)
	if err != nil {
		return UnlinkResult{}, err
	}
	runtime, err := l.runtimeForRecord(sandboxRecord)
	if err != nil {
		return UnlinkResult{}, err
	}
	if sandboxRecord.LinkedVM == "" {
		return UnlinkResult{}, fmt.Errorf("sandbox %s is not linked to a VM", sandboxID)
	}
	vmRecords, err := l.VMs.Load()
	if err != nil {
		return UnlinkResult{}, err
	}

	vmIndex := -1
	for i := range vmRecords {
		if vmRecords[i].ID == sandboxRecord.LinkedVM {
			vmIndex = i
			break
		}
	}
	if vmIndex < 0 {
		return UnlinkResult{}, fmt.Errorf("vm %q was not found in the local registry", sandboxRecord.LinkedVM)
	}

	oldSandbox := sandboxRecord
	previousVM := vmRecords[vmIndex]

	sandboxRecord.LinkedVM = ""
	sandboxRecord.LinkedVMHost = ""
	sandboxRecord.LinkedAt = time.Time{}
	sandboxRecord.LastRefreshAt = time.Now()

	if err := l.Sandboxes.UpsertSandbox(sandboxRecord); err != nil {
		return UnlinkResult{}, err
	}
	if err := l.setSandboxToolServers(ctx, runtime, sandboxID, defaultToolServerBaseHost, "", ""); err != nil {
		_ = l.Sandboxes.UpsertSandbox(oldSandbox)
		return UnlinkResult{}, err
	}
	if err := l.removeSandboxVMPolicy(ctx, runtime, sandboxID, previousVM.Address); err != nil {
		_ = l.setSandboxVMToolServers(ctx, runtime, sandboxID, previousVM)
		_ = l.Sandboxes.UpsertSandbox(oldSandbox)
		return UnlinkResult{}, err
	}

	return UnlinkResult{
		Sandbox:    sandboxRecord,
		PreviousVM: previousVM,
	}, nil
}

func (l *Linker) setSandboxToolServers(ctx context.Context, runtime ConfigRuntime, sandboxID, host, authHeader, authToken string) error {
	return sandboxcfg.SetSandboxToolServers(ctx, runtime, sandboxID, host, authHeader, authToken)
}

func (l *Linker) setSandboxVMToolServers(ctx context.Context, runtime ConfigRuntime, sandboxID string, record vm.Record) error {
	if record.ServiceTransport != vm.ServiceTransportMixedTLS {
		return fmt.Errorf("VM %s does not support the required HTTPS service transport; reinstall or re-add the VM", record.DisplayName)
	}
	authHeader, authToken := vmAuthConfig(record)
	transport := sandboxcfg.ToolServerTransport{
		ComputerUseScheme: "http",
		BrowserUseScheme:  "https",
		TerminalUseScheme: "https",
		TLSCAFile:         sandboxcfg.ServiceTLSCAPath,
	}
	localCAPath := vm.ServiceTLSCAPath(record.ID)
	if _, err := runtime.Run(ctx, "sandbox", "upload", sandboxID, localCAPath, sandboxcfg.ServiceTLSCAPath); err != nil {
		return fmt.Errorf("upload service TLS CA to sandbox %s: %w", sandboxID, err)
	}
	return sandboxcfg.SetSandboxToolServersWithTransport(ctx, runtime, sandboxID, record.Address, authHeader, authToken, transport)
}

func (l *Linker) addSandboxVMPolicy(ctx context.Context, runtime ConfigRuntime, sandboxID, host string) error {
	args := []string{"policy", "update", sandboxID}
	for _, port := range vmServicePorts {
		args = append(args, "--add-endpoint", fmt.Sprintf("%s:%d:read-write:rest", host, port))
	}
	for _, binary := range vmPolicyBinaries {
		args = append(args, "--binary", binary)
	}
	for _, port := range vmServicePorts {
		for _, method := range vmPolicyMethods {
			args = append(args, "--add-allow", fmt.Sprintf("%s:%d:%s:/**", host, port, method))
		}
	}
	args = append(args, "--wait")
	if _, err := runtime.Run(ctx, args...); err != nil {
		return fmt.Errorf("add VM network policy for sandbox %s: %w", sandboxID, err)
	}
	if err := l.reconcileSandboxVMTLSPolicy(ctx, runtime, sandboxID, host, true); err != nil {
		if rollbackErr := l.removeSandboxVMPolicy(ctx, runtime, sandboxID, host); rollbackErr != nil {
			return fmt.Errorf("configure VM TLS network policy for sandbox %s: %w (rollback VM network policy: %v)", sandboxID, err, rollbackErr)
		}
		return fmt.Errorf("configure VM TLS network policy for sandbox %s: %w", sandboxID, err)
	}
	return nil
}

func (l *Linker) removeSandboxVMPolicy(ctx context.Context, runtime ConfigRuntime, sandboxID, host string) error {
	args := []string{"policy", "update", sandboxID}
	for _, port := range vmServicePorts {
		args = append(args, "--remove-endpoint", fmt.Sprintf("%s:%d", host, port))
	}
	args = append(args, "--wait")
	if _, err := runtime.Run(ctx, args...); err != nil {
		return fmt.Errorf("remove VM network policy for sandbox %s: %w", sandboxID, err)
	}
	return nil
}

func oldSandboxBaseHost(record Record) string {
	if record.LinkedVMHost != "" {
		return record.LinkedVMHost
	}
	return defaultToolServerBaseHost
}

func oldSandboxToolServers(record Record, vmRecords []vm.Record) (string, string, string) {
	host := oldSandboxBaseHost(record)
	if host == defaultToolServerBaseHost {
		return host, "", ""
	}
	for _, vmRecord := range vmRecords {
		if vmRecord.ID == record.LinkedVM {
			authHeader, authToken := vmAuthConfig(vmRecord)
			return host, authHeader, authToken
		}
	}
	return host, "", ""
}

func vmAuthConfig(record vm.Record) (string, string) {
	authToken := strings.TrimSpace(record.ServiceAuthToken)
	if authToken == "" {
		return "", ""
	}
	return "Authorization", authToken
}
