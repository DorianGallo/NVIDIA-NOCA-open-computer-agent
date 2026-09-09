// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/managedgateway"
	"github.com/nvidia/nemocua-cli/internal/openshell"
	"github.com/nvidia/nemocua-cli/internal/sandbox"
)

type managedRuntime interface {
	gatewayRuntime
	EnsureBinary(context.Context) (string, error)
	EnsureGatewayBinary(context.Context) (string, error)
	EnsureSandboxBinary(context.Context, string) (string, error)
	RunWithEnv(context.Context, map[string]string, ...string) (openshell.Result, error)
	CurrentCompatibility() openshell.Compatibility
}

var loadGatewayManifest = managedgateway.Load
var saveGatewayManifest = managedgateway.Save
var loadGatewayDestroyOperation = managedgateway.LoadDestroyOperation
var saveGatewayDestroyOperation = managedgateway.SaveDestroyOperation
var removeGatewayDestroyOperation = managedgateway.RemoveDestroyOperation
var removeGatewayState = os.RemoveAll

type managedGatewayService interface {
	NewOwned(context.Context, managedgateway.Runtime) (managedgateway.Manifest, error)
	Start(context.Context, *managedgateway.Manifest) error
	StartForDestroy(context.Context, *managedgateway.Manifest) error
	Stop(context.Context, *managedgateway.Manifest) error
	RemoveService(context.Context, managedgateway.Manifest) error
	VerifyStopped(context.Context, managedgateway.Manifest) error
}

type managedGatewayObserver interface {
	Observe(context.Context, managedgateway.Manifest) (string, string)
}

var gatewayServiceManager = func() managedGatewayService { return &managedgateway.Manager{} }

type gatewayRegistration struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	Active   bool   `json:"active"`
}
type gatewayStatusView struct {
	Gateway      string `json:"gateway,omitempty"`
	Server       string `json:"server,omitempty"`
	Status       string `json:"status"`
	Version      string `json:"version,omitempty"`
	Ownership    string `json:"ownership,omitempty"`
	Lifecycle    string `json:"lifecycle,omitempty"`
	DestroyStage string `json:"destroy_stage,omitempty"`
	ServiceState string `json:"service_state,omitempty"`
	Diagnostic   string `json:"diagnostic,omitempty"`
}
type liveSandboxIdentity struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Workspace string            `json:"workspace"`
	Phase     string            `json:"phase"`
	Labels    map[string]string `json:"labels"`
}

func withGatewayMutation(ctx context.Context, fn func() error) error {
	if err := os.MkdirAll(config.OpenShellRootDir(), 0o700); err != nil {
		return err
	}
	lock := flock.New(config.OpenShellMutationLockPath(), flock.SetPermissions(0o600))
	locked, err := lock.TryLockContext(ctx, 100*time.Millisecond)
	if err != nil {
		return err
	}
	if !locked {
		return errors.New("another gateway mutation is in progress")
	}
	defer func() { _ = lock.Unlock() }()
	return fn()
}

func runGatewayStart(ctx context.Context, stdout io.Writer) error {
	return withGatewayMutation(ctx, func() error {
		manifest, fromOperation, loadErr := loadGatewayLifecycleState()
		if loadErr != nil && !os.IsNotExist(loadErr) {
			return loadErr
		}
		if fromOperation {
			return gatewayLifecycleActionError(manifest)
		}
		base, err := resolveGatewayRuntime(io.Discard)
		if err != nil {
			return err
		}
		rt, ok := base.(managedRuntime)
		if !ok {
			return errors.New("managed OpenShell runtime is required")
		}
		if loadErr == nil {
			if err := gatewayServiceManager().Start(ctx, &manifest); err != nil {
				return err
			}
			if err := ensureRegistration(ctx, rt, &manifest); err != nil {
				return err
			}
			if err := waitGatewayReady(ctx, rt, manifest); err != nil {
				return err
			}
			return renderGatewayStart(stdout, manifest)
		}
		manifest, err = gatewayServiceManager().NewOwned(ctx, rt)
		if err != nil {
			return err
		}
		if err := gatewayServiceManager().Start(ctx, &manifest); err != nil {
			return err
		}
		if err := ensureRegistration(ctx, rt, &manifest); err != nil {
			return err
		}
		if err := waitGatewayReady(ctx, rt, manifest); err != nil {
			return err
		}
		return renderGatewayStart(stdout, manifest)
	})
}

