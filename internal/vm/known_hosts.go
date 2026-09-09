// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package vm

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/nvidia/nemocua-cli/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func managedHostKeyCallback() ssh.HostKeyCallback {
	path := config.KnownHostsPath()
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if err := ensureKnownHostsStore(path); err != nil {
			return fmt.Errorf("prepare host key trust store %s: %w", path, err)
		}

		verify, err := knownhosts.New(path)
		if err != nil {
			return fmt.Errorf("load host key trust store %s: %w", path, err)
		}
		if err := verify(hostname, remote, key); err == nil {
			return nil
		} else {
			var keyErr *knownhosts.KeyError
			if !errors.As(err, &keyErr) || len(keyErr.Want) != 0 {
				return err
			}
		}

		address := callbackAddress(hostname, remote)
		if address == "" {
			return fmt.Errorf("store host key: missing address")
		}
		if err := appendKnownHost(path, address, key); err != nil {
			return fmt.Errorf("store host key for %s: %w", address, err)
		}
		return nil
	}
}

func ManagedHostKeyCallback() ssh.HostKeyCallback {
	return managedHostKeyCallback()
}

func callbackAddress(hostname string, remote net.Addr) string {
	if hostname != "" {
		return hostname
	}
	if remote != nil {
		return remote.String()
	}
	return ""
}

func ensureKnownHostsStore(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func appendKnownHost(path, address string, key ssh.PublicKey) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	if _, err := fmt.Fprintln(f, knownhosts.Line([]string{address}, key)); err != nil {
		return err
	}
	return f.Chmod(0o600)
}
