// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package managedgateway

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Observe reports actual service state without migrating or mutating it.
func (m *Manager) Observe(ctx context.Context, v Manifest) (string, string) {
	m.defaults()
	if err := v.ValidateCompatible(); err != nil {
		return v.Lifecycle, err.Error()
	}
	databasePath := v.DatabasePath
	if databasePath == "" {
		databasePath = filepath.Join(v.DataDir, "openshell.db")
	}
	actual := LifecycleStopped
	var observedPID int
	var services []ServiceState
	var err error
	if v.ServiceManager == "standalone" {
		pid := v.ProcessID
		if v.SchemaVersion == LegacySchemaVersion {
			pid, _ = strconv.Atoi(v.ServiceIdentity)
		} else if pid < 1 && (v.Lifecycle == LifecycleStarting || v.Lifecycle == LifecycleDestroying) {
			candidate, found, candidateErr := m.standaloneAdoptionCandidate(ctx, v)
			if candidateErr != nil {
				return actual, candidateErr.Error()
			}
			if found {
				pid = candidate
			}
		}
		if pid > 0 && m.validateStandaloneProcess(pid, v, databasePath) == nil {
			actual, observedPID = LifecycleRunning, pid
		}
	} else {
		services, err = m.ServiceController.Services(ctx, v.ServiceManager, m.UID)
		if err != nil {
			return v.Lifecycle, fmt.Sprintf("inspect managed service: %v", err)
		}
		for _, service := range services {
			if service.Identity == v.ServiceIdentity {
				if !serviceUsesManifest(service, v, databasePath, m.UID) {
					return v.Lifecycle, "recorded service identity is loaded with unverified executable or environment"
				}
				if service.Running {
					actual, observedPID = LifecycleRunning, service.PID
				}
				break
			}
		}
	}
	root, rootErr := canonicalGatewayRoot(false)
	if rootErr == nil {
		for _, service := range services {
			if service.Identity != v.ServiceIdentity && (serviceUsesRoot(service, root, databasePath, m.UID) || serviceDefinitionInsideRoot(service, root)) {
				return actual, fmt.Sprintf("additional managed service %s uses the gateway root", service.Identity)
			}
		}
	}
	users, err := m.ProcessInspector.DatabaseUsers(ctx, databasePath)
	if err != nil {
		return actual, fmt.Sprintf("inspect gateway database users: %v", err)
	}
	for _, pid := range users {
		if pid != observedPID {
			return actual, fmt.Sprintf("gateway database is also used by unverified PID %d", pid)
		}
	}
	listeners, err := m.ProcessInspector.ListenerPIDs(ctx, v.Port)
	if err != nil {
		return actual, fmt.Sprintf("inspect gateway listeners: %v", err)
	}
	for _, pid := range listeners {
		if pid != observedPID {
			return actual, fmt.Sprintf("gateway port is also used by unverified PID %d", pid)
		}
	}
	switch v.Lifecycle {
	case LifecycleStarting:
		return actual, fmt.Sprintf("gateway start is incomplete; managed service is %s", actual)
	case LifecycleStopping:
		return actual, fmt.Sprintf("gateway stop is incomplete; managed service is %s", actual)
	case LifecycleDestroying:
		return actual, fmt.Sprintf("gateway destruction is incomplete at %s stage; managed service is %s", v.DestroyStage, actual)
	case LifecycleProvisioning:
		return actual, fmt.Sprintf("gateway provisioning is incomplete; managed service is %s", actual)
	default:
		if actual != v.Lifecycle {
			return actual, fmt.Sprintf("manifest lifecycle is %s but the managed service is %s", v.Lifecycle, actual)
		}
	}
	return actual, ""
}

// Prepare reconciles schema-1 services and verifies that every process using
// the managed database belongs to the one recorded NeMoCUA gateway. It may be
// called repeatedly under the caller's gateway mutation lock.
func (m *Manager) Prepare(ctx context.Context, v *Manifest) error {
	m.defaults()
	if v == nil {
		return errors.New("gateway manifest is required")
	}
	if err := v.ValidateCompatible(); err != nil {
		return err
	}
	if v.SchemaVersion == LegacySchemaVersion {
		return m.migrateLegacy(ctx, v)
	}
	return m.reconcileExclusive(ctx, v, true)
}