func normalizeVersion(v string) string { return strings.TrimPrefix(strings.TrimSpace(v), "v") }

func renderGatewayStart(stdout io.Writer, m managedgateway.Manifest) error {
	if wantJSON() {
		return writeJSON(stdout, gatewayStatusView{Gateway: m.Name, Server: m.Endpoint, Status: "connected", Version: openshell.Version, Ownership: m.Ownership, Lifecycle: m.Lifecycle})
	}
	_, err := fmt.Fprintf(stdout, "gateway %s ready at %s (NeMoCUA-managed, OpenShell %s)\n", m.Name, m.Endpoint, openshell.Version)
	return err
}

func ensureRegistration(ctx context.Context, rt managedRuntime, m *managedgateway.Manifest) error {
	regs, err := listGatewayRegistrations(ctx, rt)
	if err != nil {
		return err
	}
	for _, reg := range regs {
		if reg.Name == m.Name {
			if reg.Endpoint != m.Endpoint {
				return fmt.Errorf("gateway registration %q points to %s, want %s", m.Name, reg.Endpoint, m.Endpoint)
			}
			_, err = rt.Run(ctx, "gateway", "select", m.Name)
			return err
		}
	}
	if _, err = rt.RunWithEnv(ctx, map[string]string{"OPENSHELL_LOCAL_TLS_DIR": m.TLSDir}, "gateway", "add", m.Endpoint, "--local", "--name", m.Name); err != nil {
		return err
	}
	m.RegistrationCreated = true
	if err := saveGatewayManifest(*m); err != nil {
		return err
	}
	_, err = rt.Run(ctx, "gateway", "select", m.Name)
	return err
}

func listGatewayRegistrations(ctx context.Context, rt gatewayRuntime) ([]gatewayRegistration, error) {
	result, err := rt.Run(ctx, "gateway", "list", "--output", "json")
	if err != nil {
		return nil, err
	}
	var regs []gatewayRegistration
	if err := json.Unmarshal([]byte(result.Stdout), &regs); err == nil {
		return regs, nil
	}
	var wrapped struct {
		Gateways []gatewayRegistration `json:"gateways"`
	}
	if err := json.Unmarshal([]byte(result.Stdout), &wrapped); err != nil {
		return nil, fmt.Errorf("decode OpenShell gateway list: %w", err)
	}
	return wrapped.Gateways, nil
}

func readGatewayStatus(ctx context.Context, rt gatewayRuntime, reg gatewayRegistration) (gatewayStatusView, error) {
	result, err := rt.Run(ctx, "--gateway", reg.Name, "--gateway-endpoint", reg.Endpoint, "status", "--output", "json")
	if err != nil {
		return gatewayStatusView{Gateway: reg.Name, Server: reg.Endpoint, Status: "disconnected", Diagnostic: err.Error()}, err
	}
	var raw struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(result.Stdout), &raw); err != nil {
		return gatewayStatusView{}, fmt.Errorf("decode OpenShell status: %w", err)
	}
	status := strings.ToLower(raw.Status)
	if status == "" {
		status = "disconnected"
	}
	// The managed manifest is authoritative for identity. OpenShell can report
	// its independently active registration in display fields even when the
	// command itself is explicitly scoped to this managed endpoint.
	return gatewayStatusView{Gateway: reg.Name, Server: reg.Endpoint, Status: status, Version: raw.Version}, nil
}

func waitGatewayReady(ctx context.Context, rt gatewayRuntime, m managedgateway.Manifest) error {
	deadline := time.NewTimer(45 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		status, err := readGatewayStatus(ctx, rt, gatewayRegistration{Name: m.Name, Endpoint: m.Endpoint})
		if err == nil && status.Status == "connected" && normalizeVersion(status.Version) == "0.0.106" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("gateway %s did not become ready at %s", m.Name, m.Endpoint)
		case <-tick.C:
		}
	}
}

