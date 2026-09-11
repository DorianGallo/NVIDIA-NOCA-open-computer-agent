// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package managedgateway

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

const managedServicePrefix = "com.nvidia.nemocua.openshell."

// ServiceState is a read-only observation from launchd, systemd, or the
// standalone fallback. Ownership is established separately from these fields.
type ServiceState struct {
	Manager     string
	Identity    string
	UID         int
	Loaded      bool
	Running     bool
	PID         int
	Program     string
	ServiceFile string
	Environment map[string]string
}

type ProcessState struct {
	PID         int
	UID         int
	Executable  string
	Environment map[string]string
}

// ServiceController provides the exact launchd/systemd service inventory used
// by lifecycle reconciliation. Mutations remain explicit Manager operations.
type ServiceController interface {
	Services(context.Context, string, int) ([]ServiceState, error)
}

// ProcessInspector provides PID-level database, listener, and liveness
// observations independently of service-manager metadata.
type ProcessInspector interface {
	DatabaseUsers(context.Context, string) ([]int, error)
	ListenerPIDs(context.Context, int) ([]int, error)
	Process(int) (ProcessState, error)
	ProcessAlive(int) bool
}

type StateInspector interface {
	ServiceController
	ProcessInspector
}

type systemStateInspector struct {
	run  CommandRunner
	goos string
}

func (s systemStateInspector) Services(ctx context.Context, manager string, uid int) ([]ServiceState, error) {
	switch manager {
	case "launchd":
		return s.launchdServices(ctx, uid)
	case "systemd-user":
		return s.systemdServices(ctx)
	case "standalone":
		return nil, nil
	default:
		return nil, fmt.Errorf("inspect unknown service manager %q", manager)
	}
}

func (s systemStateInspector) launchdServices(ctx context.Context, uid int) ([]ServiceState, error) {
	out, err := s.run(ctx, "launchctl", []string{"list"}, nil)
	if err != nil {
		return nil, fmt.Errorf("list launchd gateway services: %w", err)
	}
	var identities []string
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		identity := fields[len(fields)-1]
		if strings.HasPrefix(identity, managedServicePrefix) {
			identities = append(identities, identity)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	sort.Strings(identities)
	states := make([]ServiceState, 0, len(identities))
	seen := make(map[string]struct{}, len(identities))
	for _, identity := range identities {
		out, err := s.run(ctx, "launchctl", []string{"print", "gui/" + strconv.Itoa(uid) + "/" + identity}, nil)
		if err != nil {
			return nil, fmt.Errorf("inspect launchd service %s: %w", identity, err)
		}
		state := parseLaunchctlPrint(identity, string(out))
		state.UID = uid
		states = append(states, state)
		seen[identity] = struct{}{}
	}
	installed, err := installedLaunchdServices(uid, seen)
	if err != nil {
		return nil, err
	}
	states = append(states, installed...)
	sort.Slice(states, func(i, j int) bool { return states[i].Identity < states[j].Identity })
	return states, nil
}

func installedLaunchdServices(uid int, seen map[string]struct{}) ([]ServiceState, error) {
	dir := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states []ServiceState
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, managedServicePrefix) || !strings.HasSuffix(name, ".plist") {
			continue
		}
		identity := strings.TrimSuffix(name, ".plist")
		if _, ok := seen[identity]; ok {
			continue
		}
		path := filepath.Join(dir, name)
		state, parseErr := parseLaunchdDefinition(path, identity, uid)
		if parseErr != nil {
			states = append(states, ServiceState{Manager: "launchd", Identity: identity, UID: uid, ServiceFile: path})
			continue
		}
		states = append(states, state)
	}
	return states, nil
}

