// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nvidia/nemocua-cli/internal/config"
	"github.com/nvidia/nemocua-cli/internal/strutil"
)

const (
	defaultCreateCPUs          = 6
	defaultCreateMemory        = "8G"
	defaultCreateDisk          = "40G"
	defaultCreateTimeout       = 20 * time.Minute
	defaultCreateDisplayOS     = "ubuntu-24.04"
	defaultCreateUsername      = "ubuntu"
	defaultSSHPort             = 22
	defaultVNCPort             = 5901
	defaultNoVNCPort           = 6080
	defaultPasswordLength      = 16
	defaultVNCPasswordLen      = defaultPasswordLength
	defaultServiceAuthTokenLen = defaultPasswordLength * 2
	defaultSSHValidateRetries  = 12
	defaultSSHValidateDelay    = 5 * time.Second
	rollbackCleanupTimeout     = 30 * time.Second
	defaultMultipassBaseName   = "nemocua-vm-base"
)

var (
	noVNCPortsMu sync.Mutex
	noVNCPorts   = map[string]int{}
)

type Multipass interface {
	Check(context.Context) error
	Launch(context.Context, LaunchOptions) error
	InstanceState(context.Context, string) (MultipassInstanceState, error)
	Clone(context.Context, string, string) error
	Start(context.Context, string) error
	Stop(context.Context, string) error
	WaitForCloudInit(context.Context, string) error
	Exec(context.Context, string, ...string) error
	Info(context.Context, string) (MultipassInfo, error)
	Delete(context.Context, string) error
}

type SandboxLinkRecord struct {
	ID           string
	LinkedVM     string
	LinkedVMHost string
}

type SandboxLinkStore interface {
	LoadSandboxLinks() ([]SandboxLinkRecord, error)
	SaveSandboxLinks([]SandboxLinkRecord) error
}

type ServicePackages interface {
	Ensure(context.Context, string, string) (ServicePackageRef, error)
}

type ProgressServicePackages interface {
	EnsureWithProgress(context.Context, string, string, ServicePackageProgressFunc) (ServicePackageRef, error)
}

type ServiceInstaller interface {
	Install(context.Context, InstallOptions) error
}

type ServiceAuthRefresher interface {
	RefreshServiceAuth(context.Context, ServiceAuthOptions) error
}

type ServiceStatusChecker interface {
	ServicesActive(context.Context, ServiceStatusOptions) (bool, error)
}

type Manager struct {
	Store                   *Store
	Multipass               Multipass
	SandboxLinkStore        SandboxLinkStore
	ResetSandboxBaseHost    func(context.Context, string) error
	Validator               Validator
	DesktopProvisioner      DesktopProvisioner
	PlatformDetector        PlatformDetector
	ServicePackages         ServicePackages
	ServiceInstaller        ServiceInstaller
	ServiceStatusChecker    ServiceStatusChecker
	Now                     func() time.Time
	PerformanceNow          func() time.Time
	IDGenerator             func() string
	PasswordGenerator       func() string
	VNCPassword             string
	SSHValidationAttempts   int
	SSHValidationRetryDelay time.Duration
}

func NewManager(store *Store, multipass Multipass, validator Validator) *Manager {
	if validator == nil {
		validator = SSHValidator{Timeout: 30 * time.Second}
	}
	return &Manager{
		Store:                   store,
		Multipass:               multipass,
		Validator:               validator,
		DesktopProvisioner:      SSHDesktopProvisioner{},
		PlatformDetector:        SSHPlatformDetector{},
		ServicePackages:         defaultServicePackages(),
		ServiceInstaller:        NewRemoteServiceInstaller(),
		ServiceStatusChecker:    NewRemoteServiceInstaller(),
		Now:                     time.Now,
		IDGenerator:             func() string { return fmt.Sprintf("vm-%d", time.Now().UnixNano()) },
		PasswordGenerator:       func() string { return randomSecret(defaultPasswordLength) },
		SSHValidationAttempts:   defaultSSHValidateRetries,
		SSHValidationRetryDelay: defaultSSHValidateDelay,
	}
}

func defaultServicePackages() ServicePackageManager {
	return ServicePackageManager{
		CacheDir:      config.ServicePackagesCacheDir(),
		ReleaseAPIURL: defaultServiceReleaseAPIURL,
		HTTPClient:    &http.Client{Timeout: ServicePackageHTTPTimeout},
	}
}

func randomSecret(length int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	buf := make([]byte, length)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("nemocua-%d", time.Now().UnixNano())
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}

func formatCreatePerformanceDuration(duration time.Duration) string {
	if duration <= 0 {
		return "0s"
	}
	rounded := duration.Round(100 * time.Millisecond)
	if rounded == 0 {
		return "<100ms"
	}
	return rounded.String()
}

