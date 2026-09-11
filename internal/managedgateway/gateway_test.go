// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package managedgateway

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/openshell"
)

type fakeStateInspector struct {
	services    []ServiceState
	users       []int
	userResults [][]int
	alive       map[int]bool
	listeners   []int
	processes   map[int]ProcessState
	err         error
}

type fakeManagedRuntime struct {
	cli        string
	gateway    string
	supervisor string
}

func (f fakeManagedRuntime) EnsureBinary(context.Context) (string, error) { return f.cli, nil }
func (f fakeManagedRuntime) EnsureGatewayBinary(context.Context) (string, error) {
	return f.gateway, nil
}
func (f fakeManagedRuntime) EnsureSandboxBinary(context.Context, string) (string, error) {
	return f.supervisor, nil
}
func (fakeManagedRuntime) Run(context.Context, ...string) (openshell.Result, error) {
	return openshell.Result{}, nil
}
func (fakeManagedRuntime) CurrentCompatibility() openshell.Compatibility {
	return openshell.Compatibility{}
}

func (f *fakeStateInspector) Services(context.Context, string, int) ([]ServiceState, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]ServiceState(nil), f.services...), nil
}

func (f *fakeStateInspector) DatabaseUsers(context.Context, string) ([]int, error) {
	if f.err != nil {
		return nil, f.err
	}
	if len(f.userResults) > 0 {
		users := append([]int(nil), f.userResults[0]...)
		f.userResults = f.userResults[1:]
		return users, nil
	}
	return append([]int(nil), f.users...), nil
}

func (f *fakeStateInspector) ListenerPIDs(context.Context, int) ([]int, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]int(nil), f.listeners...), nil
}

func (f *fakeStateInspector) ProcessAlive(pid int) bool { return f.alive[pid] }
func (f *fakeStateInspector) Process(pid int) (ProcessState, error) {
	process, ok := f.processes[pid]
	if !ok {
		return ProcessState{}, os.ErrNotExist
	}
	return process, nil
}

func TestStopReconcilesStoppedManifestAgainstActualService(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleStopped
	state := serviceStateForManifest(manifest, 4101)
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{4101}, listeners: []int{4101}, alive: map[int]bool{4101: true}}
	called := 0
	manager := Manager{
		GOOS:              "darwin",
		ServiceController: inspector,
		ProcessInspector:  inspector,
		RunCommand: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
			called++
			if name != "launchctl" || strings.Join(args, " ") != "bootout gui/501/"+manifest.ServiceIdentity {
				t.Fatalf("unexpected stop command: %s %s", name, strings.Join(args, " "))
			}
			inspector.services = nil
			inspector.users = nil
			inspector.alive[4101] = false
			inspector.listeners = nil
			return nil, nil
		},
		UID: 501,
	}
	if err := manager.Stop(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if called != 1 || manifest.Lifecycle != LifecycleStopped {
		t.Fatalf("stop calls = %d, lifecycle = %q", called, manifest.Lifecycle)
	}
}

func TestStopAlreadyActuallyStoppedIsIdempotent(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleStopped
	called := false
	inspector := &fakeStateInspector{alive: map[int]bool{}, processes: map[int]ProcessState{}}
	manager := Manager{GOOS: "darwin", ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		called = true
		return nil, nil
	}}
	if err := manager.Stop(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("actually stopped gateway must not invoke launchctl")
	}
}

func TestLinuxStandaloneFallbackCanStopRestartAndStartIdempotently(t *testing.T) {
	manifest := testOwnedManifest(t, "linux")

	launches := 0
	runningPID := 0
	terminatedPID := 0
	inspector := &fakeStateInspector{alive: map[int]bool{}, processes: map[int]ProcessState{}}
	manager := Manager{
		GOOS:              "linux",
		ServiceController: inspector,
		ProcessInspector:  inspector,
		ensureCredentials: func(context.Context, Manifest) error { return nil },
		RunCommand: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
			if name != "systemctl" || strings.Join(args, " ") != "--user daemon-reload" {
				t.Fatalf("unexpected command: %s %s", name, strings.Join(args, " "))
			}
			return nil, errors.New("user systemd unavailable")
		},
	}
	manager.launchStandaloneProcess = func(*Manifest) (int, error) {
		launches++
		runningPID = 1000 + launches
		inspector.alive[runningPID] = true
		inspector.users = []int{runningPID}
		inspector.processes[runningPID] = ProcessState{PID: runningPID, UID: manager.UID, Executable: manifest.GatewayBinary, Environment: expectedServiceEnvironment(manifest, manifest.DatabasePath)}
		return runningPID, nil
	}
	manager.terminateStandaloneProcess = func(pid int) error {
		terminatedPID = pid
		inspector.alive[pid] = false
		inspector.users = nil
		delete(inspector.processes, pid)
		runningPID = 0
		return nil
	}

	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatalf("initial Start() error = %v", err)
	}
	if manifest.ServiceManager != "standalone" || manifest.ProcessID != 1001 || manifest.Lifecycle != LifecycleRunning {
		t.Fatalf("initial fallback manifest = %+v", manifest)
	}
	if launches != 1 {
		t.Fatalf("initial launches = %d, want 1", launches)
	}

	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatalf("idempotent Start() error = %v", err)
	}
	if launches != 1 {
		t.Fatalf("idempotent Start() launches = %d, want 1", launches)
	}

	runningPID = 0
	inspector.alive[1001] = false
	inspector.users = nil
	delete(inspector.processes, 1001)
	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatalf("dead-process Start() error = %v", err)
	}
	if launches != 2 || manifest.ProcessID != 1002 {
		t.Fatalf("dead-process Start() PID = %d, launches = %d", manifest.ProcessID, launches)
	}

	if err := manager.Stop(context.Background(), &manifest); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if terminatedPID != 1002 || manifest.Lifecycle != LifecycleStopped {
		t.Fatalf("Stop() pid = %d, lifecycle = %q", terminatedPID, manifest.Lifecycle)
	}

	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatalf("restart Start() error = %v", err)
	}
	if launches != 3 || manifest.ServiceManager != "standalone" || manifest.ProcessID != 1003 || manifest.Lifecycle != LifecycleRunning {
		t.Fatalf("restarted manifest = %+v, launches = %d", manifest, launches)
	}
}

func TestStandaloneProcessRequiresUIDExecutableAndEnvironmentMatch(t *testing.T) {
	manifest := testOwnedManifest(t, "linux")
	process := ProcessState{PID: 2001, UID: 1000, Executable: manifest.GatewayBinary, Environment: expectedServiceEnvironment(manifest, manifest.DatabasePath)}
	inspector := &fakeStateInspector{alive: map[int]bool{2001: true}, processes: map[int]ProcessState{2001: process}}
	manager := Manager{GOOS: "linux", UID: 1000, ServiceController: inspector, ProcessInspector: inspector}
	manager.defaults()
	if err := manager.validateStandaloneProcess(2001, manifest, manifest.DatabasePath); err != nil {
		t.Fatal(err)
	}
	process.Environment["OPENSHELL_DB_URL"] = "sqlite:/foreign.db"
	inspector.processes[2001] = process
	if err := manager.validateStandaloneProcess(2001, manifest, manifest.DatabasePath); err == nil || !strings.Contains(err.Error(), "OPENSHELL_DB_URL") {
		t.Fatalf("environment drift error = %v", err)
	}
	process.Environment = expectedServiceEnvironment(manifest, manifest.DatabasePath)
	process.UID = 1001
	inspector.processes[2001] = process
	if err := manager.validateStandaloneProcess(2001, manifest, manifest.DatabasePath); err == nil || !strings.Contains(err.Error(), "UID or executable") {
		t.Fatalf("UID drift error = %v", err)
	}
}