// PreflightNew fails before provisioning files when stale or foreign service
// state exists without a recoverable manifest.
func (m *Manager) PreflightNew(ctx context.Context, port int) error {
	m.defaults()
	if operation, err := LoadDestroyOperation(); err == nil {
		return fmt.Errorf("gateway destruction for %q is incomplete at the state stage; rerun `nemocua gateway destroy`", operation.Name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect gateway destroy operation: %w", err)
	}
	root, err := canonicalGatewayRoot(true)
	if err != nil {
		return err
	}
	databasePath := filepath.Join(root, "data", "openshell.db")
	manager := m.platformServiceManager()
	services, err := m.ServiceController.Services(ctx, manager, m.UID)
	if err != nil {
		return err
	}
	users, err := m.ProcessInspector.DatabaseUsers(ctx, databasePath)
	if err != nil {
		return err
	}
	for _, service := range services {
		if !serviceUsesRoot(service, root, databasePath, m.UID) {
			continue
		}
		return fmt.Errorf("service %q uses the managed gateway root but no manifest establishes its ownership; no gateway files were changed", service.Identity)
	}
	for _, pid := range users {
		return fmt.Errorf("gateway database %s is used by unverifiable PID %d; no second gateway was started", databasePath, pid)
	}
	listeners, err := m.ProcessInspector.ListenerPIDs(ctx, port)
	if err != nil {
		return err
	}
	for _, pid := range listeners {
		return fmt.Errorf("gateway port %d is used by unverifiable PID %d; no second gateway was started", port, pid)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("managed gateway state exists at %s without a manifest; no files were changed", root)
	}
	return nil
}

func (m *Manager) platformServiceManager() string {
	if m.GOOS == "darwin" {
		return "launchd"
	}
	return "systemd-user"
}

func (m *Manager) migrateLegacy(ctx context.Context, v *Manifest) error {
	root, err := canonicalGatewayRoot(true)
	if err != nil {
		return err
	}
	databasePath := filepath.Join(v.DataDir, "openshell.db")
	legacyServiceFile := v.ServiceFile
	services, err := m.ServiceController.Services(ctx, v.ServiceManager, m.UID)
	if err != nil {
		return err
	}
	verified, err := m.verifyDatabaseOwnership(ctx, *v, services, databasePath, true)
	if err != nil {
		return err
	}
	// Inventory and validation above complete before the first mutation.
	allowedDatabaseUsers := verifiedDatabaseUserPIDs(verified)
	for _, service := range verified {
		delete(allowedDatabaseUsers, service.PID)
		if err := m.stopObservedService(ctx, service, databasePath, v.Port, allowedDatabaseUsers); err != nil {
			return fmt.Errorf("stop legacy managed gateway service %s: %w", service.Identity, err)
		}
	}
	if containedPath(root, legacyServiceFile) {
		if err := os.Remove(legacyServiceFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, service := range verified {
		if err := m.removeObservedServiceFiles(service, root); err != nil {
			return err
		}
	}
	v.SchemaVersion = SchemaVersion
	v.GatewayRootHash = hashString(root)
	v.DatabasePath = databasePath
	v.ProcessID = 0
	v.Lifecycle = LifecycleStopped
	if err := m.writeService(v); err != nil {
		return fmt.Errorf("write deterministic gateway service: %w", err)
	}
	if err := m.saveManifest(*v); err != nil {
		return fmt.Errorf("save migrated gateway manifest: %w", err)
	}
	return nil
}

func (m *Manager) reconcileExclusive(ctx context.Context, v *Manifest, stopLegacy bool) error {
	services, err := m.ServiceController.Services(ctx, serviceInspectionManager(*v), m.UID)
	if err != nil {
		return err
	}
	verified, err := m.verifyDatabaseOwnership(ctx, *v, services, v.DatabasePath, false)
	if err != nil {
		return err
	}
	allowedDatabaseUsers := verifiedDatabaseUserPIDs(verified)
	for _, service := range verified {
		if service.Identity == v.ServiceIdentity || !stopLegacy {
			continue
		}
		delete(allowedDatabaseUsers, service.PID)
		if err := m.stopObservedService(ctx, service, v.DatabasePath, 0, allowedDatabaseUsers); err != nil {
			return err
		}
		root, err := canonicalGatewayRoot(false)
		if err != nil {
			return err
		}
		if err := m.removeObservedServiceFiles(service, root); err != nil {
			return err
		}
	}
	return nil
}

func serviceInspectionManager(v Manifest) string {
	if v.ServiceManager == "standalone" {
		return "systemd-user"
	}
	return v.ServiceManager
}

func (m *Manager) observedCurrentService(ctx context.Context, v Manifest) (ServiceState, bool, error) {
	if v.ServiceManager == "standalone" {
		if v.ProcessID < 1 {
			return ServiceState{}, false, nil
		}
		if err := m.validateStandaloneProcess(v.ProcessID, v, v.DatabasePath); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return ServiceState{}, false, nil
			}
			return ServiceState{}, false, err
		}
		return ServiceState{Manager: "standalone", Identity: v.ServiceIdentity, UID: m.UID, Loaded: true, Running: true, PID: v.ProcessID, Program: v.GatewayBinary, Environment: expectedServiceEnvironment(v, v.DatabasePath)}, true, nil
	}
	services, err := m.ServiceController.Services(ctx, v.ServiceManager, m.UID)
	if err != nil {
		return ServiceState{}, false, err
	}
	for _, service := range services {
		if service.Identity != v.ServiceIdentity {
			continue
		}
		if !serviceUsesManifest(service, v, v.DatabasePath, m.UID) {
			return ServiceState{}, false, fmt.Errorf("service identity %s is loaded with unverified executable or environment", service.Identity)
		}
		return service, true, nil
	}
	return ServiceState{}, false, nil
}

func (m *Manager) verifyDatabaseOwnership(ctx context.Context, v Manifest, services []ServiceState, databasePath string, legacy bool) ([]ServiceState, error) {
	users, err := m.ProcessInspector.DatabaseUsers(ctx, databasePath)
	if err != nil {
		return nil, err
	}
	userSet := make(map[int]struct{}, len(users))
	for _, pid := range users {
		userSet[pid] = struct{}{}
	}
	verifiedByPID := map[int]ServiceState{}
	var verified []ServiceState
	for _, service := range services {
		root := mustCanonicalGatewayRoot()
		usesManagedState := serviceUsesRoot(service, root, databasePath, m.UID) || serviceDefinitionInsideRoot(service, root)
		if usesManagedState && !serviceUsesManifest(service, v, databasePath, m.UID) {
			return nil, fmt.Errorf("service %q uses the managed gateway root but its ownership is unverifiable; no managed service was changed", service.Identity)
		}
		if !serviceUsesManifest(service, v, databasePath, m.UID) {
			continue
		}
		if !legacy && service.Identity != v.ServiceIdentity && !isLegacyDynamicIdentity(service) {
			continue
		}
		verified = append(verified, service)
		if service.PID > 0 {
			verifiedByPID[service.PID] = service
		}
	}
	if v.ServiceManager == "standalone" && v.ProcessID > 0 {
		if err := m.validateStandaloneProcess(v.ProcessID, v, databasePath); err == nil {
			state := ServiceState{Manager: "standalone", Identity: v.ServiceIdentity, UID: m.UID, Loaded: true, Running: true, PID: v.ProcessID, Program: v.GatewayBinary, Environment: expectedServiceEnvironment(v, databasePath)}
			verified = append(verified, state)
			verifiedByPID[v.ProcessID] = state
		}
	} else if legacy && v.ServiceManager == "standalone" {
		if pid, err := strconv.Atoi(v.ServiceIdentity); err == nil && pid > 0 && m.validateStandaloneProcess(pid, v, databasePath) == nil {
			state := ServiceState{Manager: "standalone", Identity: v.ServiceIdentity, UID: m.UID, Loaded: true, Running: true, PID: pid, Program: v.GatewayBinary, Environment: expectedServiceEnvironment(v, databasePath)}
			verified = append(verified, state)
			verifiedByPID[pid] = state
		}
	}
	for pid := range userSet {
		if _, ok := verifiedByPID[pid]; !ok {
			return nil, fmt.Errorf("gateway database %s is used by unverifiable PID %d; no managed service was changed", databasePath, pid)
		}
	}
	listeners, err := m.ProcessInspector.ListenerPIDs(ctx, v.Port)
	if err != nil {
		return nil, err
	}
	for _, pid := range listeners {
		if _, ok := verifiedByPID[pid]; !ok {
			return nil, fmt.Errorf("gateway port %d is used by unverifiable PID %d; no managed service was changed", v.Port, pid)
		}
	}
	return verified, nil
}

func (m *Manager) validateStandaloneProcess(pid int, v Manifest, databasePath string) error {
	process, err := m.ProcessInspector.Process(pid)
	if err != nil {
		return err
	}
	if process.UID != m.UID || !sameExecutable(process.Executable, v.GatewayBinary) {
		return errors.New("standalone gateway process UID or executable does not match the manifest")
	}
	for key, value := range expectedServiceEnvironment(v, databasePath) {
		if process.Environment[key] != value {
			return fmt.Errorf("standalone gateway process environment %s does not match the manifest", key)
		}
	}
	return nil
}

func serviceUsesManifest(service ServiceState, v Manifest, databasePath string, uid int) bool {
	if service.Manager != v.ServiceManager && (v.ServiceManager != "standalone" || service.Manager != "systemd-user") {
		return false
	}
	if service.UID != uid {
		return false
	}
	if service.Identity != v.ServiceIdentity && !isLegacyDynamicIdentity(service) {
		return false
	}
	if !sameExecutable(service.Program, v.GatewayBinary) {
		return false
	}
	want := expectedServiceEnvironment(v, databasePath)
	for key, value := range want {
		if service.Environment[key] != value {
			return false
		}
	}
	if service.Manager != "standalone" {
		root := mustCanonicalGatewayRoot()
		if service.Identity == v.ServiceIdentity {
			observed, err := canonicalPath(service.ServiceFile)
			if err != nil {
				return false
			}
			expected, err := canonicalPath(v.ServiceFile)
			if err != nil || observed != expected {
				return false
			}
		} else if !serviceDefinitionInsideRoot(service, root) {
			return false
		}
	}
	return true
}

func serviceUsesRoot(service ServiceState, root, databasePath string, uid int) bool {
	configPath := service.Environment["OPENSHELL_GATEWAY_CONFIG"]
	databaseURL := service.Environment["OPENSHELL_DB_URL"]
	return service.UID == uid && containedPath(root, configPath) && databaseURL == "sqlite:"+databasePath
}

func serviceDefinitionInsideRoot(service ServiceState, root string) bool {
	if service.ServiceFile == "" {
		return false
	}
	resolved, err := canonicalPath(service.ServiceFile)
	return err == nil && containedPath(root, resolved)
}

func mustCanonicalGatewayRoot() string {
	root, _ := canonicalGatewayRoot(false)
	return root
}

func expectedServiceEnvironment(v Manifest, databasePath string) map[string]string {
	return map[string]string{
		"DOCKER_HOST":              v.DockerHost,
		"OPENSHELL_GATEWAY_CONFIG": v.ConfigPath,
		"OPENSHELL_BIND_ADDRESS":   "0.0.0.0",
		"OPENSHELL_SERVER_PORT":    strconv.Itoa(v.Port),
		"OPENSHELL_DB_URL":         "sqlite:" + databasePath,
	}
}

func sameExecutable(observed, expected string) bool {
	if observed == "" || expected == "" {
		return false
	}
	observedReal, observedErr := filepath.EvalSymlinks(observed)
	expectedReal, expectedErr := filepath.EvalSymlinks(expected)
	if observedErr == nil && expectedErr == nil {
		return observedReal == expectedReal
	}
	return filepath.Clean(observed) == filepath.Clean(expected)
}

func isLegacyDynamicIdentity(service ServiceState) bool {
	switch service.Manager {
	case "launchd":
		return strings.HasPrefix(service.Identity, managedServicePrefix)
	case "systemd-user":
		return strings.HasPrefix(service.Identity, "nemocua-openshell-") && strings.HasSuffix(service.Identity, ".service")
	default:
		return false
	}
}

func (m *Manager) stopObservedService(ctx context.Context, service ServiceState, databasePath string, port int, allowedDatabaseUsers map[int]struct{}) error {
	if service.Running || service.Loaded {
		var err error
		switch service.Manager {
		case "launchd":
			_, err = m.RunCommand(ctx, "launchctl", []string{"bootout", "gui/" + strconv.Itoa(m.UID) + "/" + service.Identity}, nil)
		case "systemd-user":
			_, err = m.RunCommand(ctx, "systemctl", []string{"--user", "disable", "--now", service.Identity}, nil)
		case "standalone":
			if service.PID < 1 {
				return errors.New("standalone service has no process ID")
			}
			err = m.terminateStandaloneProcess(service.PID)
		default:
			return fmt.Errorf("unknown service manager %q", service.Manager)
		}
		if err != nil {
			return err
		}
	}
	deadline := time.Now().Add(m.StopTimeout)
	for {
		alive := service.PID > 0 && m.ProcessInspector.ProcessAlive(service.PID)
		users, err := m.ProcessInspector.DatabaseUsers(ctx, databasePath)
		if err != nil {
			return err
		}
		listeners, err := m.ProcessInspector.ListenerPIDs(ctx, port)
		if err != nil {
			return err
		}
		loaded := m.serviceLoaded(ctx, service.Manager, service.Identity)
		// The ownership preflight occurs before service mutation. Require the
		// stopped PID to release the database and reject every user that was not
		// explicitly verified before mutation. Legacy reconciliation may stop
		// several verified services sequentially, so those peers remain allowed.
		if !alive && databaseReleasedByService(users, service.PID, allowedDatabaseUsers) && !loaded && len(listeners) == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("service %s did not release PID, port, and database within %s", service.Identity, m.StopTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(m.PollInterval):
		}
	}
}

func verifiedDatabaseUserPIDs(services []ServiceState) map[int]struct{} {
	result := make(map[int]struct{}, len(services))
	for _, service := range services {
		if service.PID > 0 {
			result[service.PID] = struct{}{}
		}
	}
	return result
}

func databaseReleasedByService(users []int, stoppedPID int, allowed map[int]struct{}) bool {
	for _, pid := range users {
		if pid == stoppedPID {
			return false
		}
		if _, ok := allowed[pid]; !ok {
			return false
		}
	}
	return true
}

func (m *Manager) serviceLoaded(ctx context.Context, manager, identity string) bool {
	inspectionManager := manager
	if manager == "standalone" {
		return false
	}
	services, err := m.ServiceController.Services(ctx, inspectionManager, m.UID)
	if err != nil {
		return true
	}
	for _, service := range services {
		if service.Identity == identity && service.Loaded {
			return true
		}
	}
	return false
}

func (m *Manager) removeObservedServiceFiles(service ServiceState, root string) error {
	var userLink string
	switch service.Manager {
	case "launchd":
		userLink = filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", service.Identity+".plist")
	case "systemd-user":
		userLink = filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", service.Identity)
	case "standalone":
		return nil
	default:
		return fmt.Errorf("unknown service manager %q", service.Manager)
	}
	definition := service.ServiceFile
	if target, err := os.Readlink(userLink); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(userLink), target)
		}
		definition = filepath.Clean(target)
	}
	if err := removeManagedLink(userLink, root); err != nil {
		return err
	}
	wantBase := service.Identity
	if service.Manager == "launchd" {
		wantBase += ".plist"
	}
	if filepath.Base(definition) == wantBase && containedPath(root, definition) {
		if err := os.Remove(definition); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func removeManagedLink(path, root string) error {
	target, err := os.Readlink(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("refuse to remove non-symlink service entry %s", path)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	if !containedPath(root, target) {
		return fmt.Errorf("refuse to remove service link %s outside managed root", path)
	}
	return os.Remove(path)
}

func installManagedLink(path, target, root string) error {
	if !containedPath(root, target) {
		return fmt.Errorf("service definition %s is outside managed root", target)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	current, err := os.Readlink(path)
	if err == nil {
		if !filepath.IsAbs(current) {
			current = filepath.Join(filepath.Dir(path), current)
		}
		if filepath.Clean(current) == filepath.Clean(target) {
			return nil
		}
		if !containedPath(root, current) {
			return fmt.Errorf("refuse to replace service link %s outside managed root", path)
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("refuse to replace non-symlink service entry %s", path)
	}
	return os.Symlink(target, path)
}

func containedPath(root, path string) bool {
	if root == "" || path == "" || !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func formatPIDs(values []int) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = strconv.Itoa(value)
	}
	return strings.Join(parts, ", ")
}