func (m *Manager) Create(ctx context.Context, opts CreateOptions) (record Record, err error) {
	progress := func(kind CreateProgressKind, stage CreateProgressStage, message string) {
		if opts.Progress != nil {
			opts.Progress(CreateProgressEvent{
				Kind:    kind,
				Stage:   stage,
				Message: message,
			})
		}
	}

	if m == nil {
		return Record{}, fmt.Errorf("manager is required")
	}
	if m.Store == nil {
		return Record{}, fmt.Errorf("store is required")
	}
	if m.Multipass == nil {
		return Record{}, fmt.Errorf("multipass client is required")
	}
	if m.Validator == nil {
		return Record{}, fmt.Errorf("validator is required")
	}
	if m.Now == nil {
		m.Now = time.Now
	}
	performanceNow := m.PerformanceNow
	if performanceNow == nil {
		performanceNow = time.Now
	}
	if m.IDGenerator == nil {
		m.IDGenerator = func() string { return fmt.Sprintf("vm-%d", time.Now().UnixNano()) }
	}
	if m.PasswordGenerator == nil {
		m.PasswordGenerator = func() string { return randomSecret(defaultPasswordLength) }
	}
	if m.SSHValidationAttempts <= 0 {
		m.SSHValidationAttempts = defaultSSHValidateRetries
	}
	if m.SSHValidationRetryDelay < 0 {
		m.SSHValidationRetryDelay = 0
	}
	progress(CreateProgressMilestone, CreateProgressStageCheckMultipass, "checking Multipass availability")
	if err = m.Multipass.Check(ctx); err != nil {
		return Record{}, err
	}
	requestedServicesVersion := strings.TrimSpace(opts.NeMoCUAServicesVersion)

	finalID := m.IDGenerator()
	username := defaultCreateUsername
	password := m.PasswordGenerator()
	vncPassword := m.VNCPassword
	if vncPassword == "" {
		vncPassword = m.PasswordGenerator()
	}
	serviceAuthToken := randomSecret(defaultServiceAuthTokenLen)
	now := m.Now()

	if err = m.Store.EnsureNameAvailable(finalID, ""); err != nil {
		return Record{}, err
	}

	baseState, stateErr := m.Multipass.InstanceState(ctx, defaultMultipassBaseName)
	baseExists := stateErr == nil
	switch {
	case stateErr == nil && baseState != MultipassStateStopped:
		return Record{}, fmt.Errorf("Multipass base VM %q must be stopped before cloning; current state is %q", defaultMultipassBaseName, baseState)
	case stateErr == nil:
		progress(CreateProgressDetail, CreateProgressStageCheckMultipass, fmt.Sprintf("found stopped Multipass base VM %s", defaultMultipassBaseName))
	case isMissingMultipassInstanceError(stateErr):
		progress(CreateProgressDetail, CreateProgressStageCheckMultipass, fmt.Sprintf("Multipass base VM %s was not found; provisioning it now", defaultMultipassBaseName))
	default:
		return Record{}, fmt.Errorf("check Multipass base VM %q: %w", defaultMultipassBaseName, stateErr)
	}
	var baseCreationStarted time.Time
	if !baseExists {
		baseCreationStarted = performanceNow()
	}
	var (
		baseCreationDuration time.Duration
		baseCreationComplete bool
		cloneDuration        time.Duration
		startCloneDuration   time.Duration
	)
	completeBaseCreation := func() {
		if baseExists || baseCreationComplete {
			return
		}
		baseCreationDuration = performanceNow().Sub(baseCreationStarted)
		baseCreationComplete = true
	}
	reportPerformance := func() {
		if baseExists {
			progress(CreateProgressStatistic, CreateProgressStagePrepareCloudInit, fmt.Sprintf("base VM creation: 0s (reused stopped %s)", defaultMultipassBaseName))
		} else {
			progress(CreateProgressStatistic, CreateProgressStagePrepareCloudInit, fmt.Sprintf("base VM creation: %s", formatCreatePerformanceDuration(baseCreationDuration)))
		}
		progress(CreateProgressStatistic, CreateProgressStageCloneVM, fmt.Sprintf("clone VM: %s", formatCreatePerformanceDuration(cloneDuration)))
		progress(CreateProgressStatistic, CreateProgressStageCloneVM, fmt.Sprintf("start cloned VM: %s", formatCreatePerformanceDuration(startCloneDuration)))
	}

	id := defaultMultipassBaseName
	if baseExists {
		id = finalID
	}

	launchStarted := false
	defer func() {
		if err != nil && launchStarted {
			progress(CreateProgressStart, CreateProgressStageCleanupVM, fmt.Sprintf("create failed; cleaning up Multipass VM %s", id))
			cleanupCtx, cancel := context.WithTimeout(context.Background(), rollbackCleanupTimeout)
			defer cancel()
			if cleanupErr := m.Multipass.Delete(cleanupCtx, id); cleanupErr != nil {
				if isMissingMultipassInstanceError(cleanupErr) {
					progress(CreateProgressFinish, CreateProgressStageCleanupVM, fmt.Sprintf("cleaned up Multipass VM %s", id))
					return
				}
				progress(CreateProgressDetail, CreateProgressStageCleanupVM, fmt.Sprintf("failed to clean up Multipass VM %s: %v", id, cleanupErr))
				err = errors.Join(err, fmt.Errorf("cleanup multipass vm %q: %w", id, cleanupErr))
				return
			}
			progress(CreateProgressFinish, CreateProgressStageCleanupVM, fmt.Sprintf("cleaned up Multipass VM %s", id))
		}
	}()

	if baseExists {
		progress(CreateProgressStart, CreateProgressStageCloneVM, fmt.Sprintf("cloning Multipass base VM %s as %s", defaultMultipassBaseName, finalID))
		cloneStarted := performanceNow()
		if err = m.Multipass.Clone(ctx, defaultMultipassBaseName, finalID); err != nil {
			return Record{}, err
		}
		cloneDuration = performanceNow().Sub(cloneStarted)
		launchStarted = true
		startCloneStarted := performanceNow()
		if err = m.Multipass.Start(ctx, finalID); err != nil {
			return Record{}, err
		}
		startCloneDuration = performanceNow().Sub(startCloneStarted)
		progress(CreateProgressFinish, CreateProgressStageCloneVM, fmt.Sprintf("cloned and started Multipass VM %s", finalID))
		if err = m.Multipass.Exec(ctx, finalID, "bash", "-lc", guestVNCPasswordSetupCommand(username, fmt.Sprintf("/home/%s", username), vncPassword)); err != nil {
			return Record{}, err
		}
	}

	if !baseExists {
		progress(CreateProgressMilestone, CreateProgressStagePrepareCloudInit, fmt.Sprintf("preparing cloud-init for %s", id))
		cloudInit, err := BuildCloudInit(CloudInitOptions{
			Username: username,
		})
		if err != nil {
			return Record{}, err
		}

		cloudInitPath, cleanupCloudInit, err := writeTempCloudInit(cloudInit)
		if err != nil {
			return Record{}, err
		}
		defer cleanupCloudInit()
		progress(CreateProgressDetail, CreateProgressStagePrepareCloudInit, fmt.Sprintf("cloud-init temp file: %s", cloudInitPath))

		progress(CreateProgressStart, CreateProgressStageLaunchVM, fmt.Sprintf("launching Multipass base VM %s (this can take several minutes on first boot)", id))
		launchStarted = true
		if err = m.Multipass.Launch(ctx, LaunchOptions{
			Name:          id,
			CPUs:          defaultCreateCPUs,
			Memory:        defaultCreateMemory,
			Disk:          defaultCreateDisk,
			Timeout:       defaultCreateTimeout,
			CloudInitPath: cloudInitPath,
		}); err != nil {
			return Record{}, err
		}
		progress(CreateProgressFinish, CreateProgressStageLaunchVM, fmt.Sprintf("launch complete for %s", id))
		progress(CreateProgressDetail, CreateProgressStageLaunchVM, fmt.Sprintf("waiting for cloud-init to finish on %s", id))
		if err = m.Multipass.WaitForCloudInit(ctx, id); err != nil {
			return Record{}, err
		}

		progress(CreateProgressStart, CreateProgressStageProvisionGuest, fmt.Sprintf("provisioning desktop and tools inside %s (this can take several minutes)", id))
		desktopInstallScript, err := BuildDesktopInstallScript(DesktopInstallOptions{
			Username:    username,
			HomeDir:     fmt.Sprintf("/home/%s", username),
			VNCPassword: vncPassword,
		})
		if err != nil {
			return Record{}, err
		}
		if err = m.Multipass.Exec(ctx, id, "bash", "-lc", buildPasswordlessSudoProvisionCommand(desktopInstallScript)); err != nil {
			return Record{}, err
		}
		progress(CreateProgressFinish, CreateProgressStageProvisionGuest, fmt.Sprintf("provisioned desktop and tools inside %s", id))
	}

	if err = m.Multipass.Exec(ctx, id, "bash", "-lc", guestPasswordSetupCommand(username, password)); err != nil {
		return Record{}, err
	}
	if err = m.Multipass.Exec(ctx, id, "bash", "-lc", guestSSHPasswordAuthCommand()); err != nil {
		return Record{}, err
	}

	progress(CreateProgressMilestone, CreateProgressStageDiscoverIP, fmt.Sprintf("discovering IP address for %s", id))
	info, infoErr := m.Multipass.Info(ctx, id)
	if infoErr != nil {
		err = infoErr
		return Record{}, err
	}
	progress(CreateProgressDetail, CreateProgressStageDiscoverIP, fmt.Sprintf("resolved IP address: %s", info.IPv4))

	progress(CreateProgressStart, CreateProgressStageValidateSSH, fmt.Sprintf("validating SSH connectivity to %s:%d", info.IPv4, defaultSSHPort))
	if err = m.validateSSHConnectivity(ctx, progress, info.IPv4, defaultSSHPort, username, password); err != nil {
		return Record{}, err
	}
	progress(CreateProgressFinish, CreateProgressStageValidateSSH, fmt.Sprintf("validated SSH connectivity to %s:%d", info.IPv4, defaultSSHPort))

	finalizeBaseClone := func() error {
		if baseExists {
			return nil
		}
		progress(CreateProgressStart, CreateProgressStageCloneVM, fmt.Sprintf("stopping completed Multipass base VM %s", defaultMultipassBaseName))
		if stopErr := m.Multipass.Stop(ctx, defaultMultipassBaseName); stopErr != nil {
			return stopErr
		}
		launchStarted = false
		cloneStarted := performanceNow()
		if cloneErr := m.Multipass.Clone(ctx, defaultMultipassBaseName, finalID); cloneErr != nil {
			return cloneErr
		}
		cloneDuration = performanceNow().Sub(cloneStarted)
		id = finalID
		launchStarted = true
		startCloneStarted := performanceNow()
		if startErr := m.Multipass.Start(ctx, finalID); startErr != nil {
			return startErr
		}
		startCloneDuration = performanceNow().Sub(startCloneStarted)
		progress(CreateProgressFinish, CreateProgressStageCloneVM, fmt.Sprintf("cloned and started Multipass VM %s", finalID))
		if execErr := m.Multipass.Exec(ctx, finalID, "bash", "-lc", guestVNCPasswordSetupCommand(username, fmt.Sprintf("/home/%s", username), vncPassword)); execErr != nil {
			return execErr
		}
		if execErr := m.Multipass.Exec(ctx, finalID, "bash", "-lc", guestPasswordSetupCommand(username, password)); execErr != nil {
			return execErr
		}
		if execErr := m.Multipass.Exec(ctx, finalID, "bash", "-lc", guestSSHPasswordAuthCommand()); execErr != nil {
			return execErr
		}

		progress(CreateProgressMilestone, CreateProgressStageDiscoverIP, fmt.Sprintf("discovering IP address for %s", finalID))
		finalInfo, infoErr := m.Multipass.Info(ctx, finalID)
		if infoErr != nil {
			return infoErr
		}
		info = finalInfo
		progress(CreateProgressDetail, CreateProgressStageDiscoverIP, fmt.Sprintf("resolved IP address: %s", info.IPv4))
		progress(CreateProgressStart, CreateProgressStageValidateSSH, fmt.Sprintf("validating SSH connectivity to %s:%d", info.IPv4, defaultSSHPort))
		if validateErr := m.validateSSHConnectivity(ctx, progress, info.IPv4, defaultSSHPort, username, password); validateErr != nil {
			return validateErr
		}
		progress(CreateProgressFinish, CreateProgressStageValidateSSH, fmt.Sprintf("validated SSH connectivity to %s:%d", info.IPv4, defaultSSHPort))
		return nil
	}

	if m.PlatformDetector == nil {
		return Record{}, fmt.Errorf("platform detector is required")
	}
	if m.ServicePackages == nil {
		return Record{}, fmt.Errorf("service packages manager is required")
	}
	if m.ServiceInstaller == nil {
		return Record{}, fmt.Errorf("service installer is required")
	}

	connection := SSHConnectionInfo{
		Host:     info.IPv4,
		Port:     defaultSSHPort,
		Username: username,
		Password: password,
	}
	serviceTransport := ServiceTransportMixedTLS
	progress(CreateProgressMilestone, CreateProgressStageDeployServices, "detecting target platform over SSH")
	platform, err := m.PlatformDetector.Detect(ctx, connection)
	if err != nil {
		return Record{}, err
	}
	progress(CreateProgressDetail, CreateProgressStageDeployServices, fmt.Sprintf("target platform detected: %s", platform))
	serviceTLS, err := generateServiceTLSMaterial(info.IPv4, m.Now())
	if err != nil {
		return Record{}, fmt.Errorf("generate service TLS certificate: %w", err)
	}
	refreshServicesOnNewClone := func() error {
		if baseExists {
			return nil
		}
		refresher, ok := m.ServiceInstaller.(ServiceAuthRefresher)
		if !ok {
			return fmt.Errorf("service installer does not support starting cloned NeMoCUA services")
		}
		serviceTLS, err = generateServiceTLSMaterial(info.IPv4, m.Now())
		if err != nil {
			return fmt.Errorf("generate service TLS certificate for cloned VM: %w", err)
		}
		progress(CreateProgressMilestone, CreateProgressStageDeployServices, fmt.Sprintf("starting NeMoCUA services on cloned VM %s", id))
		return refresher.RefreshServiceAuth(ctx, ServiceAuthOptions{
			Connection: SSHConnectionInfo{
				Host:     info.IPv4,
				Port:     defaultSSHPort,
				Username: username,
				Password: password,
			},
			Platform:         platform,
			ServiceAuthToken: serviceAuthToken,
			ServiceTLS:       serviceTLS,
			Progress: func(message string) {
				progress(CreateProgressDetail, CreateProgressStageDeployServices, message)
			},
		})
	}

	if m.ServiceStatusChecker != nil {
		progress(CreateProgressMilestone, CreateProgressStageDeployServices, fmt.Sprintf("checking NeMoCUA services status on %s:%d", info.IPv4, defaultSSHPort))
		active, err := m.ServiceStatusChecker.ServicesActive(ctx, ServiceStatusOptions{
			Connection: connection,
			Platform:   platform,
		})
		if err != nil {
			return Record{}, fmt.Errorf("check NeMoCUA services status: %w", err)
		}
		serviceAuthRefreshed := false
		if !active && baseExists {
			progress(CreateProgressDetail, CreateProgressStageDeployServices, "NeMoCUA services are not running on the cloned VM; starting the existing installation")
			refresher, ok := m.ServiceInstaller.(ServiceAuthRefresher)
			if !ok {
				return Record{}, fmt.Errorf("service installer does not support starting cloned NeMoCUA services")
			}
			if err := refresher.RefreshServiceAuth(ctx, ServiceAuthOptions{
				Connection:       connection,
				Platform:         platform,
				ServiceAuthToken: serviceAuthToken,
				ServiceTLS:       serviceTLS,
				Progress: func(message string) {
					progress(CreateProgressDetail, CreateProgressStageDeployServices, message)
				},
			}); err != nil {
				return Record{}, fmt.Errorf(
					"start NeMoCUA services from cloned base: %w; the stopped base may use an obsolete service installation, remove %q and rerun vm create to rebuild it",
					err,
					defaultMultipassBaseName,
				)
			}
			serviceAuthRefreshed = true
			active = true
		}
		if active {
			if !serviceAuthRefreshed {
				progress(CreateProgressDetail, CreateProgressStageDeployServices, "NeMoCUA services are already running; refreshing service auth token")
				refresher, ok := m.ServiceInstaller.(ServiceAuthRefresher)
				if !ok {
					return Record{}, fmt.Errorf("service installer does not support refreshing NeMoCUA service auth")
				}
				if err := refresher.RefreshServiceAuth(ctx, ServiceAuthOptions{
					Connection:       connection,
					Platform:         platform,
					ServiceAuthToken: serviceAuthToken,
					ServiceTLS:       serviceTLS,
					Progress: func(message string) {
						progress(CreateProgressDetail, CreateProgressStageDeployServices, message)
					},
				}); err != nil {
					return Record{}, err
				}
			}
			completeBaseCreation()
			if err = finalizeBaseClone(); err != nil {
				return Record{}, err
			}
			if err = refreshServicesOnNewClone(); err != nil {
				return Record{}, err
			}
			resolvedServicesVersion := ""
			if !shouldResolveLatestServicePackageVersion(requestedServicesVersion) {
				resolvedServicesVersion = strings.TrimPrefix(requestedServicesVersion, "v")
			}
			record = Record{
				ID:                     id,
				Kind:                   KindMultipass,
				DisplayName:            id,
				Address:                info.IPv4,
				Port:                   defaultSSHPort,
				Username:               username,
				Password:               password,
				DesktopType:            "vnc",
				DesktopHost:            info.IPv4,
				DesktopPort:            defaultVNCPort,
				DesktopPassword:        vncPassword,
				DesktopWebURL:          MultipassDesktopWebURL(id),
				ServiceAuthToken:       serviceAuthToken,
				ServicePlatform:        platform,
				NeMoCUAServicesVersion: resolvedServicesVersion,
				ServiceTransport:       serviceTransport,
				OS:                     strutil.FirstNonEmpty(platform, defaultCreateDisplayOS),
				Status:                 StatusReady,
				CreatedAt:              now,
				UpdatedAt:              now,
				Multipass: &MultipassDetails{
					InstanceName: id,
					CPUs:         defaultCreateCPUs,
					Memory:       defaultCreateMemory,
					Disk:         defaultCreateDisk,
				},
			}
			reportPerformance()
			progress(CreateProgressMilestone, CreateProgressStageSaveRegistry, fmt.Sprintf("saving VM %s to the local registry", id))
			if serviceTLS != nil {
				if err = saveServiceTLSCA(id, serviceTLS.CACertificate); err != nil {
					return Record{}, err
				}
			}
			if err = m.Store.Upsert(record); err != nil {
				return Record{}, err
			}
			return record, nil
		} else {
			progress(CreateProgressDetail, CreateProgressStageDeployServices, "NeMoCUA services are not currently running; deployment required")
		}
	}

	if requestedServicesVersion == "" {
		requestedServicesVersion = "latest"
	}
	progress(CreateProgressMilestone, CreateProgressStageDeployServices, fmt.Sprintf("resolving NeMoCUA services package (platform=%s, version=%s)", platform, requestedServicesVersion))
	ref, err := ensureServicePackage(ctx, m.ServicePackages, platform, requestedServicesVersion, func(message string) {
		progress(CreateProgressDetail, CreateProgressStageDeployServices, message)
	})
	if err != nil {
		return Record{}, err
	}
	progress(CreateProgressDetail, CreateProgressStageDeployServices, fmt.Sprintf("NeMoCUA services package resolved: %s", ref.FileName))
	progress(CreateProgressStart, CreateProgressStageDeployServices, fmt.Sprintf("installing NeMoCUA services package on %s:%d", info.IPv4, defaultSSHPort))
	if err = m.ServiceInstaller.Install(ctx, InstallOptions{
		Connection:       connection,
		Package:          ref,
		ServiceAuthToken: serviceAuthToken,
		ServiceTLS:       serviceTLS,
		Progress: func(message string) {
			progress(CreateProgressDetail, CreateProgressStageDeployServices, message)
		},
	}); err != nil {
		return Record{}, err
	}
	progress(CreateProgressFinish, CreateProgressStageDeployServices, "NeMoCUA services package deployed")

	completeBaseCreation()
	if err = finalizeBaseClone(); err != nil {
		return Record{}, err
	}
	if err = refreshServicesOnNewClone(); err != nil {
		return Record{}, err
	}

	record = Record{
		ID:                     id,
		Kind:                   KindMultipass,
		DisplayName:            id,
		Address:                info.IPv4,
		Port:                   defaultSSHPort,
		Username:               username,
		Password:               password,
		DesktopType:            "vnc",
		DesktopHost:            info.IPv4,
		DesktopPort:            defaultVNCPort,
		DesktopPassword:        vncPassword,
		DesktopWebURL:          MultipassDesktopWebURL(id),
		ServiceAuthToken:       serviceAuthToken,
		ServicePlatform:        platform,
		NeMoCUAServicesVersion: ref.Version,
		ServiceTransport:       serviceTransport,
		OS:                     strutil.FirstNonEmpty(platform, defaultCreateDisplayOS),
		Status:                 StatusReady,
		CreatedAt:              now,
		UpdatedAt:              now,
		Multipass: &MultipassDetails{
			InstanceName: id,
			CPUs:         defaultCreateCPUs,
			Memory:       defaultCreateMemory,
			Disk:         defaultCreateDisk,
		},
	}

	reportPerformance()
	progress(CreateProgressMilestone, CreateProgressStageSaveRegistry, fmt.Sprintf("saving VM %s to the local registry", id))
	if serviceTLS != nil {
		if err = saveServiceTLSCA(id, serviceTLS.CACertificate); err != nil {
			return Record{}, err
		}
	}
	if err = m.Store.Upsert(record); err != nil {
		return Record{}, err
	}
	return record, nil
}