func testOwnedManifest(t *testing.T, goos string) Manifest {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root := config.OpenShellGatewayDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	write := func(path, contents string) string {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		hash, err := HashFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
	cli := filepath.Join(root, "bin", "openshell")
	gateway := filepath.Join(root, "bin", "openshell-gateway")
	supervisor := filepath.Join(root, "bin", "openshell-sandbox")
	configPath := filepath.Join(root, "gateway.toml")
	envPath := filepath.Join(root, "gateway.env")
	manifest := Manifest{
		SchemaVersion:      SchemaVersion,
		Ownership:          OwnershipOwned,
		Lifecycle:          LifecycleStopped,
		OpenShellVersion:   openshell.Version,
		Name:               "nemocua-test",
		Endpoint:           "https://127.0.0.1:8080",
		Port:               8080,
		CLIPath:            cli,
		CLIHash:            write(cli, "cli"),
		GatewayBinary:      gateway,
		GatewayBinaryHash:  write(gateway, "gateway"),
		SupervisorBinary:   supervisor,
		SupervisorHash:     write(supervisor, "supervisor"),
		SupervisorImage:    SupervisorImage,
		DockerHost:         "unix:///var/run/docker.sock",
		DockerArchitecture: "amd64",
		ConfigPath:         configPath,
		ConfigHash:         write(configPath, "config"),
		EnvPath:            envPath,
		EnvHash:            write(envPath, "env"),
		DataDir:            filepath.Join(root, "data"),
		DatabasePath:       filepath.Join(root, "data", "openshell.db"),
		TLSDir:             filepath.Join(root, "tls"),
		JWTDir:             filepath.Join(root, "jwt"),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	canonical, err := canonicalGatewayRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	manifest.GatewayRootHash = hashString(canonical)
	manager := Manager{GOOS: goos}
	manager.defaults()
	if err := manager.writeService(&manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func TestManifestValidatesLifecycleAndDestroyStageCombinations(t *testing.T) {
	base := testOwnedManifest(t, "darwin")
	for _, lifecycle := range []string{LifecycleProvisioning, LifecycleStarting, LifecycleRunning, LifecycleStopping, LifecycleStopped} {
		manifest := base
		manifest.Lifecycle = lifecycle
		if err := manifest.Validate(); err != nil {
			t.Fatalf("Validate() lifecycle %q error = %v", lifecycle, err)
		}
	}
	for _, stage := range []string{DestroyStageSandboxes, DestroyStageService, DestroyStageRegistration, DestroyStageState} {
		manifest := base
		manifest.Lifecycle = LifecycleDestroying
		manifest.DestroyStage = stage
		if err := manifest.Validate(); err != nil {
			t.Fatalf("Validate() destroy stage %q error = %v", stage, err)
		}
	}

	invalid := []Manifest{base, base, base}
	invalid[0].Lifecycle = "unknown"
	invalid[1].Lifecycle, invalid[1].DestroyStage = LifecycleDestroying, ""
	invalid[2].Lifecycle, invalid[2].DestroyStage = LifecycleRunning, DestroyStageService
	for _, manifest := range invalid {
		if err := manifest.Validate(); err == nil {
			t.Fatalf("Validate() accepted lifecycle=%q destroy_stage=%q", manifest.Lifecycle, manifest.DestroyStage)
		}
	}
}

func TestDestroyOperationSurvivesGatewayDirectoryRemoval(t *testing.T) {
	manifest := testOwnedManifest(t, runtime.GOOS)
	manifest.Lifecycle = LifecycleDestroying
	manifest.DestroyStage = DestroyStageState
	if err := SaveDestroyOperation(manifest); err != nil {
		t.Fatal(err)
	}

	operationPath, err := destroyOperationPath()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(config.OpenShellGatewayDir(), operationPath)
	if err != nil {
		t.Fatal(err)
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("operation path %q is not outside gateway root %q", operationPath, config.OpenShellGatewayDir())
	}
	if err := os.RemoveAll(config.OpenShellGatewayDir()); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadDestroyOperation()
	if err != nil {
		t.Fatal(err)
	}
	if !sameDestroyTarget(loaded, manifest) || loaded.Lifecycle != LifecycleDestroying || loaded.DestroyStage != DestroyStageState {
		t.Fatalf("loaded operation = %+v", loaded)
	}
	if err := RemoveDestroyOperation(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(operationPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("operation still exists: %v", err)
	}
}

func TestDestroyOperationRejectsDifferentGatewayIdentity(t *testing.T) {
	manifest := testOwnedManifest(t, runtime.GOOS)
	manifest.Lifecycle = LifecycleDestroying
	manifest.DestroyStage = DestroyStageState
	if err := SaveDestroyOperation(manifest); err != nil {
		t.Fatal(err)
	}

	other := manifest
	other.Name = "nemocua-other"
	if err := SaveDestroyOperation(other); err == nil || !strings.Contains(err.Error(), "different managed gateway") {
		t.Fatalf("conflicting operation error = %v", err)
	}
}

func TestPreflightNewRejectsIncompleteFinalDestruction(t *testing.T) {
	manifest := testOwnedManifest(t, runtime.GOOS)
	manifest.Lifecycle = LifecycleDestroying
	manifest.DestroyStage = DestroyStageState
	if err := SaveDestroyOperation(manifest); err != nil {
		t.Fatal(err)
	}

	err := (&Manager{}).PreflightNew(context.Background(), 18080)
	if err == nil || !strings.Contains(err.Error(), "rerun `nemocua gateway destroy`") {
		t.Fatalf("PreflightNew() error = %v", err)
	}
}

func TestExistingStableLifecycleManifestsStillRoundTrip(t *testing.T) {
	base := testOwnedManifest(t, "darwin")
	for _, lifecycle := range []string{LifecycleProvisioning, LifecycleRunning, LifecycleStopped} {
		manifest := base
		manifest.Lifecycle = lifecycle
		manifest.DestroyStage = ""
		if err := Save(manifest); err != nil {
			t.Fatalf("Save() lifecycle %q error = %v", lifecycle, err)
		}
		loaded, err := Load()
		if err != nil {
			t.Fatalf("Load() lifecycle %q error = %v", lifecycle, err)
		}
		if loaded.Lifecycle != lifecycle || loaded.DestroyStage != "" {
			t.Fatalf("round-trip lifecycle = %q destroy_stage = %q", loaded.Lifecycle, loaded.DestroyStage)
		}
	}
}

func TestNewOwnedPersistsProvisioningManifestBeforeCredentialGeneration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DOCKER_HOST", "unix:///tmp/nemocua-test-docker.sock")
	binDir := filepath.Join(home, "bin")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeBinary := func(name string) string {
		path := filepath.Join(binDir, name)
		if err := os.WriteFile(path, []byte(name), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	runtime := fakeManagedRuntime{cli: writeBinary("openshell"), gateway: writeBinary("openshell-gateway"), supervisor: writeBinary("openshell-sandbox")}
	wantErr := errors.New("simulated credential interruption")
	manager := Manager{
		GOOS: "darwin",
		UID:  501,
		RunCommand: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
			if name == "docker" && reflect.DeepEqual(args, []string{"info", "--format", "{{.Architecture}}"}) {
				return []byte("arm64\n"), nil
			}
			return nil, fmt.Errorf("unexpected command %s %v", name, args)
		},
		ensureCredentials: func(context.Context, Manifest) error { return wantErr },
	}
	inspector := &fakeStateInspector{alive: map[int]bool{}}
	manager.ServiceController = inspector
	manager.ProcessInspector = inspector
	if _, err := manager.NewOwned(context.Background(), runtime); !errors.Is(err, wantErr) {
		t.Fatalf("NewOwned() error = %v", err)
	}
	manifest, err := Load()
	if err != nil {
		t.Fatalf("provisioning manifest was not resumably persisted: %v", err)
	}
	if manifest.SchemaVersion != SchemaVersion || manifest.Lifecycle != LifecycleProvisioning || manifest.DatabasePath == "" || !validHash(manifest.ServiceFileHash) {
		t.Fatalf("provisioning manifest = %+v", manifest)
	}
}

func TestNewOwnedResumesAfterArtifactCreationInterruptions(t *testing.T) {
	for _, failAt := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("artifact-%d", failAt), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("DOCKER_HOST", "unix:///tmp/nemocua-test-docker.sock")
			binDir := filepath.Join(home, "bin")
			if err := os.MkdirAll(binDir, 0o700); err != nil {
				t.Fatal(err)
			}
			writeBinary := func(name string) string {
				path := filepath.Join(binDir, name)
				if err := os.WriteFile(path, []byte(name), 0o700); err != nil {
					t.Fatal(err)
				}
				return path
			}
			runtime := fakeManagedRuntime{cli: writeBinary("openshell"), gateway: writeBinary("openshell-gateway"), supervisor: writeBinary("openshell-sandbox")}
			inspector := &fakeStateInspector{alive: map[int]bool{}, processes: map[int]ProcessState{}}
			manager := Manager{
				GOOS:              "darwin",
				UID:               501,
				ServiceController: inspector,
				ProcessInspector:  inspector,
				ensureCredentials: func(context.Context, Manifest) error { return nil },
				RunCommand: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
					if name == "docker" && reflect.DeepEqual(args, []string{"info", "--format", "{{.Architecture}}"}) {
						return []byte("arm64\n"), nil
					}
					if name == "launchctl" {
						return nil, nil
					}
					return nil, fmt.Errorf("unexpected command %s %v", name, args)
				},
			}
			writes := 0
			interruption := errors.New("simulated artifact interruption")
			manager.writeArtifact = func(path string, data []byte, mode os.FileMode) error {
				writes++
				if writes == failAt {
					return interruption
				}
				return AtomicWrite(path, data, mode)
			}

			if _, err := manager.NewOwned(context.Background(), runtime); !errors.Is(err, interruption) {
				t.Fatalf("NewOwned() error = %v, want artifact interruption", err)
			}
			manifest, err := Load()
			if err != nil {
				t.Fatalf("Load() after interruption = %v", err)
			}
			if manifest.Lifecycle != LifecycleProvisioning {
				t.Fatalf("lifecycle = %q, want provisioning", manifest.Lifecycle)
			}

			manager.writeArtifact = AtomicWrite
			if err := manager.Start(context.Background(), &manifest); err != nil {
				t.Fatalf("Start() resume error = %v", err)
			}
			persisted, err := Load()
			if err != nil {
				t.Fatalf("Load() after resume = %v", err)
			}
			if persisted.Lifecycle != LifecycleRunning {
				t.Fatalf("lifecycle after resume = %q, want running", persisted.Lifecycle)
			}
			for path, want := range map[string]string{
				persisted.ConfigPath:  persisted.ConfigHash,
				persisted.EnvPath:     persisted.EnvHash,
				persisted.ServiceFile: persisted.ServiceFileHash,
			} {
				if got, err := HashFile(path); err != nil || got != want {
					t.Fatalf("artifact %s hash = %q, want %q, error = %v", path, got, want, err)
				}
			}
		})
	}
}

func TestSaveNewDoesNotReplaceExistingManifest(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	replacement := manifest
	replacement.RegistrationCreated = true
	if err := SaveNew(replacement); !errors.Is(err, os.ErrExist) {
		t.Fatalf("SaveNew() error = %v, want existing-manifest refusal", err)
	}
	persisted, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if persisted.RegistrationCreated {
		t.Fatal("SaveNew() replaced the existing manifest")
	}
}

func TestPreflightNewRefusesManifestlessGatewayStateWithoutMutation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, err := canonicalGatewayRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(root, "gateway.toml")
	if err := os.WriteFile(stale, []byte("preserve-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	mutated := false
	inspector := &fakeStateInspector{alive: map[int]bool{}}
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		mutated = true
		return nil, nil
	}}
	err = manager.PreflightNew(context.Background(), 8080)
	if err == nil || !strings.Contains(err.Error(), "without a manifest") {
		t.Fatalf("PreflightNew() error = %v", err)
	}
	data, readErr := os.ReadFile(stale)
	if mutated || readErr != nil || string(data) != "preserve-me" {
		t.Fatalf("manifestless state changed: mutated=%v data=%q err=%v", mutated, data, readErr)
	}
}