func parseLaunchdDefinition(path, identity string, uid int) (ServiceState, error) {
	f, err := os.Open(path)
	if err != nil {
		return ServiceState{}, err
	}
	defer func() { _ = f.Close() }()
	state := ServiceState{Manager: "launchd", Identity: identity, UID: uid, ServiceFile: path, Environment: map[string]string{}}
	decoder := xml.NewDecoder(f)
	var currentKey, section string
	depth := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ServiceState{}, err
		}
		switch value := token.(type) {
		case xml.StartElement:
			switch value.Name.Local {
			case "key":
				var key string
				if err := decoder.DecodeElement(&key, &value); err != nil {
					return ServiceState{}, err
				}
				currentKey = key
			case "dict", "array":
				depth++
				switch currentKey {
				case "EnvironmentVariables":
					section = "environment"
					currentKey = ""
				case "ProgramArguments":
					section = "arguments"
					currentKey = ""
				}
			case "string":
				var text string
				if err := decoder.DecodeElement(&text, &value); err != nil {
					return ServiceState{}, err
				}
				if section == "environment" && currentKey != "" {
					state.Environment[currentKey] = text
					currentKey = ""
				} else if section == "arguments" && state.Program == "" {
					state.Program = text
				} else if currentKey == "Program" {
					state.Program = text
					currentKey = ""
				}
			}
		case xml.EndElement:
			if value.Name.Local == "dict" || value.Name.Local == "array" {
				depth--
				if depth <= 1 {
					section = ""
				}
			}
		}
	}
	if state.Program == "" {
		return ServiceState{}, errors.New("launchd definition has no program")
	}
	return state, nil
}

func parseLaunchctlPrint(identity, raw string) ServiceState {
	state := ServiceState{Manager: "launchd", Identity: identity, Loaded: true, Environment: map[string]string{}}
	inEnvironment := false
	depth := 0
	for _, rawLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "environment = {" {
			inEnvironment, depth = true, 1
			continue
		}
		if inEnvironment {
			depth += strings.Count(line, "{")
			depth -= strings.Count(line, "}")
			if depth <= 0 {
				inEnvironment = false
				continue
			}
			if key, value, ok := splitLaunchctlAssignment(line); ok {
				state.Environment[key] = value
			}
			continue
		}
		key, value, ok := splitLaunchctlAssignment(line)
		if !ok {
			continue
		}
		switch key {
		case "state":
			state.Running = value == "running"
		case "pid":
			state.PID, _ = strconv.Atoi(value)
		case "program":
			state.Program = value
		case "path":
			state.ServiceFile = value
		}
	}
	if state.PID > 0 {
		state.Running = true
	}
	return state
}

func splitLaunchctlAssignment(line string) (string, string, bool) {
	separator := " = "
	idx := strings.Index(line, separator)
	if idx < 1 {
		separator = " => "
		idx = strings.Index(line, separator)
	}
	if idx < 1 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:idx])
	value := strings.Trim(strings.TrimSpace(line[idx+len(separator):]), `"`)
	return key, value, true
}

func (s systemStateInspector) systemdServices(ctx context.Context) ([]ServiceState, error) {
	out, err := s.run(ctx, "systemctl", []string{"--user", "list-units", "--all", "--plain", "--no-legend", "--no-pager"}, nil)
	if err != nil {
		if systemdUserUnavailable(err) {
			return installedSystemdServices(nil), nil
		}
		return nil, fmt.Errorf("list systemd gateway services: %w", err)
	}
	var identities []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.HasPrefix(fields[0], "nemocua-openshell-") && strings.HasSuffix(fields[0], ".service") {
			identities = append(identities, fields[0])
		}
	}
	sort.Strings(identities)
	states := make([]ServiceState, 0, len(identities))
	seen := make(map[string]struct{}, len(identities))
	for _, identity := range identities {
		out, err := s.run(ctx, "systemctl", []string{"--user", "show", identity, "--no-pager", "--property=LoadState,ActiveState,MainPID,ExecStart,Environment,FragmentPath"}, nil)
		if err != nil {
			return nil, fmt.Errorf("inspect systemd service %s: %w", identity, err)
		}
		state := parseSystemctlShow(identity, string(out))
		state.UID = os.Getuid()
		states = append(states, state)
		seen[identity] = struct{}{}
	}
	states = append(states, installedSystemdServices(seen)...)
	sort.Slice(states, func(i, j int) bool { return states[i].Identity < states[j].Identity })
	return states, nil
}