func (m *Manager) Add(ctx context.Context, opts AddOptions) (Record, error) {
	progress := func(message string) {
		if opts.Progress != nil {
			opts.Progress(message)
		}
	}
	detail := func(message string) {
		if opts.Verbose && opts.Progress != nil {
			opts.Progress("  [detail] " + message)
		}
	}

	if m == nil {
		return Record{}, fmt.Errorf("manager is required")
	}
	if m.Store == nil {
		return Record{}, fmt.Errorf("store is required")
	}
	if m.Validator == nil {
		return Record{}, fmt.Errorf("validator is required")
	}
	if m.Now == nil {
		m.Now = time.Now
	}

	requestedServicesVersion := strings.TrimSpace(opts.NeMoCUAServicesVersion)

	if err := m.Store.EnsureNameAvailable(opts.DisplayName, ""); err != nil {
		return Record{}, err
	}
	address := opts.Address
	var multipassDetails *MultipassDetails
	var provisioned DesktopProvisionResult
	if opts.Kind == KindMultipass {
		if m.Multipass == nil {
			return Record{}, fmt.Errorf("multipass client is required")
		}
		if opts.InstanceName == "" {
			return Record{}, fmt.Errorf("multipass vm add requires an instance name")
		}
		info, err := m.Multipass.Info(ctx, opts.InstanceName)
		if err != nil {
			return Record{}, err
		}
		address = info.IPv4
		multipassDetails = &MultipassDetails{InstanceName: opts.InstanceName}
	}

	totalSteps := 3
	if opts.Kind == KindBYOVM {
		totalSteps = 5
	}

	progress(fmt.Sprintf("[1/%d] Validating SSH connectivity to %s:%d", totalSteps, address, opts.Port))
	if err := m.Validator.Validate(ctx, address, opts.Port, opts.Username, opts.Password); err != nil {
		return Record{}, err
	}
	progress("[OK] SSH connectivity validated")

	now := m.Now()
	if opts.Kind == KindBYOVM {
		serviceAuthToken := randomSecret(defaultServiceAuthTokenLen)
		serviceTransport := ServiceTransportMixedTLS
		if m.PlatformDetector == nil {
			return Record{}, fmt.Errorf("platform detector is required")
		}
		if m.ServicePackages == nil {
			return Record{}, fmt.Errorf("service packages manager is required")
		}
		if m.ServiceInstaller == nil {
			return Record{}, fmt.Errorf("service installer is required")
		}

		progress("[2/5] Detecting target platform over SSH")
		platform, err := m.PlatformDetector.Detect(ctx, SSHConnectionInfo{
			Host:     address,
			Port:     opts.Port,
			Username: opts.Username,
			Password: opts.Password,
		})
		if err != nil {
			return Record{}, err
		}
		progress(fmt.Sprintf("[OK] Target platform detected: %s", platform))
		serviceTLS, err := generateServiceTLSMaterial(address, m.Now())
		if err != nil {
			return Record{}, fmt.Errorf("generate service TLS certificate: %w", err)
		}

		connection := SSHConnectionInfo{
			Host:     address,
			Port:     opts.Port,
			Username: opts.Username,
			Password: opts.Password,
		}
		serviceStatusChecked := false
		if m.ServiceStatusChecker != nil {
			serviceStatusChecked = true
			progress(fmt.Sprintf("[3/5] Checking NeMoCUA services status on %s:%d", address, opts.Port))
			active, err := m.ServiceStatusChecker.ServicesActive(ctx, ServiceStatusOptions{
				Connection: connection,
				Platform:   platform,
			})
			if err != nil {
				return Record{}, fmt.Errorf("check NeMoCUA services status: %w", err)
			}
			if active {
				progress("[OK] NeMoCUA services are already running; refreshing service auth token")
				refresher, ok := m.ServiceInstaller.(ServiceAuthRefresher)
				if !ok {
					return Record{}, fmt.Errorf("service installer does not support refreshing NeMoCUA service auth")
				}
				if err := refresher.RefreshServiceAuth(ctx, ServiceAuthOptions{
					Connection:       connection,
					Platform:         platform,
					ServiceAuthToken: serviceAuthToken,
					ServiceTLS:       serviceTLS,
					Progress: func(message string) {
						progress("  - " + message)
					},
				}); err != nil {
					return Record{}, err
				}
				record := Record{
					ID:               opts.DisplayName,
					Kind:             opts.Kind,
					DisplayName:      opts.DisplayName,
					Address:          address,
					Port:             opts.Port,
					Username:         opts.Username,
					Password:         opts.Password,
					ServiceAuthToken: serviceAuthToken,
					ServicePlatform:  platform,
					ServiceTransport: serviceTransport,
					OS:               platform,
					Status:           StatusReady,
					CreatedAt:        now,
					UpdatedAt:        now,
				}
				progress(fmt.Sprintf("[5/5] Registering VM %s", record.DisplayName))
				if serviceTLS != nil {
					if err := saveServiceTLSCA(record.ID, serviceTLS.CACertificate); err != nil {
						return Record{}, err
					}
				}
				if err := m.Store.Upsert(record); err != nil {
					return Record{}, err
				}
				progress(fmt.Sprintf("[OK] VM %s registered", record.DisplayName))
				return record, nil
			} else {
				progress("[OK] NeMoCUA services are not currently running; deployment required")
			}
		}

		if requestedServicesVersion == "" {
			requestedServicesVersion = "latest"
		}
		detail(fmt.Sprintf("Requested NeMoCUA services version: %s", requestedServicesVersion))
		if serviceStatusChecked {
			progress(fmt.Sprintf("[4/5] Deploying NeMoCUA services package (platform=%s, version=%s)", platform, requestedServicesVersion))
			progress("  - Resolving NeMoCUA services package")
		} else {
			progress(fmt.Sprintf("[3/5] Resolving NeMoCUA services package (platform=%s, version=%s)", platform, requestedServicesVersion))
		}
		ref, err := ensureServicePackage(ctx, m.ServicePackages, platform, requestedServicesVersion, func(message string) {
			progress("  - " + message)
		})
		if err != nil {
			return Record{}, err
		}
		if serviceStatusChecked {
			progress(fmt.Sprintf("  - NeMoCUA services package resolved: %s", ref.FileName))
		} else {
			progress(fmt.Sprintf("[OK] NeMoCUA services package resolved: %s", ref.FileName))
		}
		detail(fmt.Sprintf("Resolved NeMoCUA services version: %s", ref.Version))
		detail(fmt.Sprintf("NeMoCUA services package cache path: %s", ref.LocalPath))
		if serviceStatusChecked {
			progress(fmt.Sprintf("  - Installing NeMoCUA services package on %s:%d", address, opts.Port))
		} else {
			progress(fmt.Sprintf("[4/5] Installing NeMoCUA services package on %s:%d", address, opts.Port))
		}
		detail(fmt.Sprintf("Installing package %s from %s", ref.FileName, ref.LocalPath))
		if err := m.ServiceInstaller.Install(ctx, InstallOptions{
			Connection:       connection,
			Package:          ref,
			ServiceAuthToken: serviceAuthToken,
			ServiceTLS:       serviceTLS,
			Progress: func(message string) {
				progress("  - " + message)
			},
		}); err != nil {
			return Record{}, err
		}
		if serviceStatusChecked {
			progress("[OK] NeMoCUA services package deployed")
		} else {
			progress("[OK] NeMoCUA services package installed")
		}

		record := Record{
			ID:                     opts.DisplayName,
			Kind:                   opts.Kind,
			DisplayName:            opts.DisplayName,
			Address:                address,
			Port:                   opts.Port,
			Username:               opts.Username,
			Password:               opts.Password,
			ServiceAuthToken:       serviceAuthToken,
			ServicePlatform:        platform,
			NeMoCUAServicesVersion: ref.Version,
			ServiceTransport:       serviceTransport,
			OS:                     platform,
			Status:                 StatusReady,
			CreatedAt:              now,
			UpdatedAt:              now,
		}
		progress(fmt.Sprintf("[5/5] Registering VM %s", record.DisplayName))
		if serviceTLS != nil {
			if err := saveServiceTLSCA(record.ID, serviceTLS.CACertificate); err != nil {
				return Record{}, err
			}
		}
		if err := m.Store.Upsert(record); err != nil {
			return Record{}, err
		}
		progress(fmt.Sprintf("[OK] VM %s registered", record.DisplayName))
		return record, nil
	}

	if m.DesktopProvisioner == nil {
		return Record{}, fmt.Errorf("desktop provisioner is required")
	}
	if opts.Kind == KindMultipass {
		progress("[note] vm add --kind=multipass only provisions desktop access; use --kind=byovm to deploy NeMoCUA services")
	}
	progress(fmt.Sprintf("[2/%d] Provisioning desktop access on %s:%d", totalSteps, address, opts.Port))
	provisioned, err := m.DesktopProvisioner.Provision(ctx, AddOptions{
		Kind:         opts.Kind,
		DisplayName:  opts.DisplayName,
		Address:      address,
		Port:         opts.Port,
		Username:     opts.Username,
		Password:     opts.Password,
		OS:           opts.OS,
		InstanceName: opts.InstanceName,
	})
	if err != nil {
		return Record{}, err
	}
	progress("[OK] Desktop access provisioned")

	record := Record{
		ID:              opts.DisplayName,
		Kind:            opts.Kind,
		DisplayName:     opts.DisplayName,
		Address:         address,
		Port:            opts.Port,
		Username:        opts.Username,
		Password:        opts.Password,
		DesktopType:     provisioned.DesktopType,
		DesktopHost:     provisioned.DesktopHost,
		DesktopPort:     provisioned.DesktopPort,
		DesktopPassword: provisioned.DesktopPassword,
		DesktopWebURL:   desktopWebURLForKind(opts.Kind, opts.DisplayName, provisioned.DesktopHost),
		OS:              strutil.FirstNonEmpty(provisioned.OS, opts.OS),
		Status:          StatusReady,
		CreatedAt:       now,
		UpdatedAt:       now,
		Multipass:       multipassDetails,
	}
	progress(fmt.Sprintf("[3/%d] Registering VM %s", totalSteps, record.DisplayName))
	if err := m.Store.Upsert(record); err != nil {
		return Record{}, err
	}
	progress(fmt.Sprintf("[OK] VM %s registered", record.DisplayName))
	return record, nil
}