func runGatewaySelect(ctx context.Context, stdout io.Writer, name string) error {
	return withGatewayMutation(ctx, func() error {
		m, _, err := loadGatewayLifecycleState()
		if os.IsNotExist(err) {
			return printNoGatewayConfigured(stdout)
		}
		if err != nil {
			return err
		}
		if name != m.Name {
			return fmt.Errorf("gateway %q is not the NeMoCUA-managed gateway %q", name, m.Name)
		}
		if m.Lifecycle != "" && m.Lifecycle != managedgateway.LifecycleRunning && m.Lifecycle != managedgateway.LifecycleStopped {
			return gatewayLifecycleActionError(m)
		}
		base, err := resolveGatewayRuntime(io.Discard)
		if err != nil {
			return err
		}
		rt, ok := base.(managedRuntime)
		if !ok {
			return errors.New("managed OpenShell runtime is required")
		}
		if err := ensureRegistration(ctx, rt, &m); err != nil {
			return err
		}
		if wantJSON() {
			return writeJSON(stdout, map[string]any{"gateway": name, "selected": true})
		}
		_, err = fmt.Fprintf(stdout, "selected gateway %s\n", name)
		return err
	})
}

func runGatewayStatus(ctx context.Context, stdout io.Writer) error {
	m, fromOperation, err := loadGatewayLifecycleState()
	if os.IsNotExist(err) {
		return printNoGatewayConfigured(stdout)
	}
	if err != nil {
		return err
	}
	if fromOperation {
		return renderGatewayView(stdout, gatewayStatusView{
			Gateway:      m.Name,
			Server:       m.Endpoint,
			Status:       "stopped",
			Ownership:    m.Ownership,
			Lifecycle:    m.Lifecycle,
			DestroyStage: m.DestroyStage,
			ServiceState: managedgateway.LifecycleStopped,
			Diagnostic:   "gateway destruction is incomplete at the state stage; rerun `nemocua gateway destroy`",
		})
	}
	reg := gatewayRegistration{Name: m.Name, Endpoint: m.Endpoint, Active: true}
	view := gatewayStatusView{Gateway: m.Name, Server: m.Endpoint, Status: "unknown", Ownership: m.Ownership, Lifecycle: m.Lifecycle, DestroyStage: m.DestroyStage}
	rt, resolveErr := resolveGatewayRuntime(io.Discard)
	if resolveErr != nil {
		view.Diagnostic = resolveErr.Error()
	} else {
		remote, statusErr := readGatewayStatus(ctx, rt, reg)
		view.Status, view.Version = remote.Status, remote.Version
		if remote.Server != "" {
			view.Server = remote.Server
		}
		if statusErr != nil {
			view.Diagnostic = statusErr.Error()
		}
	}
	enrichGatewayView(ctx, &view, reg)
	return renderGatewayView(stdout, view)
}

func runGatewayInfo(ctx context.Context, stdout io.Writer) error {
	// OpenShell's `gateway info` describes its independently active local
	// registration and does not honor connection scoping consistently. The
	// explicitly scoped status endpoint provides every field in our managed
	// info view, so use it without merging active-registration state.
	return runGatewayStatus(ctx, stdout)
}