func systemdUserUnavailable(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{"failed to connect to bus", "no medium found", "not been booted with systemd", "system has not been booted with systemd", "user systemd unavailable"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func installedSystemdServices(seen map[string]struct{}) []ServiceState {
	dir := filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var states []ServiceState
	for _, entry := range entries {
		identity := entry.Name()
		if !strings.HasPrefix(identity, "nemocua-openshell-") || !strings.HasSuffix(identity, ".service") {
			continue
		}
		if _, ok := seen[identity]; ok {
			continue
		}
		path := filepath.Join(dir, identity)
		state := ServiceState{Manager: "systemd-user", Identity: identity, UID: os.Getuid(), ServiceFile: path, Environment: map[string]string{}}
		resolved, resolveErr := filepath.EvalSymlinks(path)
		if resolveErr == nil {
			if data, readErr := os.ReadFile(resolved); readErr == nil {
				parseInstalledSystemdDefinition(&state, string(data))
			}
		}
		states = append(states, state)
	}
	return states
}

func parseInstalledSystemdDefinition(state *ServiceState, raw string) {
	var envPath string
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if key == "Environment" {
			for _, assignment := range splitSystemdWords(value) {
				if envKey, envValue, ok := strings.Cut(assignment, "="); ok {
					state.Environment[envKey] = strings.ReplaceAll(envValue, "%%", "%")
				}
			}
			continue
		}
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		switch key {
		case "ExecStart":
			state.Program = strings.ReplaceAll(strings.ReplaceAll(value, "$$", "$"), "%%", "%")
		case "EnvironmentFile":
			envPath = strings.ReplaceAll(value, "%%", "%")
		}
	}
	if envPath == "" {
		return
	}
	data, err := os.ReadFile(envPath)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		state.Environment[key] = value
	}
}

func parseSystemctlShow(identity, raw string) ServiceState {
	state := ServiceState{Manager: "systemd-user", Identity: identity, Environment: map[string]string{}}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "LoadState":
			state.Loaded = value == "loaded"
		case "ActiveState":
			state.Running = value == "active" || value == "activating"
		case "MainPID":
			state.PID, _ = strconv.Atoi(value)
		case "FragmentPath":
			state.ServiceFile = value
		case "ExecStart":
			for _, entry := range splitSystemdWords(value) {
				if path, ok := strings.CutPrefix(entry, "path="); ok {
					state.Program = path
					break
				}
			}
		case "Environment":
			for _, entry := range splitSystemdWords(value) {
				if envKey, envValue, ok := strings.Cut(entry, "="); ok {
					state.Environment[envKey] = envValue
				}
			}
		}
	}
	return state
}

// splitSystemdWords parses the whitespace-separated, C-escaped words emitted
// by systemctl show. Unlike strings.Fields, quoted whitespace remains part of
// the word and quotes/backslash escapes are removed.
func splitSystemdWords(value string) []string {
	var words []string
	var word strings.Builder
	var quote byte
	started := false
	for i := 0; i < len(value); {
		c := value[i]
		if quote == 0 && (c == ' ' || c == '\t') {
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
			i++
			continue
		}
		started = true
		if c == '\'' || c == '"' {
			if quote == 0 {
				quote = c
				i++
				continue
			}
			if quote == c {
				quote = 0
				i++
				continue
			}
		}
		if c == '\\' {
			if escaped, consumed, ok := parseSystemdEscape(value[i+1:]); ok {
				word.WriteByte(escaped)
				i += consumed + 1
			} else {
				word.WriteByte(c)
				i++
			}
			continue
		}
		word.WriteByte(c)
		i++
	}
	if started {
		words = append(words, word.String())
	}
	return words
}

func parseSystemdEscape(value string) (byte, int, bool) {
	if value == "" {
		return 0, 0, false
	}
	if escaped, ok := map[byte]byte{
		'a': '\a', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 's': ' ',
		't': '\t', 'v': '\v', '\\': '\\', '"': '"', '\'': '\'',
	}[value[0]]; ok {
		return escaped, 1, true
	}
	if value[0] == 'x' && len(value) >= 3 {
		if decoded, err := strconv.ParseUint(value[1:3], 16, 8); err == nil {
			return byte(decoded), 3, true
		}
	}
	if value[0] >= '0' && value[0] <= '7' && len(value) >= 3 {
		if decoded, err := strconv.ParseUint(value[:3], 8, 8); err == nil {
			return byte(decoded), 3, true
		}
	}
	return 0, 0, false
}

func (s systemStateInspector) DatabaseUsers(ctx context.Context, databasePath string) ([]int, error) {
	if strings.TrimSpace(databasePath) == "" {
		return nil, errors.New("database path is required for process inspection")
	}
	if _, err := os.Stat(databasePath); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if s.goos == "darwin" {
		out, err := s.run(ctx, "lsof", []string{"-nP", "-t", "--", databasePath}, nil)
		if err != nil {
			// lsof uses exit 1 for an empty result.
			if len(strings.TrimSpace(string(out))) == 0 {
				return nil, nil
			}
			return nil, fmt.Errorf("inspect gateway database users: %w", err)
		}
		return parsePIDLines(string(out))
	}
	return linuxDatabaseUsers(databasePath)
}