func ensureServicePackage(ctx context.Context, packages ServicePackages, platform, version string, progress ServicePackageProgressFunc) (ServicePackageRef, error) {
	if progressive, ok := packages.(ProgressServicePackages); ok {
		return progressive.EnsureWithProgress(ctx, platform, version, progress)
	}
	return packages.Ensure(ctx, platform, version)
}

func (m *Manager) Remove(ctx context.Context, id string) error {
	return m.removeOrDestroy(ctx, id, false)
}

func (m *Manager) Destroy(ctx context.Context, id string) error {
	return m.removeOrDestroy(ctx, id, true)
}

func (m *Manager) removeOrDestroy(ctx context.Context, id string, destroyInstance bool) error {
	if m == nil {
		return fmt.Errorf("manager is required")
	}
	if m.Store == nil {
		return fmt.Errorf("store is required")
	}
	record, err := m.Store.Get(id)
	if err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if err := m.cleanupLinkedSandboxes(ctx, record.ID); err != nil {
		return err
	}

	if destroyInstance && record.Kind == KindMultipass {
		if m.Multipass == nil {
			return fmt.Errorf("multipass client is required")
		}
		instanceName := recordMultipassInstanceName(record)
		if instanceName == "" {
			return fmt.Errorf("multipass instance name is required")
		}
		if err := m.Multipass.Delete(ctx, instanceName); err != nil && !isMissingMultipassInstanceError(err) {
			return err
		}
	}
	if err := deleteServiceTLSCA(record.ID); err != nil {
		return err
	}
	return m.Store.Delete(id)
}