func serviceStateForManifest(manifest Manifest, pid int) ServiceState {
	return ServiceState{Manager: manifest.ServiceManager, Identity: manifest.ServiceIdentity, UID: 501, Loaded: true, Running: true, PID: pid, Program: manifest.GatewayBinary, ServiceFile: manifest.ServiceFile, Environment: expectedServiceEnvironment(manifest, manifest.DatabasePath)}
}

func TestDeterministicServiceIdentityUsesGatewayRootHash(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	want := manifest.ServiceIdentity
	if got := deterministicServiceIdentity("launchd", manifest.GatewayRootHash); got != want {
		t.Fatalf("identity for gateway root hash = %q, want %q", got, want)
	}
	otherHash := hashString(filepath.Join(filepath.Dir(config.OpenShellGatewayDir()), "other-gateway"))
	if got := deterministicServiceIdentity("launchd", otherHash); got == want {
		t.Fatalf("different gateway roots produced identity %q", got)
	}
}

func TestParseLaunchctlPrintCapturesProgramPIDAndEnvironment(t *testing.T) {
	raw := `path = /Users/test/Library/LaunchAgents/com.nvidia.nemocua.openshell.test.plist
state = running
program = /Users/test/.nemocua/openshell/openshell-gateway
environment = {
	DOCKER_HOST => unix:///tmp/docker.sock
	OPENSHELL_DB_URL => sqlite:/Users/test/.nemocua/openshell/gateway/data/openshell.db
}
pid = 1234
`
	state := parseLaunchctlPrint("com.nvidia.nemocua.openshell.test", raw)
	if !state.Loaded || !state.Running || state.PID != 1234 || state.Program != "/Users/test/.nemocua/openshell/openshell-gateway" {
		t.Fatalf("parsed launchd state = %+v", state)
	}
	if state.Environment["DOCKER_HOST"] != "unix:///tmp/docker.sock" || !strings.HasPrefix(state.Environment["OPENSHELL_DB_URL"], "sqlite:") {
		t.Fatalf("parsed launchd environment = %#v", state.Environment)
	}
}

func TestParseSystemctlShowPreservesQuotedPathsAndEnvironment(t *testing.T) {
	raw := `LoadState=loaded
ActiveState=active
MainPID=1234
FragmentPath=/home/test/.config/systemd/user/gateway.service
ExecStart={ path="/home/test/Open Shell/openshell-gateway" ; argv[]="/home/test/Open Shell/openshell-gateway" ; }
Environment="DOCKER_HOST=unix:///tmp/docker socket" "OPENSHELL_GATEWAY_CONFIG=/home/test/Open Shell/gateway\"config" OPENSHELL_DB_URL="sqlite:/home/test/Open Shell/openshell.db" CACHE_DIR=/home/test/cache\x20dir
`
	state := parseSystemctlShow("gateway.service", raw)
	if state.Program != `/home/test/Open Shell/openshell-gateway` {
		t.Fatalf("parsed systemd program = %q", state.Program)
	}
	wantEnvironment := map[string]string{
		"DOCKER_HOST":              "unix:///tmp/docker socket",
		"OPENSHELL_GATEWAY_CONFIG": `/home/test/Open Shell/gateway"config`,
		"OPENSHELL_DB_URL":         "sqlite:/home/test/Open Shell/openshell.db",
		"CACHE_DIR":                "/home/test/cache dir",
	}
	if !reflect.DeepEqual(state.Environment, wantEnvironment) {
		t.Fatalf("parsed systemd environment = %#v, want %#v", state.Environment, wantEnvironment)
	}
}

func TestLaunchdInventoryIncludesUnloadedManagedDefinition(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	link := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", manifest.ServiceIdentity+".plist")
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(manifest.ServiceFile, link); err != nil {
		t.Fatal(err)
	}
	inspector := systemStateInspector{goos: "darwin", run: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
		if name != "launchctl" || !reflect.DeepEqual(args, []string{"list"}) {
			t.Fatalf("unexpected command: %s %v", name, args)
		}
		return []byte("PID Status Label\n"), nil
	}}
	services, err := inspector.Services(context.Background(), "launchd", 501)
	if err != nil {
		t.Fatal(err)
	}
	if len(services) != 1 {
		t.Fatalf("services = %#v", services)
	}
	got := services[0]
	if got.Loaded || got.Running || got.Identity != manifest.ServiceIdentity || got.Program != manifest.GatewayBinary || got.Environment["OPENSHELL_DB_URL"] != "sqlite:"+manifest.DatabasePath {
		t.Fatalf("unloaded launchd definition = %+v", got)
	}
}

