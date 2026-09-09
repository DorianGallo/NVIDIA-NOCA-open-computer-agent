// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

type DesktopProvisioner interface {
	Provision(context.Context, AddOptions) (DesktopProvisionResult, error)
}

type SSHDesktopProvisioner struct {
	Dial       sshDialFunc
	RunCommand func(context.Context, sshClient, string) (string, error)
}

func (p SSHDesktopProvisioner) Provision(ctx context.Context, opts AddOptions) (DesktopProvisionResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	config := &ssh.ClientConfig{
		User:            opts.Username,
		Auth:            passwordAuthMethods(opts.Password),
		HostKeyCallback: managedHostKeyCallback(),
	}

	conn, err := p.dial()(ctx, "tcp", targetAddress(opts.Address, opts.Port), config)
	if err != nil {
		return DesktopProvisionResult{}, fmt.Errorf("connect for desktop provisioning: %w", err)
	}
	defer func() { _ = conn.Close() }()

	osRelease, err := p.runCommand()(ctx, conn, `cat /etc/os-release`)
	if err != nil {
		return DesktopProvisionResult{}, fmt.Errorf("unsupported target OS for vm add desktop provisioning: unable to read /etc/os-release: %w", err)
	}
	if !isSupportedLinuxDesktopOS(osRelease) {
		return DesktopProvisionResult{}, fmt.Errorf("unsupported target OS for vm add desktop provisioning: supported families are Debian/Ubuntu, Fedora/RHEL, Arch/Manjaro, and openSUSE/SLES")
	}
	homeDir, err := p.runCommand()(ctx, conn, `printf '%s\n' "$HOME"`)
	if err != nil {
		return DesktopProvisionResult{}, fmt.Errorf("detect target home directory: %w", err)
	}
	homeDir = strings.TrimSpace(homeDir)
	if homeDir == "" {
		return DesktopProvisionResult{}, fmt.Errorf("detect target home directory: empty home directory")
	}

	vncPassword := randomSecret(defaultVNCPasswordLen)
	script, err := BuildDesktopInstallScript(DesktopInstallOptions{
		Username:    opts.Username,
		HomeDir:     homeDir,
		VNCPassword: vncPassword,
	})
	if err != nil {
		return DesktopProvisionResult{}, err
	}
	if _, err := p.runCommand()(ctx, conn, buildSudoProvisionCommand(opts.Password, script)); err != nil {
		return DesktopProvisionResult{}, fmt.Errorf("provision desktop: %w", err)
	}

	return DesktopProvisionResult{
		OS:              detectOSRelease(osRelease),
		DesktopType:     "vnc",
		DesktopHost:     opts.Address,
		DesktopPort:     defaultVNCPort,
		DesktopPassword: vncPassword,
		DesktopWebURL:   desktopWebURL(opts.Address),
	}, nil
}

func (p SSHDesktopProvisioner) dial() sshDialFunc {
	if p.Dial != nil {
		return p.Dial
	}
	return SSHValidator{}.dial()
}

func (p SSHDesktopProvisioner) runCommand() func(context.Context, sshClient, string) (string, error) {
	if p.RunCommand != nil {
		return p.RunCommand
	}
	return runSSHCommand
}

func buildSudoProvisionCommand(password, script string) string {
	passwordB64 := base64.StdEncoding.EncodeToString([]byte(password))
	scriptB64 := base64.StdEncoding.EncodeToString([]byte(script))
	return fmt.Sprintf(
		"printf '%%s' '%s' | base64 -d >/tmp/nemocua-desktop-install.sh && chmod 700 /tmp/nemocua-desktop-install.sh && printf '%%s\\n' '%s' | base64 -d | sudo -S /bin/bash /tmp/nemocua-desktop-install.sh && rm -f /tmp/nemocua-desktop-install.sh",
		scriptB64,
		passwordB64,
	)
}

func buildPasswordlessSudoProvisionCommand(script string) string {
	scriptB64 := base64.StdEncoding.EncodeToString([]byte(script))
	return fmt.Sprintf(
		"printf '%%s' '%s' | base64 -d >/tmp/nemocua-desktop-install.sh && chmod 700 /tmp/nemocua-desktop-install.sh && sudo /bin/bash /tmp/nemocua-desktop-install.sh && rm -f /tmp/nemocua-desktop-install.sh",
		scriptB64,
	)
}

func isSupportedLinuxDesktopOS(contents string) bool {
	values := osReleaseValues(contents)
	ids := strings.Fields(strings.ToLower(values["ID"] + " " + values["ID_LIKE"]))
	for _, id := range ids {
		switch id {
		case "debian", "ubuntu", "fedora", "rhel", "centos", "rocky", "almalinux", "arch", "manjaro", "opensuse", "opensuse-leap", "opensuse-tumbleweed", "sles", "suse":
			return true
		}
	}
	return false
}

func detectOSRelease(contents string) string {
	values := osReleaseValues(contents)
	id := strings.ToLower(values["ID"])
	version := values["VERSION_ID"]
	if id == "" {
		id = "unknown"
	}
	if version == "" {
		return id
	}
	return fmt.Sprintf("%s-%s", id, version)
}

func osReleaseValues(contents string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(contents, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[key] = strings.Trim(value, `"`)
	}
	return values
}

func runSSHCommand(ctx context.Context, client sshClient, cmd string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	session, err := sessionWithContext(ctx, client)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	defer func() { _ = session.Close() }()

	realSession, ok := session.(realSSHSession)
	if !ok {
		return "", fmt.Errorf("unsupported ssh session %T", session)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	realSession.Session.Stdout = &stdout
	realSession.Session.Stderr = &stderr

	if err := runWithContext(ctx, session, client, cmd); err != nil {
		if stderr.Len() > 0 {
			return stdout.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return stdout.String(), err
	}
	return stdout.String(), nil
}
