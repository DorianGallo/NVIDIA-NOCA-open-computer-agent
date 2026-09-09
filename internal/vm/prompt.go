// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type TerminalPrompter struct {
	In           io.Reader
	Out          io.Writer
	IsTerminal   func() bool
	ReadPassword func() ([]byte, error)
}

func (p TerminalPrompter) PromptAdd() (AddOptions, error) {
	if p.IsTerminal != nil && !p.IsTerminal() {
		return AddOptions{}, fmt.Errorf("vm add requires an interactive terminal")
	}
	if p.In == nil {
		return AddOptions{}, fmt.Errorf("prompt input is required")
	}
	if p.Out == nil {
		return AddOptions{}, fmt.Errorf("prompt output is required")
	}
	if p.ReadPassword == nil {
		return AddOptions{}, fmt.Errorf("password reader is required")
	}

	reader := bufio.NewReader(p.In)
	ask := func(label string) (string, error) {
		if _, err := fmt.Fprintf(p.Out, "%s: ", label); err != nil {
			return "", err
		}
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}

	kindRaw, err := ask("Kind (multipass|byovm)")
	if err != nil {
		return AddOptions{}, err
	}
	kind := Kind(strings.ToLower(kindRaw))
	if kind != KindMultipass && kind != KindBYOVM {
		return AddOptions{}, fmt.Errorf("invalid vm kind %q", kindRaw)
	}
	if kind == KindMultipass {
		if _, err := fmt.Fprintln(p.Out, "Note: vm add kind multipass only provisions desktop access; use kind byovm to deploy NeMoCUA services."); err != nil {
			return AddOptions{}, err
		}
	}

	displayName, err := ask("Display name")
	if err != nil {
		return AddOptions{}, err
	}
	address, err := ask("Host or IP")
	if err != nil {
		return AddOptions{}, err
	}
	portRaw, err := ask("SSH port")
	if err != nil {
		return AddOptions{}, err
	}
	port := 22
	if strings.TrimSpace(portRaw) != "" {
		port, err = strconv.Atoi(portRaw)
		if err != nil {
			return AddOptions{}, fmt.Errorf("parse ssh port: %w", err)
		}
	}
	username, err := ask("SSH username")
	if err != nil {
		return AddOptions{}, err
	}
	if _, err := fmt.Fprint(p.Out, "Password: "); err != nil {
		return AddOptions{}, err
	}
	passwordBytes, err := p.ReadPassword()
	if err != nil {
		return AddOptions{}, err
	}

	instanceName := ""
	if kind == KindMultipass {
		instanceName, err = ask("Multipass instance name")
		if err != nil {
			return AddOptions{}, err
		}
	}

	return AddOptions{
		Kind:         kind,
		DisplayName:  displayName,
		Address:      address,
		Port:         port,
		Username:     username,
		Password:     strings.TrimSpace(string(passwordBytes)),
		OS:           "ubuntu-24.04",
		InstanceName: instanceName,
	}, nil
}