func TestSystemdInventoryFallsBackOnlyWhenUserManagerIsUnavailable(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	unavailable := systemStateInspector{goos: "linux", run: func(context.Context, string, []string, []string) ([]byte, error) {
		return nil, errors.New("Failed to connect to bus: No medium found")
	}}
	services, err := unavailable.Services(context.Background(), "systemd-user", 1000)
	if err != nil || len(services) != 0 {
		t.Fatalf("unavailable systemd inventory = %#v, %v", services, err)
	}

	broken := systemStateInspector{goos: "linux", run: func(context.Context, string, []string, []string) ([]byte, error) {
		return nil, errors.New("permission denied")
	}}
	if _, err := broken.Services(context.Background(), "systemd-user", 1000); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("unexpected systemd failure was treated as unavailable: %v", err)
	}
}

func TestPrepareMigratesVerifiedLegacyServiceBeforeWritingSchema2(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	root, err := canonicalGatewayRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	legacyIdentity := "com.nvidia.nemocua.openshell.legacy123456"
	legacyFile := filepath.Join(root, "service", legacyIdentity+".plist")
	if err := os.WriteFile(legacyFile, []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacyLink := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", legacyIdentity+".plist")
	if err := os.MkdirAll(filepath.Dir(legacyLink), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(legacyFile, legacyLink); err != nil {
		t.Fatal(err)
	}
	manifest.SchemaVersion = LegacySchemaVersion
	manifest.ServiceIdentity = legacyIdentity
	manifest.ServiceFile = legacyFile
	manifest.ServiceFileHash = ""
	manifest.DatabasePath = ""
	manifest.GatewayRootHash = ""
	manifest.Lifecycle = LifecycleRunning
	databasePath := filepath.Join(manifest.DataDir, "openshell.db")
	state := ServiceState{Manager: "launchd", Identity: legacyIdentity, UID: 501, Loaded: true, Running: true, PID: 5101, Program: manifest.GatewayBinary, ServiceFile: legacyFile, Environment: expectedServiceEnvironment(manifest, databasePath)}
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{5101}, listeners: []int{5101}, alive: map[int]bool{5101: true}}
	stopCalls := 0
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
		stopCalls++
		if name != "launchctl" || strings.Join(args, " ") != "bootout gui/501/"+legacyIdentity {
			t.Fatalf("unexpected migration command: %s %s", name, strings.Join(args, " "))
		}
		inspector.services = nil
		inspector.users = nil
		inspector.alive[5101] = false
		inspector.listeners = nil
		return nil, nil
	}}
	if err := manager.Prepare(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if stopCalls != 1 || manifest.SchemaVersion != SchemaVersion || manifest.Lifecycle != LifecycleStopped {
		t.Fatalf("migration result: calls=%d manifest=%+v", stopCalls, manifest)
	}
	if manifest.ServiceIdentity == legacyIdentity || manifest.ServiceIdentity != deterministicServiceIdentity("launchd", manifest.GatewayRootHash) {
		t.Fatalf("migrated identity = %q", manifest.ServiceIdentity)
	}
	if manifest.DatabasePath != databasePath || !validHash(manifest.ServiceFileHash) {
		t.Fatalf("migrated database/service hash = %q/%q", manifest.DatabasePath, manifest.ServiceFileHash)
	}
	if _, err := os.Lstat(legacyLink); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy service link remains: %v", err)
	}
}

func TestFailedLegacyShutdownLeavesSchema1ManifestAndDatabaseIntact(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	databasePath := filepath.Join(manifest.DataDir, "openshell.db")
	if err := os.MkdirAll(manifest.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(databasePath, []byte("sandbox-state"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacyIdentity := "com.nvidia.nemocua.openshell.legacyfailed"
	manifest.SchemaVersion = LegacySchemaVersion
	manifest.ServiceIdentity = legacyIdentity
	manifest.ServiceFileHash = ""
	manifest.DatabasePath = ""
	manifest.GatewayRootHash = ""
	manifest.Lifecycle = LifecycleRunning
	state := serviceStateForManifest(manifest, 6101)
	state.Identity = legacyIdentity
	state.Environment = expectedServiceEnvironment(manifest, databasePath)
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{6101}, listeners: []int{6101}, alive: map[int]bool{6101: true}}
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, StopTimeout: 2 * time.Millisecond, PollInterval: time.Millisecond, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		return nil, nil
	}}
	err := manager.Prepare(context.Background(), &manifest)
	if err == nil || !strings.Contains(err.Error(), "did not release") {
		t.Fatalf("Prepare() error = %v", err)
	}
	if manifest.SchemaVersion != LegacySchemaVersion || manifest.Lifecycle != LifecycleRunning {
		t.Fatalf("failed migration changed manifest: %+v", manifest)
	}
	data, readErr := os.ReadFile(databasePath)
	if readErr != nil || string(data) != "sandbox-state" {
		t.Fatalf("database changed: %q, %v", data, readErr)
	}
}

func TestPrepareForeignDatabaseUserFailsBeforeServiceMutation(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	nemoclaw := serviceStateForManifest(manifest, 6201)
	nemoclaw.Identity = "com.nvidia.nemoclaw.openshell"
	inspector := &fakeStateInspector{services: []ServiceState{nemoclaw}, users: []int{6201}, alive: map[int]bool{6201: true}}
	mutated := false
	manager := Manager{GOOS: "darwin", ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		mutated = true
		return nil, nil
	}}
	err := manager.Prepare(context.Background(), &manifest)
	if err == nil || !strings.Contains(err.Error(), "ownership is unverifiable") {
		t.Fatalf("Prepare() error = %v", err)
	}
	if mutated {
		t.Fatal("foreign database user caused a service mutation")
	}
}

func TestPrepareForeignListenerFailsBeforeServiceMutation(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	inspector := &fakeStateInspector{listeners: []int{6301}, alive: map[int]bool{6301: true}}
	mutated := false
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		mutated = true
		return nil, nil
	}}
	err := manager.Prepare(context.Background(), &manifest)
	if err == nil || !strings.Contains(err.Error(), "port 8080 is used by unverifiable PID 6301") {
		t.Fatalf("Prepare() error = %v", err)
	}
	if mutated {
		t.Fatal("foreign listener caused a service mutation")
	}
}

func TestPrepareRejectsServiceOwnedByDifferentUID(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	state := serviceStateForManifest(manifest, 6351)
	state.UID = 777
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{6351}, listeners: []int{6351}, alive: map[int]bool{6351: true}}
	mutated := false
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		mutated = true
		return nil, nil
	}}
	err := manager.Prepare(context.Background(), &manifest)
	if err == nil || !strings.Contains(err.Error(), "ownership is unverifiable") {
		t.Fatalf("Prepare() error = %v", err)
	}
	if mutated {
		t.Fatal("different-UID service caused a service mutation")
	}
}

func TestPrepareStopsAllVerifiedLegacyServicesBeforeAllowingStart(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	one := serviceStateForManifest(manifest, 6401)
	one.Identity = "com.nvidia.nemocua.openshell.legacyone"
	two := serviceStateForManifest(manifest, 6402)
	two.Identity = "com.nvidia.nemocua.openshell.legacytwo"
	inspector := &fakeStateInspector{services: []ServiceState{one, two}, users: []int{6401, 6402}, alive: map[int]bool{6401: true, 6402: true}}
	var stopped []string
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(_ context.Context, _ string, args, _ []string) ([]byte, error) {
		identity := strings.TrimPrefix(args[len(args)-1], "gui/501/")
		stopped = append(stopped, identity)
		var remaining []ServiceState
		var users []int
		for _, service := range inspector.services {
			if service.Identity == identity {
				inspector.alive[service.PID] = false
				continue
			}
			remaining = append(remaining, service)
			users = append(users, service.PID)
		}
		inspector.services, inspector.users = remaining, users
		return nil, nil
	}}
	if err := manager.Prepare(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	want := []string{one.Identity, two.Identity}
	if !reflect.DeepEqual(stopped, want) {
		t.Fatalf("stopped services = %#v, want %#v", stopped, want)
	}
}

func TestStopDoesNotPersistStoppedWhileProcessOrDatabaseLingers(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleRunning
	state := serviceStateForManifest(manifest, 7301)
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{7301}, listeners: []int{7301}, alive: map[int]bool{7301: true}}
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, StopTimeout: 2 * time.Millisecond, PollInterval: time.Millisecond, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		return nil, nil
	}}
	err := manager.Stop(context.Background(), &manifest)
	if err == nil || !strings.Contains(err.Error(), "did not release") {
		t.Fatalf("Stop() error = %v", err)
	}
	if manifest.Lifecycle != LifecycleStopping {
		t.Fatalf("lifecycle = %q, want stopping after incomplete stop", manifest.Lifecycle)
	}
}

