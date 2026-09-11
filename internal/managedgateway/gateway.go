// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package managedgateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/openshell"
)

const (
	SchemaVersion         = 2
	LegacySchemaVersion   = 1
	OwnershipOwned        = "owned"
	LifecycleProvisioning = "provisioning"
	LifecycleStarting     = "starting"
	LifecycleRunning      = "running"
	LifecycleStopping     = "stopping"
	LifecycleStopped      = "stopped"
	LifecycleDestroying   = "destroying"

	DestroyStageSandboxes    = "sandboxes"
	DestroyStageService      = "service"
	DestroyStageRegistration = "registration"
	DestroyStageState        = "state"
	SupervisorImage          = "ghcr.io/nvidia/openshell/supervisor@sha256:722f44669722961b7f432b0b81de25b91a58f34a61d6403bef967acaf2b3af01"
)

type Manifest struct {
	SchemaVersion       int       `yaml:"schema_version"`
	Ownership           string    `yaml:"ownership"`
	Lifecycle           string    `yaml:"lifecycle"`
	DestroyStage        string    `yaml:"destroy_stage,omitempty"`
	OpenShellVersion    string    `yaml:"openshell_version"`
	Name                string    `yaml:"name"`
	Endpoint            string    `yaml:"endpoint"`
	Port                int       `yaml:"port"`
	CLIPath             string    `yaml:"cli_path"`
	CLIHash             string    `yaml:"cli_sha256"`
	GatewayBinary       string    `yaml:"gateway_binary,omitempty"`
	GatewayBinaryHash   string    `yaml:"gateway_binary_sha256,omitempty"`
	SupervisorBinary    string    `yaml:"supervisor_binary,omitempty"`
	SupervisorHash      string    `yaml:"supervisor_binary_sha256,omitempty"`
	SupervisorImage     string    `yaml:"supervisor_image,omitempty"`
	DockerHost          string    `yaml:"docker_host,omitempty"`
	DockerArchitecture  string    `yaml:"docker_architecture,omitempty"`
	ServiceManager      string    `yaml:"service_manager,omitempty"`
	ServiceIdentity     string    `yaml:"service_identity,omitempty"`
	ServiceFile         string    `yaml:"service_file,omitempty"`
	ServiceFileHash     string    `yaml:"service_file_sha256,omitempty"`
	ConfigPath          string    `yaml:"config_path,omitempty"`
	ConfigHash          string    `yaml:"config_sha256,omitempty"`
	EnvPath             string    `yaml:"env_path,omitempty"`
	EnvHash             string    `yaml:"env_sha256,omitempty"`
	DataDir             string    `yaml:"data_dir,omitempty"`
	DatabasePath        string    `yaml:"database_path,omitempty"`
	GatewayRootHash     string    `yaml:"gateway_root_sha256,omitempty"`
	TLSDir              string    `yaml:"tls_dir"`
	JWTDir              string    `yaml:"jwt_dir,omitempty"`
	ProcessID           int       `yaml:"process_id,omitempty"`
	RegistrationCreated bool      `yaml:"registration_created"`
	CreatedAt           time.Time `yaml:"created_at"`
	UpdatedAt           time.Time `yaml:"updated_at"`
}

type Runtime interface {
	EnsureBinary(context.Context) (string, error)
	EnsureGatewayBinary(context.Context) (string, error)
	EnsureSandboxBinary(context.Context, string) (string, error)
	Run(context.Context, ...string) (openshell.Result, error)
	CurrentCompatibility() openshell.Compatibility
}

type CommandRunner func(context.Context, string, []string, []string) ([]byte, error)

type Manager struct {
	RunCommand                 CommandRunner
	saveManifest               func(Manifest) error
	saveNewManifest            func(Manifest) error
	writeArtifact              func(string, []byte, os.FileMode) error
	Now                        func() time.Time
	GOOS                       string
	UID                        int
	ServiceController          ServiceController
	ProcessInspector           ProcessInspector
	StopTimeout                time.Duration
	PollInterval               time.Duration
	launchStandaloneProcess    func(*Manifest) (int, error)
	terminateStandaloneProcess func(int) error
	ensureCredentials          func(context.Context, Manifest) error
}

