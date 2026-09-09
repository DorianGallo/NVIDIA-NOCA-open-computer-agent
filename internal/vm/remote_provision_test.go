// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestBuildDesktopInstallScriptRequiresUsernameAndPassword(t *testing.T) {
	_, err := BuildDesktopInstallScript(DesktopInstallOptions{})
	if err == nil {
		t.Fatal("BuildDesktopInstallScript() error = nil, want validation error")
	}
	if !strings.Contains(err.Error(), "username, home directory, and VNC password are required") {
		t.Fatalf("BuildDesktopInstallScript() error = %q, want validation message", err)
	}
}

func TestSSHDesktopProvisionerRejectsUnsupportedOS(t *testing.T) {
	provisioner := SSHDesktopProvisioner{
		Dial: func(ctx context.Context, network, addr string, config *ssh.ClientConfig) (sshClient, error) {
			return fakeSSHProvisionClient{}, nil
		},
		RunCommand: func(_ context.Context, _ sshClient, cmd string) (string, error) {
			if cmd != "cat /etc/os-release" {
				t.Fatalf("RunCommand() cmd = %q, want os-release probe", cmd)
			}
			return "ID=plan9\nVERSION_ID=1", nil
		},
	}

	_, err := provisioner.Provision(context.Background(), AddOptions{
		Address:  "10.0.0.10",
		Port:     22,
		Username: "ubuntu",
		Password: "ssh-secret",
	})
	if err == nil {
		t.Fatal("Provision() error = nil, want unsupported OS")
	}
	if !strings.Contains(err.Error(), "unsupported target OS") {
		t.Fatalf("Provision() error = %q, want unsupported OS message", err)
	}
}

func TestIsSupportedLinuxDesktopOSFamilies(t *testing.T) {
	tests := []struct {
		name      string
		release   string
		supported bool
	}{
		{name: "ubuntu", release: "ID=ubuntu\nVERSION_ID=24.04", supported: true},
		{name: "debian", release: "ID=debian\nVERSION_ID=12", supported: true},
		{name: "fedora", release: "ID=fedora\nVERSION_ID=40", supported: true},
		{name: "rhel like", release: "ID=rocky\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=9", supported: true},
		{name: "arch", release: "ID=arch", supported: true},
		{name: "manjaro like arch", release: "ID=manjaro\nID_LIKE=arch", supported: true},
		{name: "opensuse", release: "ID=opensuse-leap\nID_LIKE=\"suse opensuse\"", supported: true},
		{name: "unsupported", release: "ID=plan9", supported: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isSupportedLinuxDesktopOS(tt.release); got != tt.supported {
				t.Fatalf("isSupportedLinuxDesktopOS(%q) = %v, want %v", tt.release, got, tt.supported)
			}
		})
	}
}

func TestSSHDesktopProvisionerWrapsOSReleaseProbeFailureAsUnsupportedTarget(t *testing.T) {
	provisioner := SSHDesktopProvisioner{
		Dial: func(ctx context.Context, network, addr string, config *ssh.ClientConfig) (sshClient, error) {
			return fakeSSHProvisionClient{}, nil
		},
		RunCommand: func(_ context.Context, _ sshClient, cmd string) (string, error) {
			if cmd != "cat /etc/os-release" {
				t.Fatalf("RunCommand() cmd = %q, want os-release probe", cmd)
			}
			return "", fmt.Errorf("Process exited with status 1")
		},
	}

	_, err := provisioner.Provision(context.Background(), AddOptions{
		Address:  "10.0.0.10",
		Port:     22,
		Username: "ubuntu",
		Password: "ssh-secret",
	})
	if err == nil {
		t.Fatal("Provision() error = nil, want unsupported target error")
	}
	if !strings.Contains(err.Error(), "unsupported target OS") {
		t.Fatalf("Provision() error = %q, want unsupported target OS guidance", err)
	}
}