func TestStopDoesNotSucceedWhenForeignDatabaseUserAppearsAfterPreflight(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleRunning
	state := serviceStateForManifest(manifest, 7321)
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{state.PID}, listeners: []int{state.PID}, alive: map[int]bool{state.PID: true}}
	manager := Manager{
		GOOS:              "darwin",
		UID:               501,
		ServiceController: inspector,
		ProcessInspector:  inspector,
		StopTimeout:       2 * time.Millisecond,
		PollInterval:      time.Millisecond,
		RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
			// Ownership preflight has completed. Simulate the managed process
			// releasing everything while an unrelated process opens the database.
			inspector.services = nil
			inspector.alive[state.PID] = false
			inspector.listeners = nil
			inspector.users = []int{7399}
			return nil, nil
		},
	}

	err := manager.Stop(context.Background(), &manifest)
	if err == nil || !strings.Contains(err.Error(), "did not release PID, port, and database") {
		t.Fatalf("Stop() error = %v, want incomplete-stop error", err)
	}
	if manifest.Lifecycle != LifecycleStopping {
		t.Fatalf("lifecycle = %q, want stopping after foreign database acquisition", manifest.Lifecycle)
	}
}

func TestStopObservedServiceWaitsForAllDatabaseUsersToRelease(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	state := serviceStateForManifest(manifest, 7341)
	inspector := &fakeStateInspector{
		services:    []ServiceState{state},
		userResults: [][]int{{7399}, nil},
		listeners:   []int{state.PID},
		alive:       map[int]bool{state.PID: true},
	}
	manager := Manager{
		GOOS:              "darwin",
		UID:               501,
		ServiceController: inspector,
		ProcessInspector:  inspector,
		StopTimeout:       100 * time.Millisecond,
		PollInterval:      time.Millisecond,
		RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
			inspector.services = nil
			inspector.alive[state.PID] = false
			inspector.listeners = nil
			return nil, nil
		},
	}

	if err := manager.stopObservedService(context.Background(), state, manifest.DatabasePath, manifest.Port, nil); err != nil {
		t.Fatalf("stopObservedService() error = %v", err)
	}
	if len(inspector.userResults) != 0 {
		t.Fatal("stop completed before the foreign database user released the database")
	}
}

func TestVerifyStoppedBlocksStateRemovalWhileDatabaseRemainsOpen(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	inspector := &fakeStateInspector{users: []int{7351}, alive: map[int]bool{7351: true}}
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector}
	err := manager.VerifyStopped(context.Background(), manifest)
	if err == nil || !strings.Contains(err.Error(), "database remains in use by PID(s) 7351") {
		t.Fatalf("VerifyStopped() error = %v", err)
	}
}

func TestRemoveServiceAcceptsUnloadedInstalledDefinitionThenRemovesLink(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleDestroying
	manifest.DestroyStage = DestroyStageService
	state := serviceStateForManifest(manifest, 0)
	state.Loaded = false
	state.Running = false
	link := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", filepath.Base(manifest.ServiceFile))
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(manifest.ServiceFile, link); err != nil {
		t.Fatal(err)
	}
	inspector := &fakeStateInspector{services: []ServiceState{state}, alive: map[int]bool{}, processes: map[int]ProcessState{}}
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		t.Fatal("an unloaded launchd definition must not be stopped again")
		return nil, nil
	}}

	if err := manager.RemoveService(context.Background(), manifest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("installed service link still exists: %v", err)
	}
}

func TestVerifyStoppedStillRejectsLoadedService(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	state := serviceStateForManifest(manifest, 7531)
	inspector := &fakeStateInspector{services: []ServiceState{state}, alive: map[int]bool{state.PID: true}, processes: map[int]ProcessState{}}
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector}
	if err := manager.VerifyStopped(context.Background(), manifest); err == nil || !strings.Contains(err.Error(), "still loaded") {
		t.Fatalf("VerifyStopped() error = %v", err)
	}
}

func TestStartRunningDeterministicServiceIsIdempotent(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleRunning
	state := serviceStateForManifest(manifest, 7401)
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{7401}, listeners: []int{7401}, alive: map[int]bool{7401: true}}
	called := false
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		called = true
		return nil, nil
	}}
	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("double start invoked launchctl")
	}
}

func TestStartPersistsStartingBeforeServiceMutation(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("simulated launch interruption")
	inspector := &fakeStateInspector{alive: map[int]bool{}}
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		persisted, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if persisted.Lifecycle != LifecycleStarting {
			t.Fatalf("persisted lifecycle before launch = %q, want starting", persisted.Lifecycle)
		}
		return nil, wantErr
	}}
	if err := manager.Start(context.Background(), &manifest); !errors.Is(err, wantErr) {
		t.Fatalf("Start() error = %v", err)
	}
	persisted, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Lifecycle != LifecycleStarting {
		t.Fatalf("persisted lifecycle after interrupted launch = %q, want starting", persisted.Lifecycle)
	}
}

func TestStartResumesStartingWithRunningServiceWithoutDuplicateLaunch(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleStarting
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	state := serviceStateForManifest(manifest, 7411)
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{state.PID}, listeners: []int{state.PID}, alive: map[int]bool{state.PID: true}}
	called := false
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		called = true
		return nil, nil
	}}
	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if called || manifest.Lifecycle != LifecycleRunning {
		t.Fatalf("duplicate launch=%v lifecycle=%q", called, manifest.Lifecycle)
	}
}

func TestStartResumesStartingWithStoppedServiceUsingOneLaunch(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleStarting
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	inspector := &fakeStateInspector{alive: map[int]bool{}}
	launches := 0
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		launches++
		return nil, nil
	}}
	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if launches != 1 || manifest.Lifecycle != LifecycleRunning {
		t.Fatalf("resume launches=%d lifecycle=%q", launches, manifest.Lifecycle)
	}
}

func TestStopPersistsStoppingBeforeServiceMutationAndResumes(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleRunning
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	state := serviceStateForManifest(manifest, 7421)
	inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{state.PID}, listeners: []int{state.PID}, alive: map[int]bool{state.PID: true}}
	wantErr := errors.New("simulated stop interruption")
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
		persisted, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if persisted.Lifecycle != LifecycleStopping {
			t.Fatalf("persisted lifecycle before stop = %q, want stopping", persisted.Lifecycle)
		}
		inspector.services, inspector.users, inspector.listeners = nil, nil, nil
		inspector.alive[state.PID] = false
		return nil, wantErr
	}}
	if err := manager.Stop(context.Background(), &manifest); !errors.Is(err, wantErr) {
		t.Fatalf("Stop() error = %v", err)
	}
	persisted, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Lifecycle != LifecycleStopping {
		t.Fatalf("persisted lifecycle after interrupted stop = %q, want stopping", persisted.Lifecycle)
	}

	manager.RunCommand = func(context.Context, string, []string, []string) ([]byte, error) {
		t.Fatal("resuming an already stopped service must not terminate it again")
		return nil, nil
	}
	if err := manager.Stop(context.Background(), &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Lifecycle != LifecycleStopped {
		t.Fatalf("resumed lifecycle = %q, want stopped", persisted.Lifecycle)
	}
}

func TestStartRunningManifestWithMissingServiceRestarts(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleRunning
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	inspector := &fakeStateInspector{alive: map[int]bool{}}
	var got []string
	manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
		persisted, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if persisted.Lifecycle != LifecycleStarting {
			t.Fatalf("persisted lifecycle before restart = %q, want starting", persisted.Lifecycle)
		}
		got = append([]string{name}, args...)
		return nil, nil
	}}
	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	want := []string{"launchctl", "bootstrap", "gui/501", filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", filepath.Base(manifest.ServiceFile))}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("restart command = %#v, want %#v", got, want)
	}
}