func recordMultipassInstanceName(record Record) string {
	if record.Multipass != nil && record.Multipass.InstanceName != "" {
		return record.Multipass.InstanceName
	}
	if record.DisplayName != "" {
		return record.DisplayName
	}
	return record.ID
}

func (m *Manager) cleanupLinkedSandboxes(ctx context.Context, vmID string) error {
	if m.SandboxLinkStore == nil {
		return nil
	}
	if m.ResetSandboxBaseHost == nil {
		return fmt.Errorf("sandbox base host resetter is required")
	}

	sandboxRecords, err := m.SandboxLinkStore.LoadSandboxLinks()
	if err != nil {
		return err
	}
	updatedRecords := append([]SandboxLinkRecord(nil), sandboxRecords...)
	updated := false
	for i := range updatedRecords {
		if updatedRecords[i].LinkedVM != vmID {
			continue
		}
		if err := m.ResetSandboxBaseHost(ctx, updatedRecords[i].ID); err != nil {
			return err
		}
		updatedRecords[i].LinkedVM = ""
		updatedRecords[i].LinkedVMHost = ""
		updated = true
	}
	if !updated {
		return nil
	}
	if err := m.SandboxLinkStore.SaveSandboxLinks(updatedRecords); err != nil {
		return err
	}
	return nil
}