func TestSSHDesktopProvisionerReturnsDesktopMetadataAndUsesSudo(t *testing.T) {
	var commands []string
	provisioner := SSHDesktopProvisioner{
		Dial: func(ctx context.Context, network, addr string, config *ssh.ClientConfig) (sshClient, error) {
			if network != "tcp" {
				t.Fatalf("Dial() network = %q, want tcp", network)
			}
			if addr != "10.0.0.10:22" {
				t.Fatalf("Dial() addr = %q, want 10.0.0.10:22", addr)
			}
			if config.User != "ubuntu" {
				t.Fatalf("Dial() user = %q, want ubuntu", config.User)
			}
			return fakeSSHProvisionClient{}, nil
		},
		RunCommand: func(_ context.Context, _ sshClient, cmd string) (string, error) {
			commands = append(commands, cmd)
			if len(commands) == 1 {
				return "ID=debian\nVERSION_ID=12", nil
			}
			if len(commands) == 2 {
				return "/srv/users/ubuntu\n", nil
			}
			return "", nil
		},
	}

	result, err := provisioner.Provision(context.Background(), AddOptions{
		Address:  "10.0.0.10",
		Port:     22,
		Username: "ubuntu",
		Password: "ssh-secret",
	})
	if err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	if result.OS != "debian-12" || result.DesktopType != "vnc" || result.DesktopHost != "10.0.0.10" || result.DesktopPort != defaultVNCPort || result.DesktopWebURL != "http://10.0.0.10:6080/vnc.html?autoconnect=true&resize=scale" {
		t.Fatalf("Provision() result = %#v, want VNC desktop metadata", result)
	}
	if got := len(result.DesktopPassword); got != defaultVNCPasswordLen {
		t.Fatalf("len(result.DesktopPassword) = %d, want %d", got, defaultVNCPasswordLen)
	}
	if len(commands) != 3 {
		t.Fatalf("len(commands) = %d, want 3", len(commands))
	}
	if commands[0] != "cat /etc/os-release" {
		t.Fatalf("commands[0] = %q, want os-release probe", commands[0])
	}
	if commands[1] != `printf '%s\n' "$HOME"` {
		t.Fatalf("commands[1] = %q, want home directory probe", commands[1])
	}
	if !strings.Contains(commands[2], "sudo -S") {
		t.Fatalf("commands[2] = %q, want sudo execution", commands[2])
	}
	if !strings.Contains(commands[2], "nemocua-desktop-install.sh") {
		t.Fatalf("commands[2] = %q, want staged desktop install script", commands[2])
	}
	script := stagedDesktopScript(t, commands[2])
	if !strings.Contains(script, "nemocua-novnc.service") || !strings.Contains(script, "websockify") {
		t.Fatalf("staged script = %q, want noVNC provisioning", script)
	}
}

func stagedDesktopScript(t *testing.T, command string) string {
	t.Helper()
	prefix := "printf '%s' '"
	after, ok := strings.CutPrefix(command, prefix)
	if !ok {
		t.Fatalf("command = %q, want staged script prefix", command)
	}
	encoded, _, ok := strings.Cut(after, "' | base64 -d >/tmp/nemocua-desktop-install.sh")
	if !ok {
		t.Fatalf("command = %q, want staged script delimiter", command)
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode staged script: %v", err)
	}
	return string(decoded)
}

func TestSSHDesktopProvisionerHonorsContextCancellationDuringDial(t *testing.T) {
	provisioner := SSHDesktopProvisioner{
		Dial: func(ctx context.Context, network, addr string, config *ssh.ClientConfig) (sshClient, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := provisioner.Provision(ctx, AddOptions{
		Address:  "10.0.0.10",
		Port:     22,
		Username: "ubuntu",
		Password: "ssh-secret",
	})
	if err == nil {
		t.Fatal("Provision() error = nil, want context cancellation")
	}
	if !strings.Contains(err.Error(), context.Canceled.Error()) {
		t.Fatalf("Provision() error = %v, want context cancellation", err)
	}
}

type fakeSSHProvisionClient struct{}

func (fakeSSHProvisionClient) Close() error { return nil }
func (fakeSSHProvisionClient) NewSession() (sshSession, error) {
	return nil, fmt.Errorf("unexpected NewSession call")
}