func TestStartAndStopRejectOppositeInterruptedTransitions(t *testing.T) {
	tests := []struct {
		name      string
		lifecycle string
		operation func(*Manager, *Manifest) error
		want      string
	}{
		{name: "start while stopping", lifecycle: LifecycleStopping, operation: func(m *Manager, v *Manifest) error { return m.Start(context.Background(), v) }, want: "gateway stop"},
		{name: "stop while starting", lifecycle: LifecycleStarting, operation: func(m *Manager, v *Manifest) error { return m.Stop(context.Background(), v) }, want: "gateway start"},
		{name: "start while destroying", lifecycle: LifecycleDestroying, operation: func(m *Manager, v *Manifest) error { return m.Start(context.Background(), v) }, want: "gateway destroy"},
		{name: "stop while destroying", lifecycle: LifecycleDestroying, operation: func(m *Manager, v *Manifest) error { return m.Stop(context.Background(), v) }, want: "gateway destroy"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			manifest := testOwnedManifest(t, "darwin")
			manifest.Lifecycle = tc.lifecycle
			if tc.lifecycle == LifecycleDestroying {
				manifest.DestroyStage = DestroyStageSandboxes
			}
			mutated := false
			manager := Manager{RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
				mutated = true
				return nil, nil
			}}
			err := tc.operation(&manager, &manifest)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("operation error = %v, want recovery %q", err, tc.want)
			}
			if mutated {
				t.Fatal("opposite interrupted transition mutated the service")
			}
		})
	}
}

func TestInterruptedStandaloneStartAdoptsExactlyOneOwnedProcess(t *testing.T) {
	manifest := testOwnedManifest(t, "linux")
	manifest.Lifecycle = LifecycleStarting
	definitionManager := Manager{GOOS: "linux", UID: 501}
	definitionManager.defaults()
	if err := definitionManager.writeStandaloneDefinition(&manifest); err != nil {
		t.Fatal(err)
	}
	manifest.ProcessID = 0
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}

	pid := 7501
	process := ProcessState{PID: pid, UID: 501, Executable: manifest.GatewayBinary, Environment: expectedServiceEnvironment(manifest, manifest.DatabasePath)}
	inspector := &fakeStateInspector{users: []int{pid}, listeners: []int{pid}, alive: map[int]bool{pid: true}, processes: map[int]ProcessState{pid: process}}
	manager := Manager{
		GOOS:              "linux",
		UID:               501,
		ServiceController: inspector,
		ProcessInspector:  inspector,
		ensureCredentials: func(context.Context, Manifest) error { return nil },
		launchStandaloneProcess: func(*Manifest) (int, error) {
			t.Fatal("an adopted standalone process must not be launched again")
			return 0, nil
		},
	}
	if err := manager.Start(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ProcessID != pid || manifest.Lifecycle != LifecycleRunning {
		t.Fatalf("adopted manifest = %+v", manifest)
	}
	persisted, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if persisted.ProcessID != pid || persisted.Lifecycle != LifecycleRunning {
		t.Fatalf("persisted adopted manifest = %+v", persisted)
	}
}

func TestDestroyInventoryAdoptsInterruptedStandaloneLaunchWithoutChangingIntent(t *testing.T) {
	manifest := testOwnedManifest(t, "linux")
	manifest.Lifecycle = LifecycleDestroying
	manifest.DestroyStage = DestroyStageSandboxes
	definitionManager := Manager{GOOS: "linux", UID: 501}
	definitionManager.defaults()
	if err := definitionManager.writeStandaloneDefinition(&manifest); err != nil {
		t.Fatal(err)
	}
	manifest.ProcessID = 0
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}

	pid := 7506
	process := ProcessState{PID: pid, UID: 501, Executable: manifest.GatewayBinary, Environment: expectedServiceEnvironment(manifest, manifest.DatabasePath)}
	inspector := &fakeStateInspector{users: []int{pid}, listeners: []int{pid}, alive: map[int]bool{pid: true}, processes: map[int]ProcessState{pid: process}}
	manager := Manager{
		GOOS:              "linux",
		UID:               501,
		ServiceController: inspector,
		ProcessInspector:  inspector,
		ensureCredentials: func(context.Context, Manifest) error { return nil },
		launchStandaloneProcess: func(*Manifest) (int, error) {
			t.Fatal("destroy resume must adopt rather than duplicate the standalone process")
			return 0, nil
		},
	}
	if actual, diagnostic := manager.Observe(context.Background(), manifest); actual != LifecycleRunning || !strings.Contains(diagnostic, "destruction is incomplete") {
		t.Fatalf("Observe() = (%q, %q)", actual, diagnostic)
	}
	if err := manager.StartForDestroy(context.Background(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.ProcessID != pid || manifest.Lifecycle != LifecycleDestroying || manifest.DestroyStage != DestroyStageSandboxes {
		t.Fatalf("destroy adoption changed durable intent: %+v", manifest)
	}
}

func TestInterruptedStandaloneStartRejectsUnsafeAdoptionCandidates(t *testing.T) {
	tests := []struct {
		name      string
		users     []int
		listeners []int
		processes map[int]ProcessState
	}{
		{name: "missing listener", users: []int{7511}, processes: map[int]ProcessState{}},
		{name: "foreign process", users: []int{7512}, listeners: []int{7512}, processes: map[int]ProcessState{7512: {PID: 7512, UID: 999, Executable: "/foreign", Environment: map[string]string{}}}},
		{name: "ambiguous processes", users: []int{7513, 7514}, listeners: []int{7513, 7514}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			manifest := testOwnedManifest(t, "linux")
			manifest.Lifecycle = LifecycleStarting
			definitionManager := Manager{GOOS: "linux", UID: 501}
			definitionManager.defaults()
			if err := definitionManager.writeStandaloneDefinition(&manifest); err != nil {
				t.Fatal(err)
			}
			manifest.ProcessID = 0
			if tc.processes == nil {
				tc.processes = map[int]ProcessState{}
				for _, pid := range tc.users {
					tc.processes[pid] = ProcessState{PID: pid, UID: 501, Executable: manifest.GatewayBinary, Environment: expectedServiceEnvironment(manifest, manifest.DatabasePath)}
				}
			}
			inspector := &fakeStateInspector{users: tc.users, listeners: tc.listeners, alive: map[int]bool{}, processes: tc.processes}
			launched := false
			manager := Manager{GOOS: "linux", UID: 501, ServiceController: inspector, ProcessInspector: inspector, launchStandaloneProcess: func(*Manifest) (int, error) {
				launched = true
				return 0, nil
			}}
			err := manager.Start(context.Background(), &manifest)
			if err == nil || !strings.Contains(err.Error(), "cannot safely recover") {
				t.Fatalf("Start() error = %v", err)
			}
			if launched || manifest.ProcessID != 0 {
				t.Fatalf("unsafe candidate launched=%v process_id=%d", launched, manifest.ProcessID)
			}
		})
	}
}

func TestStandaloneFallbackPersistsIdentityBeforeLaunching(t *testing.T) {
	manifest := testOwnedManifest(t, "linux")
	manifest.Lifecycle = LifecycleStopped
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("simulated post-launch interruption")
	inspector := &fakeStateInspector{alive: map[int]bool{}, processes: map[int]ProcessState{}}
	manager := Manager{
		GOOS:              "linux",
		UID:               501,
		ServiceController: inspector,
		ProcessInspector:  inspector,
		ensureCredentials: func(context.Context, Manifest) error { return nil },
		RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
			return nil, errors.New("user systemd unavailable")
		},
	}
	manager.launchStandaloneProcess = func(*Manifest) (int, error) {
		persisted, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if persisted.Lifecycle != LifecycleStarting || persisted.ServiceManager != "standalone" || persisted.ProcessID != 0 {
			t.Fatalf("pre-launch manifest = %+v", persisted)
		}
		return 0, wantErr
	}
	if err := manager.Start(context.Background(), &manifest); !errors.Is(err, wantErr) {
		t.Fatalf("Start() error = %v", err)
	}
}