func (m *Manager) List(_ context.Context) ([]Record, error) {
	if m == nil || m.Store == nil {
		return nil, fmt.Errorf("store is required")
	}
	return m.Store.List()
}

func writeTempCloudInit(contents string) (string, func(), error) {
	f, err := os.CreateTemp("", "nemocua-cloud-init-*.yaml")
	if err != nil {
		return "", func() {}, fmt.Errorf("create cloud-init temp file: %w", err)
	}

	name := f.Name()
	cleanup := func() {
		_ = os.Remove(name)
	}

	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		cleanup()
		return "", func() {}, fmt.Errorf("restrict cloud-init temp file permissions: %w", err)
	}

	if _, err := f.WriteString(contents); err != nil {
		_ = f.Close()
		cleanup()
		return "", func() {}, fmt.Errorf("write cloud-init temp file: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return "", func() {}, fmt.Errorf("sync cloud-init temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("close cloud-init temp file: %w", err)
	}

	return name, cleanup, nil
}

func desktopWebURL(host string) string {
	if host == "" {
		return ""
	}
	return fmt.Sprintf("http://%s:%d/vnc.html?autoconnect=true&resize=scale", host, defaultNoVNCPort)
}

func desktopWebURLForKind(kind Kind, id, host string) string {
	if kind == KindMultipass {
		return MultipassDesktopWebURL(id)
	}
	return desktopWebURL(host)
}

