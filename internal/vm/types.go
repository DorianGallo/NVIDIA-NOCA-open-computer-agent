// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import "time"

type Kind string

const (
	KindMultipass Kind = "multipass"
	KindBYOVM     Kind = "byovm"
)

type Status string

const (
	StatusReady       Status = "ready"
	StatusStopped     Status = "stopped"
	StatusUnreachable Status = "unreachable"
)

type ServiceTransport string

const (
	ServiceTransportMixedTLS ServiceTransport = "mixed-tls"
)

type MultipassDetails struct {
	InstanceName string `yaml:"instance_name"`
	CPUs         int    `yaml:"cpus"`
	Memory       string `yaml:"memory"`
	Disk         string `yaml:"disk"`
}

type Record struct {
	ID                     string            `yaml:"id"`
	Kind                   Kind              `yaml:"kind"`
	DisplayName            string            `yaml:"display_name"`
	Address                string            `yaml:"address"`
	Port                   int               `yaml:"port"`
	Username               string            `yaml:"username"`
	Password               string            `yaml:"password"`
	DesktopType            string            `yaml:"desktop_type,omitempty"`
	DesktopHost            string            `yaml:"desktop_host,omitempty"`
	DesktopPort            int               `yaml:"desktop_port,omitempty"`
	DesktopPassword        string            `yaml:"desktop_password,omitempty"`
	DesktopWebURL          string            `yaml:"desktop_web_url,omitempty"`
	ServiceAuthToken       string            `yaml:"service_auth_token,omitempty"`
	ServicePlatform        string            `yaml:"service_platform,omitempty"`
	NeMoCUAServicesVersion string            `yaml:"nemocua_services_version,omitempty"`
	ServiceTransport       ServiceTransport  `yaml:"service_transport,omitempty"`
	WindowsPythonPath      string            `yaml:"windows_python_path,omitempty"`
	OS                     string            `yaml:"os"`
	Status                 Status            `yaml:"status"`
	CreatedAt              time.Time         `yaml:"created_at"`
	UpdatedAt              time.Time         `yaml:"updated_at"`
	Multipass              *MultipassDetails `yaml:"multipass,omitempty"`
}

type CreateProgressKind string

const (
	CreateProgressMilestone CreateProgressKind = "milestone"
	CreateProgressDetail    CreateProgressKind = "detail"
	CreateProgressStart     CreateProgressKind = "start"
	CreateProgressFinish    CreateProgressKind = "finish"
	CreateProgressStatistic CreateProgressKind = "statistic"
)

type CreateProgressStage string

const (
	CreateProgressStageCheckMultipass   CreateProgressStage = "check_multipass"
	CreateProgressStagePrepareCloudInit CreateProgressStage = "prepare_cloud_init"
	CreateProgressStageLaunchVM         CreateProgressStage = "launch_vm"
	CreateProgressStageProvisionGuest   CreateProgressStage = "provision_guest"
	CreateProgressStageDeployServices   CreateProgressStage = "deploy_services"
	CreateProgressStageCloneVM          CreateProgressStage = "clone_vm"
	CreateProgressStageDiscoverIP       CreateProgressStage = "discover_ip"
	CreateProgressStageValidateSSH      CreateProgressStage = "validate_ssh"
	CreateProgressStageSaveRegistry     CreateProgressStage = "save_registry"
	CreateProgressStageCleanupVM        CreateProgressStage = "cleanup_vm"
)

type CreateProgressEvent struct {
	Kind    CreateProgressKind
	Stage   CreateProgressStage
	Message string
}

type CreateProgressFunc func(CreateProgressEvent)

type CreateOptions struct {
	NeMoCUAServicesVersion string
	Progress               CreateProgressFunc
}

type AddProgressFunc func(string)

type AddOptions struct {
	Kind                   Kind
	DisplayName            string
	Address                string
	Port                   int
	Username               string
	Password               string
	OS                     string
	InstanceName           string
	NeMoCUAServicesVersion string
	Verbose                bool
	Progress               AddProgressFunc
}