func enrichGatewayView(ctx context.Context, v *gatewayStatusView, reg gatewayRegistration) {
	m, err := loadGatewayManifest()
	if err == nil && m.Name == reg.Name && m.Endpoint == reg.Endpoint {
		v.Ownership = m.Ownership
		v.Lifecycle = m.Lifecycle
		v.DestroyStage = m.DestroyStage
		if observer, ok := gatewayServiceManager().(managedGatewayObserver); ok {
			actual, diagnostic := observer.Observe(ctx, m)
			v.ServiceState = actual
			if diagnostic != "" {
				if v.Diagnostic == "" {
					v.Diagnostic = diagnostic
				} else {
					v.Diagnostic += "; " + diagnostic
				}
			}
		}
		if v.ServiceState == managedgateway.LifecycleStopped {
			v.Status = "stopped"
			if v.Lifecycle == managedgateway.LifecycleStopped && strings.Contains(strings.ToLower(v.Diagnostic), "connection refused") {
				v.Diagnostic = ""
			}
		}
	}
}
func renderGatewayView(stdout io.Writer, v gatewayStatusView) error {
	if wantJSON() {
		return writeJSON(stdout, v)
	}
	if _, err := fmt.Fprintf(stdout, "Gateway: %s\nServer: %s\nStatus: %s\n", v.Gateway, v.Server, v.Status); err != nil {
		return err
	}
	if v.Version != "" {
		if _, err := fmt.Fprintf(stdout, "Version: %s\n", v.Version); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(stdout, "Ownership: %s\n", v.Ownership); err != nil {
		return err
	}
	if v.Lifecycle != "" {
		if _, err := fmt.Fprintf(stdout, "Lifecycle: %s\n", v.Lifecycle); err != nil {
			return err
		}
	}
	if v.DestroyStage != "" {
		if _, err := fmt.Fprintf(stdout, "Destroy stage: %s\n", v.DestroyStage); err != nil {
			return err
		}
	}
	if v.ServiceState != "" {
		if _, err := fmt.Fprintf(stdout, "Service state: %s\n", v.ServiceState); err != nil {
			return err
		}
	}
	if v.Diagnostic != "" {
		if _, err := fmt.Fprintf(stdout, "Diagnostic: %s\n", v.Diagnostic); err != nil {
			return err
		}
	}
	return nil
}

func gatewayLifecycleActionError(m managedgateway.Manifest) error {
	switch m.Lifecycle {
	case managedgateway.LifecycleProvisioning, managedgateway.LifecycleStarting:
		return fmt.Errorf("gateway lifecycle is %s; rerun `nemocua gateway start`", m.Lifecycle)
	case managedgateway.LifecycleStopping:
		return errors.New("gateway lifecycle is stopping; rerun `nemocua gateway stop`")
	case managedgateway.LifecycleStopped:
		return errors.New("gateway is stopped; run `nemocua gateway start`")
	case managedgateway.LifecycleDestroying:
		return errors.New("gateway lifecycle is destroying; rerun `nemocua gateway destroy`")
	default:
		return fmt.Errorf("gateway lifecycle %q is not operational", m.Lifecycle)
	}
}
func printNoGatewayConfigured(stdout io.Writer) error {
	if wantJSON() {
		return writeJSON(stdout, gatewayStatusView{Status: "not_configured"})
	}
	_, err := fmt.Fprintln(stdout, "No gateway configured. Run `nemocua gateway start`.")
	return err
}

func loadGatewayLifecycleState() (managedgateway.Manifest, bool, error) {
	manifest, err := loadGatewayManifest()
	if err == nil {
		operation, operationErr := loadGatewayDestroyOperation()
		if os.IsNotExist(operationErr) {
			return manifest, false, nil
		}
		if operationErr != nil {
			return managedgateway.Manifest{}, false, operationErr
		}
		if manifest.Lifecycle != managedgateway.LifecycleDestroying || manifest.DestroyStage != managedgateway.DestroyStageState {
			return managedgateway.Manifest{}, false, errors.New("gateway destroy operation conflicts with the current manifest lifecycle")
		}
		if !sameGatewayDestroyResource(manifest, operation) {
			return managedgateway.Manifest{}, false, errors.New("gateway destroy operation conflicts with the current manifest identity")
		}
		return manifest, true, nil
	}
	if !os.IsNotExist(err) {
		return managedgateway.Manifest{}, false, err
	}
	operation, operationErr := loadGatewayDestroyOperation()
	return operation, operationErr == nil, operationErr
}

func sameGatewayDestroyResource(manifest, operation managedgateway.Manifest) bool {
	return manifest.Name == operation.Name &&
		manifest.Endpoint == operation.Endpoint &&
		manifest.Port == operation.Port &&
		manifest.GatewayRootHash == operation.GatewayRootHash &&
		manifest.ServiceIdentity == operation.ServiceIdentity &&
		manifest.DatabasePath == operation.DatabasePath &&
		manifest.CreatedAt.Equal(operation.CreatedAt)
}

func runGatewayStop(ctx context.Context, stdout io.Writer) error {
	return withGatewayMutation(ctx, func() error {
		m, fromOperation, err := loadGatewayLifecycleState()
		if os.IsNotExist(err) {
			return printNoGatewayConfigured(stdout)
		}
		if err != nil {
			return err
		}
		if fromOperation {
			return gatewayLifecycleActionError(m)
		}
		if err := gatewayServiceManager().Stop(ctx, &m); err != nil {
			return err
		}
		if wantJSON() {
			return writeJSON(stdout, gatewayStatusView{Gateway: m.Name, Server: m.Endpoint, Status: "stopped", Ownership: m.Ownership, Lifecycle: m.Lifecycle})
		}
		_, err = fmt.Fprintf(stdout, "gateway %s stopped; registration and data were preserved\n", m.Name)
		return err
	})
}

func runGatewayDestroy(ctx context.Context, stdout io.Writer, yesValues ...bool) error {
	yes := len(yesValues) > 0 && yesValues[0]
	return withGatewayMutation(ctx, func() error {
		m, _, err := loadGatewayLifecycleState()
		if os.IsNotExist(err) {
			return printNoGatewayConfigured(stdout)
		}
		if err != nil {
			return err
		}
		base, err := resolveGatewayRuntime(io.Discard)
		if err != nil {
			return err
		}
		rt, ok := base.(managedRuntime)
		if !ok {
			return errors.New("managed OpenShell runtime is required")
		}
		resuming := m.Lifecycle == managedgateway.LifecycleDestroying
		actualLifecycle := m.Lifecycle
		if !resuming {
			// Absence is valid for interrupted provisioning/start. Still inspect
			// the local registry before confirmation so endpoint drift and
			// duplicate managed names fail closed.
			reg, err := optionalManagedRegistration(ctx, rt, m)
			if err != nil {
				return err
			}
			if reg == nil && m.Lifecycle != managedgateway.LifecycleProvisioning && m.Lifecycle != managedgateway.LifecycleStarting {
				return fmt.Errorf("managed gateway registration %q is missing; refusing destruction", m.Name)
			}
		}
		if !resuming && !yes {
			if !isInteractiveSession(stdout) {
				return errors.New("gateway destroy requires --yes in non-interactive mode")
			}
			prompt := fmt.Sprintf("Destroy gateway %s and permanently delete every sandbox hosted by it? [y/N]: ", m.Name)
			ok, err := promptForConfirmation(stdout, prompt)
			if err != nil {
				return err
			}
			if !ok {
				_, err = fmt.Fprintln(stdout, "Gateway destroy canceled.")
				return err
			}
		}
		if observer, ok := gatewayServiceManager().(managedGatewayObserver); ok {
			actual, diagnostic := observer.Observe(ctx, m)
			actualLifecycle = actual
			if diagnostic != "" && !isLifecycleTransitionDiagnostic(diagnostic) {
				return fmt.Errorf("gateway service state is unsafe: %s", diagnostic)
			}
		}
		if !resuming {
			m.Lifecycle = managedgateway.LifecycleDestroying
			m.DestroyStage = managedgateway.DestroyStageSandboxes
			if err := saveGatewayManifest(m); err != nil {
				return fmt.Errorf("record gateway destruction intent: %w", err)
			}
		}

		service := gatewayServiceManager()
		for {
			switch m.DestroyStage {
			case managedgateway.DestroyStageSandboxes:
				reg, err := optionalManagedRegistration(ctx, rt, m)
				if err != nil {
					return err
				}
				registration := gatewayRegistration{Name: m.Name, Endpoint: m.Endpoint}
				if reg != nil {
					registration = *reg
				}
				if err := service.StartForDestroy(ctx, &m); err != nil {
					return err
				}
				if actualLifecycle == managedgateway.LifecycleStopped {
					if err := waitGatewayReady(ctx, rt, m); err != nil {
						return err
					}
				} else if actualLifecycle != managedgateway.LifecycleRunning {
					return fmt.Errorf("cannot resume sandbox cleanup while managed service state is %s", actualLifecycle)
				}
				if err := deleteAllLiveSandboxes(ctx, rt, registration); err != nil {
					return err
				}
				m.DestroyStage = managedgateway.DestroyStageService
				if err := saveGatewayManifest(m); err != nil {
					return err
				}
			case managedgateway.DestroyStageService:
				if err := service.RemoveService(ctx, m); err != nil {
					return err
				}
				if err := service.VerifyStopped(ctx, m); err != nil {
					return err
				}
				m.DestroyStage = managedgateway.DestroyStageRegistration
				if err := saveGatewayManifest(m); err != nil {
					return err
				}
			case managedgateway.DestroyStageRegistration:
				reg, err := optionalManagedRegistration(ctx, rt, m)
				if err != nil {
					return err
				}
				if reg != nil {
					if _, err := rt.Run(ctx, "gateway", "remove", m.Name); err != nil {
						return err
					}
				}
				m.DestroyStage = managedgateway.DestroyStageState
				if err := saveGatewayManifest(m); err != nil {
					return err
				}
			case managedgateway.DestroyStageState:
				if err := service.VerifyStopped(ctx, m); err != nil {
					return fmt.Errorf("gateway registration was removed but managed state was retained: %w", err)
				}
				reg, err := optionalManagedRegistration(ctx, rt, m)
				if err != nil {
					return err
				}
				if reg != nil {
					if _, err := rt.Run(ctx, "gateway", "remove", m.Name); err != nil {
						return err
					}
				}
				if err := saveGatewayDestroyOperation(m); err != nil {
					return fmt.Errorf("record final gateway destruction intent: %w", err)
				}
				if err := removeGatewayState(config.OpenShellGatewayDir()); err != nil {
					return err
				}
				if err := removeGatewayDestroyOperation(); err != nil {
					return fmt.Errorf("clear final gateway destruction intent: %w", err)
				}
				goto destroyed
			default:
				return fmt.Errorf("invalid gateway destroy stage %q", m.DestroyStage)
			}
		}
	destroyed:
		if wantJSON() {
			return writeJSON(stdout, map[string]any{"gateway": m.Name, "destroyed": true})
		}
		_, err = fmt.Fprintf(stdout, "destroyed NeMoCUA gateway %s; OpenShell v0.0.106 cache retained\n", m.Name)
		return err
	})
}

func isLifecycleTransitionDiagnostic(value string) bool {
	for _, prefix := range []string{
		"manifest lifecycle is ",
		"gateway provisioning is incomplete; ",
		"gateway start is incomplete; ",
		"gateway stop is incomplete; ",
		"gateway destruction is incomplete at ",
	} {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func optionalManagedRegistration(ctx context.Context, rt gatewayRuntime, m managedgateway.Manifest) (*gatewayRegistration, error) {
	regs, err := listGatewayRegistrations(ctx, rt)
	if err != nil {
		return nil, err
	}
	var found *gatewayRegistration
	for _, reg := range regs {
		if reg.Name != m.Name {
			continue
		}
		if reg.Endpoint != m.Endpoint {
			return nil, errors.New("gateway registration endpoint changed; refusing managed operation")
		}
		if found != nil {
			return nil, errors.New("managed gateway registration is duplicated; refusing managed operation")
		}
		copy := reg
		found = &copy
	}
	return found, nil
}

func deleteAllLiveSandboxes(ctx context.Context, rt gatewayRuntime, reg gatewayRegistration) error {
	store := sandbox.NewStore(config.SandboxesPath())
	for {
		items, err := listAllLiveSandboxes(ctx, rt, reg)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return store.SaveRegistry(nil)
		}
		for _, item := range items {
			args := []string{"--gateway", reg.Name, "--gateway-endpoint", reg.Endpoint, "--workspace", item.Workspace, "sandbox", "delete", item.Name}
			if _, err := rt.Run(ctx, args...); err != nil {
				return err
			}
		}
	}
}

func listAllLiveSandboxes(ctx context.Context, rt gatewayRuntime, reg gatewayRegistration) ([]liveSandboxIdentity, error) {
	const pageSize = 100
	var items []liveSandboxIdentity
	for offset := 0; ; offset += pageSize {
		result, err := rt.Run(ctx, "--gateway", reg.Name, "--gateway-endpoint", reg.Endpoint, "sandbox", "list", "--all-workspaces", "--limit", fmt.Sprint(pageSize), "--offset", fmt.Sprint(offset), "--output", "json")
		if err != nil {
			return nil, err
		}
		page, err := parseLiveSandboxes(result.Stdout)
		if err != nil {
			return nil, err
		}
		items = append(items, page...)
		if len(page) < pageSize {
			break
		}
	}
	return items, nil
}

func parseLiveSandboxes(raw string) ([]liveSandboxIdentity, error) {
	var items []liveSandboxIdentity
	if err := json.Unmarshal([]byte(raw), &items); err != nil || items == nil {
		var wrapped struct {
			Sandboxes []liveSandboxIdentity `json:"sandboxes"`
		}
		if wrappedErr := json.Unmarshal([]byte(raw), &wrapped); wrappedErr != nil || wrapped.Sandboxes == nil {
			if err != nil {
				return nil, fmt.Errorf("decode sandbox inventory: %w", err)
			}
			return nil, errors.New("decode sandbox inventory: missing sandboxes")
		}
		items = wrapped.Sandboxes
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Workspace) == "" {
			return nil, errors.New("sandbox inventory contains an incomplete identity")
		}
		key := item.Workspace + "\x00" + item.Name
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("sandbox inventory contains duplicate %s/%s", item.Workspace, item.Name)
		}
		seen[key] = struct{}{}
	}
	return items, nil
}