func MultipassDesktopWebURL(id string) string {
	port := MultipassNoVNCLocalPort(id)
	if port <= 0 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d/vnc.html?autoconnect=true&resize=scale", port)
}

func MultipassNoVNCLocalPort(id string) int {
	port, err := AllocateNoVNCPortForID(id)
	if err != nil {
		return 0
	}
	return port
}

func AllocateNoVNCPortForID(id string) (int, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return 0, fmt.Errorf("allocate noVNC local port: vm id is required")
	}

	noVNCPortsMu.Lock()
	defer noVNCPortsMu.Unlock()
	if port := noVNCPorts[id]; port > 0 {
		return port, nil
	}

	for range 20 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, fmt.Errorf("allocate noVNC local port for %s: %w", id, err)
		}
		addr, ok := ln.Addr().(*net.TCPAddr)
		closeErr := ln.Close()
		if !ok || addr.Port <= 0 || addr.Port > 65535 {
			return 0, fmt.Errorf("allocate noVNC local port for %s: unexpected listener address %s", id, ln.Addr())
		}
		if closeErr != nil {
			return 0, fmt.Errorf("allocate noVNC local port for %s: close probe listener: %w", id, closeErr)
		}
		if noVNCPortAllocated(addr.Port) {
			continue
		}
		noVNCPorts[id] = addr.Port
		return addr.Port, nil
	}
	return 0, fmt.Errorf("allocate noVNC local port for %s: exhausted unique port attempts", id)
}