func (m *Manager) defaults() {
	if m.RunCommand == nil {
		m.RunCommand = runCommand
	}
	if m.saveManifest == nil {
		m.saveManifest = Save
	}
	if m.saveNewManifest == nil {
		m.saveNewManifest = SaveNew
	}
	if m.writeArtifact == nil {
		m.writeArtifact = AtomicWrite
	}
	if m.Now == nil {
		m.Now = time.Now
	}
	if m.GOOS == "" {
		m.GOOS = runtime.GOOS
	}
	if m.UID == 0 {
		m.UID = os.Getuid()
	}
	inspector := defaultStateInspector(m.RunCommand, m.GOOS)
	if m.ServiceController == nil {
		m.ServiceController = inspector
	}
	if m.ProcessInspector == nil {
		m.ProcessInspector = inspector
	}
	if m.StopTimeout <= 0 {
		m.StopTimeout = 30 * time.Second
	}
	if m.PollInterval <= 0 {
		m.PollInterval = 250 * time.Millisecond
	}
	if m.launchStandaloneProcess == nil {
		m.launchStandaloneProcess = launchStandaloneProcess
	}
	if m.terminateStandaloneProcess == nil {
		m.terminateStandaloneProcess = func(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
	}
	if m.ensureCredentials == nil {
		m.ensureCredentials = m.generateCertificates
	}
}

func runCommand(ctx context.Context, name string, args, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("run %s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func Load() (Manifest, error) {
	value, err := loadManifest(config.OpenShellGatewayManifestPath())
	if err != nil {
		return Manifest{}, err
	}
	if err := value.ValidateCompatible(); err != nil {
		return Manifest{}, err
	}
	if err := value.validateRecordedFilesForLifecycle(); err != nil {
		return Manifest{}, err
	}
	return value, nil
}

func loadManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var value Manifest
	if err := dec.Decode(&value); err != nil {
		return Manifest{}, fmt.Errorf("decode gateway manifest: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Manifest{}, errors.New("decode gateway manifest: trailing data")
	}
	return value, nil
}

func Save(value Manifest) error {
	data, err := marshalManifest(value)
	if err != nil {
		return err
	}
	return AtomicWrite(config.OpenShellGatewayManifestPath(), data, 0o600)
}

// SaveNew publishes the first managed gateway manifest without replacing any
// manifest that may have appeared after ownership preflight.
func SaveNew(value Manifest) error {
	data, err := marshalManifest(value)
	if err != nil {
		return err
	}
	return AtomicCreate(config.OpenShellGatewayManifestPath(), data, 0o600)
}

func marshalManifest(value Manifest) ([]byte, error) {
	value.SchemaVersion = SchemaVersion
	value.UpdatedAt = time.Now().UTC()
	if err := value.Validate(); err != nil {
		return nil, err
	}
	data, err := yaml.Marshal(value)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (m Manifest) Validate() error {
	if m.SchemaVersion != SchemaVersion {
		return errors.New("unsupported gateway manifest schema")
	}
	return m.validate(true)
}

// ValidateCompatible accepts the current schema and the single schema-1
// format produced by the pre-exclusivity v0.0.106 implementation. Callers
// must migrate schema 1 under the gateway mutation lock before mutation.
func (m Manifest) ValidateCompatible() error {
	if m.SchemaVersion != SchemaVersion && m.SchemaVersion != LegacySchemaVersion {
		return errors.New("unsupported gateway manifest schema")
	}
	return m.validate(m.SchemaVersion == SchemaVersion)
}

func (m Manifest) validate(requireExclusiveIdentity bool) error {
	if m.Ownership != OwnershipOwned {
		return errors.New("invalid gateway ownership")
	}
	if !validLifecycle(m.Lifecycle) {
		return errors.New("invalid gateway lifecycle")
	}
	if m.Lifecycle == LifecycleDestroying {
		if !validDestroyStage(m.DestroyStage) {
			return errors.New("destroying gateway requires a valid destroy stage")
		}
	} else if m.DestroyStage != "" {
		return errors.New("gateway destroy stage requires destroying lifecycle")
	}
	if m.OpenShellVersion != openshell.Version {
		return fmt.Errorf("gateway manifest must use %s", openshell.Version)
	}
	if m.Name == "" || m.Port < 1 || m.Port > 65535 {
		return errors.New("invalid gateway identity")
	}
	u, err := url.Parse(m.Endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() != "127.0.0.1" || u.Port() != strconv.Itoa(m.Port) {
		return errors.New("gateway endpoint must be coherent loopback HTTPS")
	}
	if !filepath.IsAbs(m.CLIPath) || !validHash(m.CLIHash) || !filepath.IsAbs(m.TLSDir) {
		return errors.New("invalid gateway binary or TLS metadata")
	}
	if m.SupervisorImage != SupervisorImage || !filepath.IsAbs(m.GatewayBinary) || !validHash(m.GatewayBinaryHash) || !filepath.IsAbs(m.SupervisorBinary) || !validHash(m.SupervisorHash) || !filepath.IsAbs(m.ConfigPath) || !validHash(m.ConfigHash) || !filepath.IsAbs(m.EnvPath) || !validHash(m.EnvHash) || !filepath.IsAbs(m.DataDir) || !filepath.IsAbs(m.JWTDir) {
		return errors.New("incomplete NeMoCUA-owned gateway manifest")
	}
	if m.ServiceManager != "launchd" && m.ServiceManager != "systemd-user" && m.ServiceManager != "standalone" {
		return errors.New("invalid managed gateway service manager")
	}
	if strings.TrimSpace(m.ServiceIdentity) == "" || !filepath.IsAbs(m.ServiceFile) {
		return errors.New("incomplete managed gateway service identity")
	}
	if dockerURL, err := url.Parse(m.DockerHost); err != nil || dockerURL.Scheme != "unix" || !filepath.IsAbs(dockerURL.Path) || strings.TrimSpace(m.DockerArchitecture) == "" {
		return errors.New("invalid managed gateway Docker metadata")
	}
	root, err := canonicalGatewayRoot(false)
	if err != nil {
		return err
	}
	for _, path := range []string{m.ConfigPath, m.EnvPath, m.DataDir, m.TLSDir, m.JWTDir, m.ServiceFile, m.DatabasePath} {
		if path == "" {
			continue
		}
		abs, err := canonicalPath(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("gateway path %q escapes %s", path, root)
		}
	}
	if requireExclusiveIdentity {
		rootHash := hashString(root)
		if m.GatewayRootHash != rootHash {
			return errors.New("gateway root hash does not match the canonical gateway directory")
		}
		if m.DatabasePath != filepath.Join(m.DataDir, "openshell.db") {
			return errors.New("gateway database path does not match the managed data directory")
		}
		if !validHash(m.ServiceFileHash) {
			return errors.New("managed gateway service definition hash is invalid")
		}
		wantIdentity := deterministicServiceIdentity(m.ServiceManager, rootHash)
		if m.ServiceIdentity != wantIdentity {
			return fmt.Errorf("managed gateway service identity %q does not match %q", m.ServiceIdentity, wantIdentity)
		}
		if filepath.Base(m.ServiceFile) != serviceDefinitionBase(m.ServiceManager, wantIdentity) {
			return errors.New("managed gateway service definition does not match its deterministic identity")
		}
		if m.ServiceManager == "standalone" && m.ProcessID < 0 {
			return errors.New("standalone gateway process ID is invalid")
		}
	}
	if m.CreatedAt.IsZero() || m.UpdatedAt.IsZero() {
		return errors.New("gateway timestamps are required")
	}
	return nil
}

func validLifecycle(value string) bool {
	switch value {
	case LifecycleProvisioning, LifecycleStarting, LifecycleRunning, LifecycleStopping, LifecycleStopped, LifecycleDestroying:
		return true
	default:
		return false
	}
}

func validDestroyStage(value string) bool {
	switch value {
	case DestroyStageSandboxes, DestroyStageService, DestroyStageRegistration, DestroyStageState:
		return true
	default:
		return false
	}
}

func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(real), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var suffix []string
	current := abs
	for {
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("canonicalize path %s: no existing ancestor", path)
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
		real, err := filepath.EvalSymlinks(current)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", err
		}
		for i := len(suffix) - 1; i >= 0; i-- {
			real = filepath.Join(real, suffix[i])
		}
		return filepath.Clean(real), nil
	}
}

func (m Manifest) validateRecordedFiles() error {
	checks := map[string]string{m.CLIPath: m.CLIHash}
	checks[m.GatewayBinary] = m.GatewayBinaryHash
	checks[m.SupervisorBinary] = m.SupervisorHash
	checks[m.ConfigPath] = m.ConfigHash
	checks[m.EnvPath] = m.EnvHash
	if m.SchemaVersion == SchemaVersion {
		checks[m.ServiceFile] = m.ServiceFileHash
	}
	for path, want := range checks {
		got, err := HashFile(path)
		if err != nil {
			return fmt.Errorf("validate recorded gateway file %s: %w", path, err)
		}
		if got != want {
			return fmt.Errorf("recorded gateway file hash changed: %s", path)
		}
	}
	return nil
}

func (m Manifest) validateRecordedFilesForLifecycle() error {
	if m.Lifecycle != LifecycleProvisioning {
		return m.validateRecordedFiles()
	}

	for path, want := range map[string]string{
		m.CLIPath:          m.CLIHash,
		m.GatewayBinary:    m.GatewayBinaryHash,
		m.SupervisorBinary: m.SupervisorHash,
	} {
		if err := validateRecordedFile(path, want, false); err != nil {
			return err
		}
	}
	for path, want := range map[string]string{
		m.ConfigPath:  m.ConfigHash,
		m.EnvPath:     m.EnvHash,
		m.ServiceFile: m.ServiceFileHash,
	} {
		if err := validateRecordedFile(path, want, true); err != nil {
			return err
		}
	}
	return nil
}

func validateRecordedFile(path, want string, allowMissing bool) error {
	got, err := HashFile(path)
	if err != nil {
		if allowMissing && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("validate recorded gateway file %s: %w", path, err)
	}
	if got != want {
		return fmt.Errorf("recorded gateway file hash changed: %s", path)
	}
	return nil
}

func canonicalGatewayRoot(create bool) (string, error) {
	root, err := filepath.Abs(config.OpenShellGatewayDir())
	if err != nil {
		return "", err
	}
	if create {
		if err := os.MkdirAll(root, 0o700); err != nil {
			return "", err
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err == nil {
		return filepath.Clean(realRoot), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	parent, parentErr := filepath.EvalSymlinks(filepath.Dir(root))
	if parentErr != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(root)), nil
}

func hashString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func deterministicServiceIdentity(manager, rootHash string) string {
	suffix := rootHash[:12]
	switch manager {
	case "launchd":
		return "com.nvidia.nemocua.openshell." + suffix
	case "systemd-user":
		return "nemocua-openshell-" + suffix + ".service"
	case "standalone":
		return "nemocua-openshell-" + suffix + ".standalone"
	default:
		return ""
	}
}

func serviceDefinitionBase(manager, identity string) string {
	switch manager {
	case "launchd":
		return identity + ".plist"
	case "systemd-user":
		return identity
	case "standalone":
		return identity + ".state"
	default:
		return ""
	}
}

func validHash(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size
}

func AtomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".gateway-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

// AtomicCreate publishes a fully written file only if the destination does not
// already exist. Linking a synced temporary file gives create-only semantics
// without exposing a partially written destination after a crash.
func AtomicCreate(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".gateway-create-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Link(tmp, path); err != nil {
		return err
	}
	if err := os.Remove(tmp); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

func HashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func DockerHost() (string, error) {
	raw := strings.TrimSpace(os.Getenv("DOCKER_HOST"))
	if raw == "" {
		raw = "unix:///var/run/docker.sock"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "unix" || !filepath.IsAbs(u.Path) {
		return "", errors.New("DOCKER_HOST must be an absolute unix:// endpoint")
	}
	return "unix://" + filepath.Clean(u.Path), nil
}

func AllocatePort() (int, error) {
	for port := 8080; port <= 65535; port++ {
		portText := strconv.Itoa(port)
		loopback, loopbackErr := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", portText))
		if loopbackErr != nil {
			continue
		}
		_ = loopback.Close()
		wildcard, wildcardErr := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", portText))
		if wildcardErr == nil {
			_ = wildcard.Close()
			return port, nil
		}
	}
	return 0, errors.New("no free loopback gateway port")
}

func randomSuffix() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (m *Manager) NewOwned(ctx context.Context, rt Runtime) (Manifest, error) {
	m.defaults()
	cli, err := rt.EnsureBinary(ctx)
	if err != nil {
		return Manifest{}, err
	}
	gateway, err := rt.EnsureGatewayBinary(ctx)
	if err != nil {
		return Manifest{}, err
	}
	dockerHost, err := DockerHost()
	if err != nil {
		return Manifest{}, err
	}
	out, err := m.RunCommand(ctx, "docker", []string{"info", "--format", "{{.Architecture}}"}, []string{"DOCKER_HOST=" + dockerHost})
	if err != nil {
		return Manifest{}, fmt.Errorf("docker daemon is not reachable at %s: %w", dockerHost, err)
	}
	arch := strings.TrimSpace(string(out))
	supervisor, err := rt.EnsureSandboxBinary(ctx, arch)
	if err != nil {
		return Manifest{}, err
	}
	port, err := AllocatePort()
	if err != nil {
		return Manifest{}, err
	}
	suffix, err := randomSuffix()
	if err != nil {
		return Manifest{}, err
	}
	root, err := canonicalGatewayRoot(true)
	if err != nil {
		return Manifest{}, err
	}
	now := m.Now().UTC()
	value := Manifest{SchemaVersion: SchemaVersion, Ownership: OwnershipOwned, Lifecycle: LifecycleProvisioning, OpenShellVersion: openshell.Version, Name: "nemocua-" + suffix, Endpoint: fmt.Sprintf("https://127.0.0.1:%d", port), Port: port, CLIPath: cli, GatewayBinary: gateway, SupervisorBinary: supervisor, SupervisorImage: SupervisorImage, DockerHost: dockerHost, DockerArchitecture: arch, ConfigPath: filepath.Join(root, "gateway.toml"), EnvPath: filepath.Join(root, "gateway.env"), DataDir: filepath.Join(root, "data"), DatabasePath: filepath.Join(root, "data", "openshell.db"), GatewayRootHash: hashString(root), TLSDir: filepath.Join(root, "tls"), JWTDir: filepath.Join(root, "jwt"), CreatedAt: now, UpdatedAt: now}
	value.CLIHash, err = HashFile(cli)
	if err != nil {
		return Manifest{}, err
	}
	value.GatewayBinaryHash, err = HashFile(gateway)
	if err != nil {
		return Manifest{}, err
	}
	value.SupervisorHash, err = HashFile(supervisor)
	if err != nil {
		return Manifest{}, err
	}
	if err := m.PreflightNew(ctx, port); err != nil {
		return Manifest{}, err
	}
	plan, err := m.planProvisioning(value)
	if err != nil {
		return Manifest{}, err
	}
	value = plan.Manifest
	if err := m.saveNewManifest(value); err != nil {
		return Manifest{}, fmt.Errorf("record gateway provisioning intent: %w", err)
	}
	if err := m.materializeProvisioning(plan); err != nil {
		return Manifest{}, fmt.Errorf("gateway provisioning was recorded but artifact creation is incomplete; rerun `nemocua gateway start`: %w", err)
	}
	if err := m.ensureCredentials(ctx, value); err != nil {
		return Manifest{}, err
	}
	return value, nil
}

func (m *Manager) generateCertificates(ctx context.Context, value Manifest) error {
	if _, err := os.Stat(value.TLSDir); err == nil {
		if validationErr := validateCredentialSet(value); validationErr == nil {
			return nil
		} else if value.Lifecycle != LifecycleProvisioning {
			return validationErr
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	bootstrap := filepath.Join(config.OpenShellGatewayDir(), ".credential-bootstrap")
	if err := os.RemoveAll(bootstrap); err != nil {
		return err
	}
	args := []string{"generate-certs", "--output-dir", bootstrap, "--server-san", "host.openshell.internal", "--server-san", "localhost", "--server-san", "127.0.0.1"}
	if _, err := m.RunCommand(ctx, value.GatewayBinary, args, nil); err != nil {
		return fmt.Errorf("generate gateway mTLS/JWT credentials: %w", err)
	}
	generated := value
	generated.TLSDir = bootstrap
	generated.JWTDir = filepath.Join(bootstrap, "jwt")
	if err := validateCredentialSet(generated); err != nil {
		return fmt.Errorf("validate generated gateway credentials: %w", err)
	}
	if err := os.RemoveAll(value.TLSDir); err != nil {
		return err
	}
	if err := os.RemoveAll(value.JWTDir); err != nil {
		return err
	}
	if err := os.MkdirAll(value.TLSDir, 0o700); err != nil {
		return err
	}
	for _, name := range []string{"server", "client"} {
		if err := os.Rename(filepath.Join(bootstrap, name), filepath.Join(value.TLSDir, name)); err != nil {
			return err
		}
	}
	if err := os.Rename(filepath.Join(bootstrap, "ca.crt"), filepath.Join(value.TLSDir, "ca.crt")); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(bootstrap, "jwt"), value.JWTDir); err != nil {
		return err
	}
	_ = os.RemoveAll(bootstrap)
	return validateCredentialSet(value)
}

func validateCredentialSet(value Manifest) error {
	privateFiles := map[string]bool{
		filepath.Join(value.TLSDir, "server", "tls.key"): true,
		filepath.Join(value.TLSDir, "client", "tls.key"): true,
		filepath.Join(value.JWTDir, "signing.pem"):       true,
	}
	for _, path := range []string{filepath.Join(value.TLSDir, "ca.crt"), filepath.Join(value.TLSDir, "server", "tls.crt"), filepath.Join(value.TLSDir, "server", "tls.key"), filepath.Join(value.TLSDir, "client", "tls.crt"), filepath.Join(value.TLSDir, "client", "tls.key"), filepath.Join(value.JWTDir, "signing.pem"), filepath.Join(value.JWTDir, "public.pem"), filepath.Join(value.JWTDir, "kid")} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("gateway credential set is partial: %s is missing", path)
		}
		if privateFiles[path] && info.Mode().Perm()&0o077 != 0 {
			return fmt.Errorf("gateway private credential %s must not be group/world accessible", path)
		}
	}
	data, err := os.ReadFile(filepath.Join(value.TLSDir, "server", "tls.crt"))
	if err != nil {
		return err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return errors.New("gateway server certificate is not PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse gateway server certificate: %w", err)
	}
	if err := cert.VerifyHostname("host.openshell.internal"); err != nil {
		return errors.New("gateway server certificate lacks host.openshell.internal SAN")
	}
	if err := cert.VerifyHostname("localhost"); err != nil {
		return errors.New("gateway server certificate lacks localhost SAN")
	}
	if err := cert.VerifyHostname("127.0.0.1"); err != nil {
		return errors.New("gateway server certificate lacks 127.0.0.1 SAN")
	}
	return nil
}

type plannedGatewayArtifact struct {
	Path string
	Mode os.FileMode
	Hash string
	Data []byte
}

type provisioningPlan struct {
	Manifest  Manifest
	Artifacts []plannedGatewayArtifact
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func requireStableProvisioningField(field, recorded, planned string) error {
	if recorded != "" && recorded != planned {
		return fmt.Errorf("recorded provisioning %s changed from %q to %q", field, recorded, planned)
	}
	return nil
}

func (m *Manager) planProvisioning(value Manifest) (provisioningPlan, error) {
	if value.Lifecycle != LifecycleProvisioning {
		return provisioningPlan{}, errors.New("gateway provisioning plan requires provisioning lifecycle")
	}

	planned, serviceData, err := m.renderServiceDefinition(value)
	if err != nil {
		return provisioningPlan{}, err
	}
	for _, field := range []struct {
		name              string
		recorded, planned string
	}{
		{name: "gateway root hash", recorded: value.GatewayRootHash, planned: planned.GatewayRootHash},
		{name: "service manager", recorded: value.ServiceManager, planned: planned.ServiceManager},
		{name: "service identity", recorded: value.ServiceIdentity, planned: planned.ServiceIdentity},
		{name: "service path", recorded: value.ServiceFile, planned: planned.ServiceFile},
	} {
		if err := requireStableProvisioningField(field.name, field.recorded, field.planned); err != nil {
			return provisioningPlan{}, err
		}
	}

	configData := []byte(renderTOML(planned))
	envText, err := renderEnv(planned)
	if err != nil {
		return provisioningPlan{}, err
	}
	envData := []byte(envText)
	configHash := hashBytes(configData)
	envHash := hashBytes(envData)
	serviceHash := hashBytes(serviceData)
	for _, field := range []struct {
		name              string
		recorded, planned string
	}{
		{name: "config hash", recorded: value.ConfigHash, planned: configHash},
		{name: "environment hash", recorded: value.EnvHash, planned: envHash},
		{name: "service hash", recorded: value.ServiceFileHash, planned: serviceHash},
	} {
		if err := requireStableProvisioningField(field.name, field.recorded, field.planned); err != nil {
			return provisioningPlan{}, err
		}
	}
	planned.ConfigHash = configHash
	planned.EnvHash = envHash
	planned.ServiceFileHash = serviceHash
	if err := planned.Validate(); err != nil {
		return provisioningPlan{}, err
	}

	return provisioningPlan{
		Manifest: planned,
		Artifacts: []plannedGatewayArtifact{
			{Path: planned.ConfigPath, Mode: 0o600, Hash: configHash, Data: configData},
			{Path: planned.EnvPath, Mode: 0o600, Hash: envHash, Data: envData},
			{Path: planned.ServiceFile, Mode: 0o600, Hash: serviceHash, Data: serviceData},
		},
	}, nil
}

func ensureManagedDirectory(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("managed gateway directory path is not a directory: %s", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(path, 0o700); err != nil {
			return fmt.Errorf("secure managed gateway directory %s: %w", path, err)
		}
	}
	return nil
}

func validatePlannedArtifact(artifact plannedGatewayArtifact) error {
	info, err := os.Lstat(artifact.Path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("managed gateway artifact is not a regular file: %s", artifact.Path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("managed gateway artifact is group/world accessible: %s", artifact.Path)
	}
	got, err := HashFile(artifact.Path)
	if err != nil {
		return err
	}
	if got != artifact.Hash {
		return fmt.Errorf("managed gateway provisioning artifact differs from recorded plan: %s", artifact.Path)
	}
	return nil
}

func (m *Manager) ensurePlannedArtifact(artifact plannedGatewayArtifact) error {
	if err := validatePlannedArtifact(artifact); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := m.writeArtifact(artifact.Path, artifact.Data, artifact.Mode); err != nil {
		return err
	}
	return validatePlannedArtifact(artifact)
}

func (m *Manager) materializeProvisioning(plan provisioningPlan) error {
	m.defaults()
	if plan.Manifest.Lifecycle != LifecycleProvisioning {
		return errors.New("gateway artifact materialization requires provisioning lifecycle")
	}
	directories := map[string]struct{}{
		plan.Manifest.DataDir:                   {},
		filepath.Dir(plan.Manifest.ConfigPath):  {},
		filepath.Dir(plan.Manifest.EnvPath):     {},
		filepath.Dir(plan.Manifest.ServiceFile): {},
	}
	if plan.Manifest.ServiceManager == "launchd" {
		directories[filepath.Join(config.OpenShellGatewayDir(), "logs")] = struct{}{}
	}
	for path := range directories {
		if err := ensureManagedDirectory(path); err != nil {
			return err
		}
	}
	for _, artifact := range plan.Artifacts {
		if err := m.ensurePlannedArtifact(artifact); err != nil {
			return err
		}
	}
	return nil
}

func renderTOML(v Manifest) string {
	q := strconv.Quote
	return strings.Join([]string{"[openshell]", "version = 1", "", "[openshell.gateway]", "compute_drivers = [\"docker\"]", "disable_tls = false", "", "[openshell.gateway.tls]", "cert_path = " + q(filepath.Join(v.TLSDir, "server", "tls.crt")), "key_path = " + q(filepath.Join(v.TLSDir, "server", "tls.key")), "client_ca_path = " + q(filepath.Join(v.TLSDir, "ca.crt")), "require_client_auth = true", "", "[openshell.gateway.mtls_auth]", "enabled = true", "", "[openshell.gateway.gateway_jwt]", "signing_key_path = " + q(filepath.Join(v.JWTDir, "signing.pem")), "public_key_path = " + q(filepath.Join(v.JWTDir, "public.pem")), "kid_path = " + q(filepath.Join(v.JWTDir, "kid")), "gateway_id = " + q(v.Name), "ttl_secs = 0", "", "[openshell.gateway.auth]", "allow_unauthenticated_users = false", "", "[openshell.drivers.docker]", "sandbox_namespace = " + q(v.Name), "grpc_endpoint = " + q(fmt.Sprintf("https://host.openshell.internal:%d", v.Port)), "network_name = " + q(v.Name), "supervisor_image = " + q(v.SupervisorImage), "supervisor_bin = " + q(v.SupervisorBinary), "guest_tls_ca = " + q(filepath.Join(v.TLSDir, "ca.crt")), "guest_tls_cert = " + q(filepath.Join(v.TLSDir, "client", "tls.crt")), "guest_tls_key = " + q(filepath.Join(v.TLSDir, "client", "tls.key")), ""}, "\n")
}

func gatewayEnvironment(v Manifest) [][2]string {
	databasePath := v.DatabasePath
	if databasePath == "" {
		databasePath = filepath.Join(v.DataDir, "openshell.db")
	}
	return [][2]string{
		{"DOCKER_HOST", v.DockerHost},
		{"OPENSHELL_GATEWAY_CONFIG", v.ConfigPath},
		{"OPENSHELL_BIND_ADDRESS", "0.0.0.0"},
		{"OPENSHELL_SERVER_PORT", strconv.Itoa(v.Port)},
		{"OPENSHELL_DB_URL", "sqlite:" + databasePath},
	}
}

func renderEnv(v Manifest) (string, error) {
	var out strings.Builder
	for _, entry := range gatewayEnvironment(v) {
		value, err := quoteSystemdEnvironmentValue(entry[1])
		if err != nil {
			return "", fmt.Errorf("encode %s for gateway environment: %w", entry[0], err)
		}
		_, _ = fmt.Fprintf(&out, "%s=%s\n", entry[0], value)
	}
	return out.String(), nil
}

func (m *Manager) renderServiceDefinition(value Manifest) (Manifest, []byte, error) {
	managedRoot, err := canonicalGatewayRoot(false)
	if err != nil {
		return Manifest{}, nil, err
	}
	if value.GatewayRootHash == "" {
		value.GatewayRootHash = hashString(managedRoot)
	}
	root := filepath.Join(managedRoot, "service")
	if m.GOOS == "darwin" {
		value.ServiceManager = "launchd"
		label := deterministicServiceIdentity(value.ServiceManager, value.GatewayRootHash)
		path := filepath.Join(root, label+".plist")
		value.ServiceIdentity = label
		value.ServiceFile = path
		data, err := renderLaunchdService(value, label)
		if err != nil {
			return Manifest{}, nil, err
		}
		return value, data, nil
	}
	value.ServiceManager = "systemd-user"
	unit := deterministicServiceIdentity(value.ServiceManager, value.GatewayRootHash)
	path := filepath.Join(root, unit)
	value.ServiceIdentity = unit
	value.ServiceFile = path
	execPath, err := quoteSystemdValue(value.GatewayBinary, true)
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("encode systemd gateway executable: %w", err)
	}
	// EnvironmentFile does not unquote paths, and its variables are absent
	// from systemctl show's Environment property used to verify ownership.
	var environment strings.Builder
	for _, entry := range gatewayEnvironment(value) {
		assignment, err := quoteSystemdValue(entry[0]+"="+entry[1], false)
		if err != nil {
			return Manifest{}, nil, fmt.Errorf("encode systemd environment %s: %w", entry[0], err)
		}
		fmt.Fprintf(&environment, "Environment=%s\n", assignment)
	}
	data := fmt.Sprintf("[Unit]\nDescription=NeMoCUA OpenShell gateway\nAfter=docker.service\n\n[Service]\nExecStart=%s\nRestart=always\n%s\n[Install]\nWantedBy=default.target\n", execPath, environment.String())
	return value, []byte(data), nil
}

func (m *Manager) writeService(v *Manifest) error {
	m.defaults()
	planned, data, err := m.renderServiceDefinition(*v)
	if err != nil {
		return err
	}
	if err := ensureManagedDirectory(filepath.Dir(planned.ServiceFile)); err != nil {
		return err
	}
	if planned.ServiceManager == "launchd" {
		if err := ensureManagedDirectory(filepath.Join(config.OpenShellGatewayDir(), "logs")); err != nil {
			return err
		}
	}
	if err := m.writeArtifact(planned.ServiceFile, data, 0o600); err != nil {
		return err
	}
	planned.ServiceFileHash = hashBytes(data)
	if err := validatePlannedArtifact(plannedGatewayArtifact{Path: planned.ServiceFile, Mode: 0o600, Hash: planned.ServiceFileHash, Data: data}); err != nil {
		return err
	}
	*v = planned
	return nil
}

func renderLaunchdService(v Manifest, label string) ([]byte, error) {
	databasePath := v.DatabasePath
	if databasePath == "" {
		databasePath = filepath.Join(v.DataDir, "openshell.db")
	}
	var out bytes.Buffer
	out.WriteString(xml.Header)
	out.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	encoder := xml.NewEncoder(&out)

	start := func(name string, attrs ...xml.Attr) error {
		return encoder.EncodeToken(xml.StartElement{Name: xml.Name{Local: name}, Attr: attrs})
	}
	end := func(name string) error {
		return encoder.EncodeToken(xml.EndElement{Name: xml.Name{Local: name}})
	}
	textElement := func(name, value string) error {
		if err := start(name); err != nil {
			return err
		}
		if err := encoder.EncodeToken(xml.CharData(value)); err != nil {
			return err
		}
		return end(name)
	}
	keyString := func(key, value string) error {
		if err := textElement("key", key); err != nil {
			return err
		}
		return textElement("string", value)
	}

	if err := start("plist", xml.Attr{Name: xml.Name{Local: "version"}, Value: "1.0"}); err != nil {
		return nil, err
	}
	if err := start("dict"); err != nil {
		return nil, err
	}
	if err := keyString("Label", label); err != nil {
		return nil, err
	}
	if err := textElement("key", "ProgramArguments"); err != nil {
		return nil, err
	}
	if err := start("array"); err != nil {
		return nil, err
	}
	if err := textElement("string", v.GatewayBinary); err != nil {
		return nil, err
	}
	if err := end("array"); err != nil {
		return nil, err
	}
	if err := textElement("key", "EnvironmentVariables"); err != nil {
		return nil, err
	}
	if err := start("dict"); err != nil {
		return nil, err
	}
	for _, entry := range [][2]string{
		{"DOCKER_HOST", v.DockerHost},
		{"OPENSHELL_GATEWAY_CONFIG", v.ConfigPath},
		{"OPENSHELL_BIND_ADDRESS", "0.0.0.0"},
		{"OPENSHELL_SERVER_PORT", strconv.Itoa(v.Port)},
		{"OPENSHELL_DB_URL", "sqlite:" + databasePath},
	} {
		if err := keyString(entry[0], entry[1]); err != nil {
			return nil, err
		}
	}
	if err := end("dict"); err != nil {
		return nil, err
	}
	for _, key := range []string{"RunAtLoad", "KeepAlive"} {
		if err := textElement("key", key); err != nil {
			return nil, err
		}
		if err := start("true"); err != nil {
			return nil, err
		}
		if err := end("true"); err != nil {
			return nil, err
		}
	}
	logPath := filepath.Join(config.OpenShellGatewayDir(), "logs", "gateway.log")
	if err := keyString("StandardOutPath", logPath); err != nil {
		return nil, err
	}
	if err := keyString("StandardErrorPath", logPath); err != nil {
		return nil, err
	}
	if err := end("dict"); err != nil {
		return nil, err
	}
	if err := end("plist"); err != nil {
		return nil, err
	}
	if err := encoder.Flush(); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	// encoding/xml expands empty elements to explicit start/end pairs. Although
	// both forms are valid XML, launchd's plist parser rejects <true></true> and
	// requires the canonical plist boolean form, <true/>.
	return bytes.ReplaceAll(out.Bytes(), []byte("<true></true>"), []byte("<true/>")), nil
}

// quoteSystemdValue encodes one unit-file token. Systemd expands percent
// specifiers in both directives and dollar variables in ExecStart commands.
func quoteSystemdValue(value string, escapeDollar bool) (string, error) {
	if strings.ContainsAny(value, "\x00\r\n") {
		return "", errors.New("systemd values must not contain NUL or newlines")
	}
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	value = strings.ReplaceAll(value, `%`, `%%`)
	if escapeDollar {
		value = strings.ReplaceAll(value, `$`, `$$`)
	}
	return `"` + value + `"`, nil
}

func quoteSystemdEnvironmentValue(value string) (string, error) {
	if strings.ContainsAny(value, "\x00\r\n") {
		return "", errors.New("environment values must not contain NUL or newlines")
	}
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + value + `"`, nil
}

func (m *Manager) Start(ctx context.Context, v *Manifest) error {
	m.defaults()
	if v.Lifecycle == LifecycleStopping {
		return errors.New("gateway stop is incomplete; rerun `nemocua gateway stop` before starting")
	}
	if v.Lifecycle == LifecycleDestroying {
		return errors.New("gateway destruction is incomplete; rerun `nemocua gateway destroy`")
	}
	if err := m.adoptInterruptedStandalone(ctx, v); err != nil {
		return err
	}
	if err := m.Prepare(ctx, v); err != nil {
		return err
	}
	// Provisioning resumes from the manifest-first deterministic plan. Missing
	// artifacts are recreated, while renderer or on-disk drift fails closed.
	if v.Lifecycle == LifecycleProvisioning {
		plan, err := m.planProvisioning(*v)
		if err != nil {
			return err
		}
		if err := m.materializeProvisioning(plan); err != nil {
			return fmt.Errorf("resume gateway provisioning artifacts: %w", err)
		}
		*v = plan.Manifest
	}
	if err := m.ensureCredentials(ctx, *v); err != nil {
		return fmt.Errorf("validate managed gateway credentials: %w", err)
	}
	if v.Lifecycle != LifecycleRunning {
		v.Lifecycle = LifecycleStarting
		v.DestroyStage = ""
		if err := m.saveManifest(*v); err != nil {
			return fmt.Errorf("record gateway start transition: %w", err)
		}
	}
	observed, found, err := m.observedCurrentService(ctx, *v)
	if err != nil {
		return err
	}
	if found && observed.Running {
		v.Lifecycle = LifecycleRunning
		return m.saveManifest(*v)
	}
	// A manifest can still say running after the managed service has exited.
	// Record the new start intent before relaunching in that case too.
	if v.Lifecycle != LifecycleStarting {
		v.Lifecycle = LifecycleStarting
		v.DestroyStage = ""
		if err := m.saveManifest(*v); err != nil {
			return fmt.Errorf("record gateway start transition: %w", err)
		}
	}
	if err := m.startService(ctx, v, observed, found); err != nil {
		return err
	}
	v.Lifecycle = LifecycleRunning
	return m.saveManifest(*v)
}

// StartForDestroy makes the service available for sandbox inventory while
// preserving the durable destruction intent in the manifest.
func (m *Manager) StartForDestroy(ctx context.Context, v *Manifest) error {
	m.defaults()
	if v.Lifecycle != LifecycleDestroying {
		return errors.New("gateway must be destroying before teardown start")
	}
	if err := m.adoptInterruptedStandalone(ctx, v); err != nil {
		return err
	}
	if err := m.Prepare(ctx, v); err != nil {
		return err
	}
	if err := m.ensureCredentials(ctx, *v); err != nil {
		return fmt.Errorf("validate managed gateway credentials: %w", err)
	}
	observed, found, err := m.observedCurrentService(ctx, *v)
	if err != nil {
		return err
	}
	if found && observed.Running {
		return nil
	}
	if err := m.startService(ctx, v, observed, found); err != nil {
		return err
	}
	return m.saveManifest(*v)
}

func (m *Manager) startService(ctx context.Context, v *Manifest, observed ServiceState, found bool) error {
	managedRoot, err := canonicalGatewayRoot(false)
	if err != nil {
		return err
	}
	root := filepath.Join(managedRoot, "service")
	if m.GOOS == "darwin" {
		if v.ServiceManager != "launchd" || filepath.Dir(v.ServiceFile) != root || filepath.Ext(v.ServiceFile) != ".plist" {
			return errors.New("managed launchd service identity is invalid")
		}
		if _, err := os.Stat(v.ServiceFile); err != nil {
			return fmt.Errorf("managed launchd service file is unavailable: %w", err)
		}
		target := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", filepath.Base(v.ServiceFile))
		if err := installManagedLink(target, v.ServiceFile, managedRoot); err != nil {
			return err
		}
		if found && observed.Loaded {
			_, err = m.RunCommand(ctx, "launchctl", []string{"kickstart", "gui/" + strconv.Itoa(m.UID) + "/" + v.ServiceIdentity}, nil)
		} else {
			_, err = m.RunCommand(ctx, "launchctl", []string{"bootstrap", "gui/" + strconv.Itoa(m.UID), target}, nil)
		}
		if err != nil {
			return err
		}
	} else {
		switch v.ServiceManager {
		case "standalone":
			if err := m.startStandalone(v); err != nil {
				return err
			}
		case "systemd-user":
			if filepath.Dir(v.ServiceFile) != root || filepath.Ext(v.ServiceFile) != ".service" {
				return errors.New("managed systemd service identity is invalid")
			}
			if _, err := os.Stat(v.ServiceFile); err != nil {
				return fmt.Errorf("managed systemd service file is unavailable: %w", err)
			}
			target := filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", v.ServiceIdentity)
			if err := installManagedLink(target, v.ServiceFile, managedRoot); err != nil {
				return err
			}
			if _, err := m.RunCommand(ctx, "systemctl", []string{"--user", "daemon-reload"}, nil); err != nil {
				if found {
					return err
				}
				if err := m.startStandalone(v); err != nil {
					return err
				}
			} else if _, err := m.RunCommand(ctx, "systemctl", []string{"--user", "enable", "--now", v.ServiceIdentity}, nil); err != nil {
				return err
			}
		default:
			return errors.New("unknown managed gateway service manager")
		}
	}
	return nil
}

func (m *Manager) startStandalone(v *Manifest) error {
	if err := m.writeStandaloneDefinition(v); err != nil {
		return err
	}
	v.ProcessID = 0
	// Persist the fallback identity before launch. If the process starts and the
	// following PID save is interrupted, the next invocation can safely adopt
	// the process without losing the surrounding starting/destroying intent.
	if err := m.saveManifest(*v); err != nil {
		return err
	}
	if err := removeSupersededSystemdDefinition(*v); err != nil {
		return err
	}
	pid, err := m.launchStandaloneProcess(v)
	if err != nil {
		return err
	}
	v.ProcessID = pid
	return m.saveManifest(*v)
}

func (m *Manager) adoptInterruptedStandalone(ctx context.Context, v *Manifest) error {
	if v == nil || (v.Lifecycle != LifecycleStarting && v.Lifecycle != LifecycleDestroying) || v.ServiceManager != "standalone" || v.ProcessID > 0 {
		return nil
	}
	pid, found, err := m.standaloneAdoptionCandidate(ctx, *v)
	if err != nil || !found {
		return err
	}
	v.ProcessID = pid
	return m.saveManifest(*v)
}

func (m *Manager) standaloneAdoptionCandidate(ctx context.Context, v Manifest) (int, bool, error) {
	users, err := m.ProcessInspector.DatabaseUsers(ctx, v.DatabasePath)
	if err != nil {
		return 0, false, err
	}
	listeners, err := m.ProcessInspector.ListenerPIDs(ctx, v.Port)
	if err != nil {
		return 0, false, err
	}
	if len(users) == 0 && len(listeners) == 0 {
		return 0, false, nil
	}
	listenerSet := make(map[int]struct{}, len(listeners))
	for _, pid := range listeners {
		listenerSet[pid] = struct{}{}
	}
	var matches []int
	for _, pid := range users {
		if _, ok := listenerSet[pid]; !ok {
			continue
		}
		if m.validateStandaloneProcess(pid, v, v.DatabasePath) == nil {
			matches = append(matches, pid)
		}
	}
	if len(matches) != 1 || len(users) != 1 || len(listeners) != 1 {
		return 0, false, errors.New("cannot safely recover interrupted standalone gateway launch: database users or listeners are missing, foreign, or ambiguous")
	}
	return matches[0], true, nil
}

func (m *Manager) writeStandaloneDefinition(v *Manifest) error {
	root, err := canonicalGatewayRoot(false)
	if err != nil {
		return err
	}
	if v.ServiceManager == "systemd-user" {
		link := filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", v.ServiceIdentity)
		if err := removeManagedLink(link, root); err != nil {
			return err
		}
	}
	v.ServiceManager = "standalone"
	v.ServiceIdentity = deterministicServiceIdentity(v.ServiceManager, v.GatewayRootHash)
	v.ServiceFile = filepath.Join(root, "service", serviceDefinitionBase(v.ServiceManager, v.ServiceIdentity))
	definition := []byte(strings.Join([]string{
		"manager=standalone",
		"identity=" + v.ServiceIdentity,
		"gateway_binary=" + v.GatewayBinary,
		"gateway_binary_sha256=" + v.GatewayBinaryHash,
		"config=" + v.ConfigPath,
		"database=" + v.DatabasePath,
		"port=" + strconv.Itoa(v.Port),
		"",
	}, "\n"))
	if err := AtomicWrite(v.ServiceFile, definition, 0o600); err != nil {
		return err
	}
	v.ServiceFileHash, err = HashFile(v.ServiceFile)
	return err
}

func removeSupersededSystemdDefinition(v Manifest) error {
	root, err := canonicalGatewayRoot(false)
	if err != nil {
		return err
	}
	identity := deterministicServiceIdentity("systemd-user", v.GatewayRootHash)
	link := filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", identity)
	if err := removeManagedLink(link, root); err != nil {
		return err
	}
	definition := filepath.Join(root, "service", serviceDefinitionBase("systemd-user", identity))
	if err := os.Remove(definition); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func launchStandaloneProcess(v *Manifest) (int, error) {
	databasePath := v.DatabasePath
	if databasePath == "" {
		databasePath = filepath.Join(v.DataDir, "openshell.db")
	}
	logPath := filepath.Join(config.OpenShellGatewayDir(), "logs", "gateway.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return 0, err
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() { _ = log.Close() }()
	cmd := exec.Command(v.GatewayBinary)
	cmd.Env = append(os.Environ(), "DOCKER_HOST="+v.DockerHost, "OPENSHELL_GATEWAY_CONFIG="+v.ConfigPath, "OPENSHELL_BIND_ADDRESS=0.0.0.0", "OPENSHELL_SERVER_PORT="+strconv.Itoa(v.Port), "OPENSHELL_DB_URL=sqlite:"+databasePath)
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}

func (m *Manager) Stop(ctx context.Context, v *Manifest) error {
	m.defaults()
	if v.Lifecycle == LifecycleStarting {
		return errors.New("gateway start is incomplete; rerun `nemocua gateway start` before stopping")
	}
	if v.Lifecycle == LifecycleDestroying {
		return errors.New("gateway destruction is incomplete; rerun `nemocua gateway destroy`")
	}
	if v.Lifecycle == LifecycleProvisioning {
		return errors.New("gateway provisioning is incomplete; rerun `nemocua gateway start`")
	}
	if err := m.Prepare(ctx, v); err != nil {
		return err
	}
	if v.Lifecycle != LifecycleStopping {
		v.Lifecycle = LifecycleStopping
		v.DestroyStage = ""
		if err := m.saveManifest(*v); err != nil {
			return fmt.Errorf("record gateway stop transition: %w", err)
		}
	}
	observed, found, err := m.observedCurrentService(ctx, *v)
	if err != nil {
		return err
	}
	if found {
		if err := m.stopObservedService(ctx, observed, v.DatabasePath, v.Port, nil); err != nil {
			return err
		}
	}
	if err := m.VerifyStopped(ctx, *v); err != nil {
		return err
	}
	v.ProcessID = 0
	v.Lifecycle = LifecycleStopped
	return m.saveManifest(*v)
}

func (m *Manager) RemoveService(ctx context.Context, v Manifest) error {
	copy := v
	if copy.Lifecycle == LifecycleDestroying {
		m.defaults()
		if err := m.Prepare(ctx, &copy); err != nil {
			return err
		}
		observed, found, err := m.observedCurrentService(ctx, copy)
		if err != nil {
			return err
		}
		if found {
			if err := m.stopObservedService(ctx, observed, copy.DatabasePath, copy.Port, nil); err != nil {
				return err
			}
		}
		if err := m.VerifyStopped(ctx, copy); err != nil {
			return err
		}
	} else if err := m.Stop(ctx, &copy); err != nil {
		return err
	}
	if copy.ServiceFile != "" {
		root, err := canonicalGatewayRoot(false)
		if err != nil {
			return err
		}
		var link string
		switch copy.ServiceManager {
		case "launchd":
			link = filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", filepath.Base(copy.ServiceFile))
		case "systemd-user":
			link = filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", filepath.Base(copy.ServiceFile))
		case "standalone":
			// The fallback has no installed service link.
		default:
			return errors.New("unknown managed gateway service manager")
		}
		if link != "" {
			if err := removeManagedLink(link, root); err != nil {
				return err
			}
		}
	}
	return nil
}

// VerifyStopped proves that no managed service, process, listener, or database
// user remains before the caller removes durable gateway state.
func (m *Manager) VerifyStopped(ctx context.Context, v Manifest) error {
	m.defaults()
	if err := v.ValidateCompatible(); err != nil {
		return err
	}
	databasePath := v.DatabasePath
	if databasePath == "" {
		databasePath = filepath.Join(v.DataDir, "openshell.db")
	}
	services, err := m.ServiceController.Services(ctx, serviceInspectionManager(v), m.UID)
	if err != nil {
		return err
	}
	for _, service := range services {
		root := mustCanonicalGatewayRoot()
		if service.Loaded && (service.Identity == v.ServiceIdentity || serviceUsesRoot(service, root, databasePath, m.UID) || serviceDefinitionInsideRoot(service, root)) {
			return fmt.Errorf("gateway service %s is still loaded", service.Identity)
		}
	}
	users, err := m.ProcessInspector.DatabaseUsers(ctx, databasePath)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		return fmt.Errorf("gateway database remains in use by PID(s) %s", formatPIDs(users))
	}
	listeners, err := m.ProcessInspector.ListenerPIDs(ctx, v.Port)
	if err != nil {
		return err
	}
	if len(listeners) > 0 {
		return fmt.Errorf("gateway port %d remains in use by PID(s) %s", v.Port, formatPIDs(listeners))
	}
	return nil
}