func TestStandaloneFallbackSaveFailurePreservesLoadablePreviousIdentity(t *testing.T) {
	manifest := testOwnedManifest(t, "linux")
	manifest.Lifecycle = LifecycleStopped
	originalServiceFile := manifest.ServiceFile
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("simulated fallback manifest save failure")
	inspector := &fakeStateInspector{alive: map[int]bool{}, processes: map[int]ProcessState{}}
	launched := false
	manager := Manager{
		GOOS:              "linux",
		UID:               501,
		ServiceController: inspector,
		ProcessInspector:  inspector,
		ensureCredentials: func(context.Context, Manifest) error { return nil },
		RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
			return nil, errors.New("user systemd unavailable")
		},
		launchStandaloneProcess: func(*Manifest) (int, error) {
			launched = true
			return 0, nil
		},
	}
	manager.saveManifest = func(value Manifest) error {
		if value.ServiceManager == "standalone" {
			return wantErr
		}
		return Save(value)
	}
	if err := manager.Start(context.Background(), &manifest); !errors.Is(err, wantErr) {
		t.Fatalf("Start() error = %v", err)
	}
	if launched {
		t.Fatal("standalone process launched before fallback identity was durable")
	}
	persisted, err := Load()
	if err != nil {
		t.Fatalf("previous manifest no longer loads: %v", err)
	}
	if persisted.Lifecycle != LifecycleStarting || persisted.ServiceManager != "systemd-user" || persisted.ServiceFile != originalServiceFile {
		t.Fatalf("previous durable identity = %+v", persisted)
	}
	if _, err := os.Stat(originalServiceFile); err != nil {
		t.Fatalf("previous recorded service definition was removed: %v", err)
	}
}

func TestStartAndStopFinalSaveFailuresRetainTransitionalIntent(t *testing.T) {
	t.Run("start", func(t *testing.T) {
		manifest := testOwnedManifest(t, "darwin")
		manifest.Lifecycle = LifecycleStopped
		if err := Save(manifest); err != nil {
			t.Fatal(err)
		}
		inspector := &fakeStateInspector{alive: map[int]bool{}}
		manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, ensureCredentials: func(context.Context, Manifest) error { return nil }, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) { return nil, nil }}
		manager.saveManifest = func(value Manifest) error {
			if value.Lifecycle == LifecycleRunning {
				return errors.New("simulated final save failure")
			}
			return Save(value)
		}
		if err := manager.Start(context.Background(), &manifest); err == nil || !strings.Contains(err.Error(), "final save failure") {
			t.Fatalf("Start() error = %v", err)
		}
		persisted, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if persisted.Lifecycle != LifecycleStarting {
			t.Fatalf("persisted lifecycle = %q, want starting", persisted.Lifecycle)
		}
	})

	t.Run("stop", func(t *testing.T) {
		manifest := testOwnedManifest(t, "darwin")
		manifest.Lifecycle = LifecycleRunning
		if err := Save(manifest); err != nil {
			t.Fatal(err)
		}
		state := serviceStateForManifest(manifest, 7521)
		inspector := &fakeStateInspector{services: []ServiceState{state}, users: []int{state.PID}, listeners: []int{state.PID}, alive: map[int]bool{state.PID: true}}
		manager := Manager{GOOS: "darwin", UID: 501, ServiceController: inspector, ProcessInspector: inspector, RunCommand: func(context.Context, string, []string, []string) ([]byte, error) {
			inspector.services, inspector.users, inspector.listeners = nil, nil, nil
			inspector.alive[state.PID] = false
			return nil, nil
		}}
		manager.saveManifest = func(value Manifest) error {
			if value.Lifecycle == LifecycleStopped {
				return errors.New("simulated final save failure")
			}
			return Save(value)
		}
		if err := manager.Stop(context.Background(), &manifest); err == nil || !strings.Contains(err.Error(), "final save failure") {
			t.Fatalf("Stop() error = %v", err)
		}
		persisted, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if persisted.Lifecycle != LifecycleStopping {
			t.Fatalf("persisted lifecycle = %q, want stopping", persisted.Lifecycle)
		}
	})
}