func noVNCPortAllocated(port int) bool {
	for _, allocated := range noVNCPorts {
		if allocated == port {
			return true
		}
	}
	return false
}

func guestPasswordSetupCommand(username, password string) string {
	return fmt.Sprintf("echo '%s:%s' | sudo chpasswd", username, password)
}

func guestSSHPasswordAuthCommand() string {
	return "sudo install -d -m 0755 /etc/ssh/sshd_config.d && sudo rm -f /etc/ssh/sshd_config.d/99-nemocua-password-auth.conf && printf '%s\\n' 'PasswordAuthentication yes' 'KbdInteractiveAuthentication yes' | sudo tee /etc/ssh/sshd_config.d/00-nemocua-password-auth.conf >/dev/null && sudo sshd -t && sudo systemctl restart ssh"
}
func (m *Manager) validateSSHConnectivity(ctx context.Context, progress func(CreateProgressKind, CreateProgressStage, string), host string, port int, username, password string) error {
	var lastErr error
	for attempt := 1; attempt <= m.SSHValidationAttempts; attempt++ {
		if err := m.Validator.Validate(ctx, host, port, username, password); err == nil {
			return nil
		} else {
			lastErr = err
		}

		if attempt == m.SSHValidationAttempts {
			break
		}
		progress(CreateProgressDetail, CreateProgressStageValidateSSH, fmt.Sprintf("ssh validation attempt %d/%d failed: %v; retrying", attempt, m.SSHValidationAttempts, lastErr))
		if err := sleepContext(ctx, m.SSHValidationRetryDelay); err != nil {
			return err
		}
	}
	return lastErr
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