func (s systemStateInspector) ListenerPIDs(ctx context.Context, port int) ([]int, error) {
	if port < 1 || port > 65535 {
		return nil, nil
	}
	if s.goos == "darwin" {
		out, err := s.run(ctx, "lsof", []string{"-nP", "-t", "-iTCP:" + strconv.Itoa(port), "-sTCP:LISTEN"}, nil)
		if err != nil {
			// lsof exits with status 1 when no matching listener exists.
			if len(strings.TrimSpace(string(out))) == 0 {
				return nil, nil
			}
			return nil, fmt.Errorf("inspect gateway port %d listeners: %w", port, err)
		}
		return parsePIDLines(string(out))
	}
	return linuxListenerPIDs(port)
}

func parsePIDLines(raw string) ([]int, error) {
	seen := map[int]struct{}{}
	for _, line := range strings.Fields(raw) {
		pid, err := strconv.Atoi(line)
		if err != nil || pid < 1 {
			return nil, fmt.Errorf("invalid process ID %q in database inspection", line)
		}
		seen[pid] = struct{}{}
	}
	result := make([]int, 0, len(seen))
	for pid := range seen {
		result = append(result, pid)
	}
	sort.Ints(result)
	return result, nil
}

func linuxDatabaseUsers(databasePath string) ([]int, error) {
	want, err := filepath.EvalSymlinks(databasePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var result []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid < 1 {
			continue
		}
		fds, err := os.ReadDir(filepath.Join("/proc", entry.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := filepath.EvalSymlinks(filepath.Join("/proc", entry.Name(), "fd", fd.Name()))
			if err == nil && target == want {
				result = append(result, pid)
				break
			}
		}
	}
	sort.Ints(result)
	return result, nil
}

func linuxListenerPIDs(port int) ([]int, error) {
	inodes := map[string]struct{}{}
	for _, table := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(table)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 10 || fields[3] != "0A" {
				continue
			}
			_, portHex, ok := strings.Cut(fields[1], ":")
			if !ok {
				continue
			}
			observed, err := strconv.ParseUint(portHex, 16, 16)
			if err == nil && int(observed) == port {
				inodes[fields[9]] = struct{}{}
			}
		}
	}
	if len(inodes) == 0 {
		return nil, nil
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	seen := map[int]struct{}{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid < 1 {
			continue
		}
		fds, err := os.ReadDir(filepath.Join("/proc", entry.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join("/proc", entry.Name(), "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
			if _, ok := inodes[inode]; ok {
				seen[pid] = struct{}{}
				break
			}
		}
	}
	result := make([]int, 0, len(seen))
	for pid := range seen {
		result = append(result, pid)
	}
	sort.Ints(result)
	return result, nil
}

func (systemStateInspector) ProcessAlive(pid int) bool {
	if pid < 1 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func (s systemStateInspector) Process(pid int) (ProcessState, error) {
	if pid < 1 {
		return ProcessState{}, os.ErrNotExist
	}
	if s.goos != "linux" {
		return ProcessState{}, errors.New("direct process identity inspection is supported only on Linux")
	}
	processDir := filepath.Join("/proc", strconv.Itoa(pid))
	info, err := os.Stat(processDir)
	if err != nil {
		return ProcessState{}, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ProcessState{}, errors.New("inspect process UID: unsupported stat metadata")
	}
	executable, err := filepath.EvalSymlinks(filepath.Join(processDir, "exe"))
	if err != nil {
		return ProcessState{}, err
	}
	environData, err := os.ReadFile(filepath.Join(processDir, "environ"))
	if err != nil {
		return ProcessState{}, err
	}
	environment := map[string]string{}
	for _, entry := range strings.Split(string(environData), "\x00") {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			environment[key] = value
		}
	}
	return ProcessState{PID: pid, UID: int(stat.Uid), Executable: executable, Environment: environment}, nil
}

func defaultStateInspector(run CommandRunner, goos string) StateInspector {
	if goos == "" {
		goos = runtime.GOOS
	}
	return systemStateInspector{run: run, goos: goos}
}