func TestStartRefusesProvisioningRendererDrift(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")
	manifest.Lifecycle = LifecycleProvisioning
	oldServiceFile := manifest.ServiceFile
	if err := os.Remove(manifest.ConfigPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(manifest.EnvPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(oldServiceFile); err != nil {
		t.Fatal(err)
	}
	manifest.ConfigHash = ""
	manifest.EnvHash = ""
	manifest.ServiceManager = ""
	manifest.ServiceIdentity = ""
	manifest.ServiceFile = ""
	manifest.ServiceFileHash = ""
	planner := Manager{GOOS: "darwin"}
	planner.defaults()
	planned, err := planner.planProvisioning(manifest)
	if err != nil {
		t.Fatal(err)
	}
	manifest = planned.Manifest
	if err := planner.materializeProvisioning(planned); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(manifest.ServiceFile)
	if err != nil {
		t.Fatal(err)
	}
	stale := bytes.ReplaceAll(data, []byte("<true/>"), []byte("<true></true>"))
	if bytes.Equal(stale, data) {
		t.Fatal("test service definition did not contain canonical plist booleans")
	}
	if err := os.WriteFile(manifest.ServiceFile, stale, 0o600); err != nil {
		t.Fatal(err)
	}
	manifest.ServiceFileHash, err = HashFile(manifest.ServiceFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}

	inspector := &fakeStateInspector{alive: map[int]bool{}}
	manager := Manager{
		GOOS:              "darwin",
		UID:               501,
		ServiceController: inspector,
		ProcessInspector:  inspector,
		ensureCredentials: func(context.Context, Manifest) error { return nil },
		RunCommand:        func(context.Context, string, []string, []string) ([]byte, error) { return nil, nil },
	}
	err = manager.Start(context.Background(), &manifest)
	if err == nil || !strings.Contains(err.Error(), "recorded provisioning service hash changed") {
		t.Fatalf("Start() error = %v, want renderer drift refusal", err)
	}
	retained, err := os.ReadFile(manifest.ServiceFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(retained, stale) {
		t.Fatal("renderer drift refusal overwrote the recorded provisioning artifact")
	}
}

func TestRenderTOMLUsesAuthenticatedV0106Contract(t *testing.T) {
	root := filepath.Join(t.TempDir(), "gateway")
	v := Manifest{Name: "nemocua-test", Port: 8080, TLSDir: filepath.Join(root, "tls"), JWTDir: filepath.Join(root, "tls", "jwt"), SupervisorBinary: filepath.Join(root, "openshell-sandbox"), SupervisorImage: SupervisorImage}
	got := renderTOML(v)
	for _, want := range []string{"disable_tls = false", "require_client_auth = true", "allow_unauthenticated_users = false", "ttl_secs = 0", `grpc_endpoint = "https://host.openshell.internal:8080"`, SupervisorImage} {
		if !strings.Contains(got, want) {
			t.Fatalf("gateway TOML missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "PRIVATE KEY") {
		t.Fatal("gateway TOML must contain paths, not JWT private material")
	}
}

func TestRenderEnvAllowsAuthenticatedSandboxCallbacks(t *testing.T) {
	v := Manifest{DockerHost: "unix:///var/run/docker.sock", ConfigPath: "/tmp/gateway.toml", Port: 8080, DataDir: "/tmp/data"}
	got, err := renderEnv(v)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "OPENSHELL_BIND_ADDRESS=\"0.0.0.0\"\n") || !strings.Contains(got, "DOCKER_HOST=\"unix:///var/run/docker.sock\"\n") {
		t.Fatalf("gateway.env does not preserve callback/Docker contract:\n%s", got)
	}
}

func TestRenderLaunchdServiceEscapesXMLValues(t *testing.T) {
	t.Setenv("HOME", filepath.Join(t.TempDir(), "A&B <Test>"))
	root := config.OpenShellGatewayDir()
	v := Manifest{
		GatewayBinary: filepath.Join(root, `bin & <gateway>`),
		DockerHost:    "unix:///tmp/docker&socket",
		ConfigPath:    filepath.Join(root, `gateway & config.toml`),
		DataDir:       filepath.Join(root, `data & state`),
		Port:          8080,
	}
	data, err := renderLaunchdService(v, "com.nvidia.nemocua.openshell.test")
	if err != nil {
		t.Fatal(err)
	}
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	for {
		if _, err := decoder.Token(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("generated plist is invalid XML: %v\n%s", err, data)
		}
	}
	if !strings.Contains(string(data), "A&amp;B &lt;Test&gt;") || strings.Contains(string(data), "A&B <Test>") {
		t.Fatalf("generated plist did not XML-escape paths:\n%s", data)
	}
	if got := strings.Count(string(data), "<true/>"); got != 2 {
		t.Fatalf("generated plist contains %d canonical true values, want 2:\n%s", got, data)
	}
	if strings.Contains(string(data), "<true></true>") {
		t.Fatalf("generated plist contains a launchd-incompatible expanded boolean:\n%s", data)
	}
}

func TestSystemdServiceValuesAreQuotedAndEscaped(t *testing.T) {
	execPath := `/home/A B%$/open"shell\gateway`
	got, err := quoteSystemdValue(execPath, true)
	if err != nil {
		t.Fatal(err)
	}
	want := `"/home/A B%%$$/open\"shell\\gateway"`
	if got != want {
		t.Fatalf("quoted ExecStart = %q, want %q", got, want)
	}

	environment := `OPENSHELL_GATEWAY_CONFIG=/home/A B%$/gateway.toml`
	got, err = quoteSystemdValue(environment, false)
	if err != nil {
		t.Fatal(err)
	}
	want = `"OPENSHELL_GATEWAY_CONFIG=/home/A B%%$/gateway.toml"`
	if got != want {
		t.Fatalf("quoted Environment assignment = %q, want %q", got, want)
	}
	if _, err := quoteSystemdValue("/tmp/bad\npath", true); err == nil {
		t.Fatal("newline-containing systemd path was accepted")
	}
}

func TestRenderedSystemdEnvironmentIsAvailableForOwnershipInspection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if _, err := canonicalGatewayRoot(true); err != nil {
		t.Fatal(err)
	}
	v := Manifest{
		GatewayBinary: `/home/A B%$/open"shell\gateway`,
		DockerHost:    "unix:///tmp/docker socket",
		ConfigPath:    `/home/A B%$/gateway"config`,
		DataDir:       `/home/A B%$/data`,
		Port:          8080,
	}
	m := &Manager{GOOS: "linux"}
	_, definition, err := m.renderServiceDefinition(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(definition), "EnvironmentFile=") {
		t.Fatalf("systemd ownership requires variables visible in Environment, got:\n%s", definition)
	}
	for _, assignment := range []string{
		`Environment="DOCKER_HOST=unix:///tmp/docker socket"`,
		`Environment="OPENSHELL_GATEWAY_CONFIG=/home/A B%%$/gateway\"config"`,
		`Environment="OPENSHELL_SERVER_PORT=8080"`,
	} {
		if !strings.Contains(string(definition), assignment) {
			t.Fatalf("unit missing %q:\n%s", assignment, definition)
		}
	}
	state := ServiceState{Environment: map[string]string{}}
	parseInstalledSystemdDefinition(&state, string(definition))
	if state.Program != v.GatewayBinary {
		t.Fatalf("installed executable = %q, want %q", state.Program, v.GatewayBinary)
	}
	want := map[string]string{
		"DOCKER_HOST":              v.DockerHost,
		"OPENSHELL_GATEWAY_CONFIG": v.ConfigPath,
		"OPENSHELL_BIND_ADDRESS":   "0.0.0.0",
		"OPENSHELL_SERVER_PORT":    "8080",
		"OPENSHELL_DB_URL":         "sqlite:" + filepath.Join(v.DataDir, "openshell.db"),
	}
	if !reflect.DeepEqual(state.Environment, want) {
		t.Fatalf("installed environment = %#v, want %#v", state.Environment, want)
	}
}

func TestRenderEnvQuotesSpecialPaths(t *testing.T) {
	v := Manifest{DockerHost: `unix:///tmp/docker socket`, ConfigPath: `/home/A B/gateway"config`, Port: 8080, DataDir: `/home/A B/data`}
	got, err := renderEnv(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`DOCKER_HOST="unix:///tmp/docker socket"`,
		`OPENSHELL_GATEWAY_CONFIG="/home/A B/gateway\"config"`,
		`OPENSHELL_DB_URL="sqlite:/home/A B/data/openshell.db"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("gateway.env missing %q:\n%s", want, got)
		}
	}
}

func TestManifestRejectsUnknownFieldsAndEscapingOwnedPaths(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := config.OpenShellGatewayDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	unknown := "schema_version: 1\nownership: reused_nemoclaw\nlifecycle: running\nopenshell_version: v0.0.106\nname: nemoclaw\nendpoint: https://127.0.0.1:8080\nport: 8080\ncli_path: /tmp/openshell\ncli_sha256: " + strings.Repeat("a", 64) + "\ntls_dir: /tmp/tls\nregistration_created: false\ncreated_at: 2026-01-01T00:00:00Z\nupdated_at: 2026-01-01T00:00:00Z\nunknown: true\n"
	if err := os.WriteFile(config.OpenShellGatewayManifestPath(), []byte(unknown), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "field unknown") {
		t.Fatalf("Load() error = %v, want unknown-field rejection", err)
	}
	now := time.Now().UTC()
	v := Manifest{SchemaVersion: 1, Ownership: OwnershipOwned, Lifecycle: LifecycleRunning, OpenShellVersion: openshell.Version, Name: "nemocua-test", Endpoint: "https://127.0.0.1:8080", Port: 8080, CLIPath: "/tmp/openshell", CLIHash: strings.Repeat("a", 64), GatewayBinary: "/tmp/gateway", GatewayBinaryHash: strings.Repeat("b", 64), SupervisorBinary: filepath.Join(root, "openshell-sandbox"), SupervisorHash: strings.Repeat("e", 64), SupervisorImage: SupervisorImage, DockerHost: "unix:///var/run/docker.sock", DockerArchitecture: "amd64", ServiceManager: "launchd", ServiceIdentity: "com.nvidia.nemocua.openshell.test", ServiceFile: filepath.Join(root, "service", "gateway.plist"), ConfigPath: "/tmp/escape.toml", ConfigHash: strings.Repeat("c", 64), EnvPath: filepath.Join(root, "gateway.env"), EnvHash: strings.Repeat("d", 64), DataDir: filepath.Join(root, "data"), TLSDir: filepath.Join(root, "tls"), JWTDir: filepath.Join(root, "jwt"), CreatedAt: now, UpdatedAt: now}
	if err := v.ValidateCompatible(); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("Validate() error = %v, want containment failure", err)
	}
}

func TestManifestRejectsReusedGatewayOwnership(t *testing.T) {
	v := Manifest{SchemaVersion: SchemaVersion, Ownership: "reused_nemoclaw"}
	if err := v.Validate(); err == nil || !strings.Contains(err.Error(), "invalid gateway ownership") {
		t.Fatalf("Validate() error = %v, want invalid ownership", err)
	}
}

func TestSchema2ManifestRejectsIdentityDatabaseAndServiceHashDrift(t *testing.T) {
	manifest := testOwnedManifest(t, "darwin")

	identityDrift := manifest
	identityDrift.ServiceIdentity = "com.nvidia.nemocua.openshell.deadbeefdead"
	if err := identityDrift.Validate(); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("identity drift error = %v", err)
	}

	databaseDrift := manifest
	databaseDrift.DatabasePath = filepath.Join(databaseDrift.DataDir, "other.db")
	if err := databaseDrift.Validate(); err == nil || !strings.Contains(err.Error(), "database path") {
		t.Fatalf("database drift error = %v", err)
	}

	if err := Save(manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest.ServiceFile, []byte("drifted service"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "recorded gateway file hash changed") {
		t.Fatalf("service definition drift error = %v", err)
	}
}

func TestCanonicalGatewayRootTreatsSymlinkedHomeAsSameRoot(t *testing.T) {
	base := t.TempDir()
	realHome := filepath.Join(base, "real-home")
	linkedHome := filepath.Join(base, "linked-home")
	if err := os.MkdirAll(filepath.Join(realHome, ".nemocua", "openshell", "gateway"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realHome, linkedHome); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", linkedHome)
	linkedRoot, err := canonicalGatewayRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", realHome)
	realRoot, err := canonicalGatewayRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	if linkedRoot != realRoot || hashString(linkedRoot) != hashString(realRoot) {
		t.Fatalf("canonical roots differ: linked=%q real=%q", linkedRoot, realRoot)
	}
}

func TestAllocatePortSkipsOccupied8080(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:8080")
	if err != nil {
		t.Skipf("port 8080 unavailable before test: %v", err)
	}
	defer func() { _ = ln.Close() }()
	port, err := AllocatePort()
	if err != nil {
		t.Fatal(err)
	}
	if port == 8080 {
		t.Fatal("AllocatePort returned occupied port")
	}
}
