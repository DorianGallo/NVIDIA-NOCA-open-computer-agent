// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Releasecheck builds, validates, and locally installs release candidates.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/NVIDIA/NemoCUA/internal/releasecheck"
)

type stage struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Error  string `json:"error,omitempty"`
}

type report struct {
	Mode               string                     `json:"mode"`
	Status             string                     `json:"status"`
	SourceCommit       string                     `json:"source_commit"`
	SourceDirty        bool                       `json:"source_dirty"`
	SourceFingerprint  string                     `json:"source_sha256,omitempty"`
	Tag                string                     `json:"candidate_tag"`
	BuildDate          string                     `json:"build_date"`
	GoVersion          string                     `json:"go_version"`
	Runtime            string                     `json:"executing_platform"`
	RuntimeEnvironment string                     `json:"execution_environment"`
	FinishedAt         string                     `json:"finished_at"`
	Stages             []stage                    `json:"stages"`
	Assets             []releasecheck.Asset       `json:"assets,omitempty"`
	Smoke              []releasecheck.SmokeResult `json:"installer_checks,omitempty"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var o releasecheck.Options
	flag.StringVar(&o.Root, "root", ".", "source checkout")
	flag.StringVar(&o.Out, "out", "dist/releasecheck", "release asset directory")
	flag.StringVar(&o.Tag, "tag", "v0.0.0-dev-v0", "candidate CLI tag; no tag is created")
	flag.StringVar(&o.Commit, "commit", "", "source commit; defaults to HEAD")
	flag.StringVar(&o.Date, "date", "", "build time in RFC3339; defaults to commit time")
	mode := flag.String("mode", "all", "all, build, assemble, validate, or smoke")
	target := flag.String("target", "", "build target, e.g. linux/arm64")
	reportPath := flag.String("report", "", "JSON evidence path; defaults to <out>/validation.json")
	runtimeLabel := flag.String("runtime-label", "unspecified", "execution context, e.g. native, Rosetta, or an emulated container")
	flag.Parse()
	if err := defaults(&o); err != nil {
		return err
	}
	if *reportPath == "" {
		*reportPath = filepath.Join(o.Out, "validation.json")
	}
	r := report{Mode: *mode, Status: "failed", SourceCommit: o.Commit, Tag: o.Tag, BuildDate: o.Date,
		GoVersion: o.GoVersion, Runtime: runtime.GOOS + "/" + runtime.GOARCH, RuntimeEnvironment: *runtimeLabel}
	if fingerprint, dirty, err := releasecheck.SourceFingerprint(o.Root); err == nil {
		r.SourceFingerprint, r.SourceDirty = fingerprint, dirty
	} else {
		return fmt.Errorf("record source identity: %w", err)
	}
	err := qualify(o, *mode, *target, &r)
	if err == nil {
		r.Status = "passed"
	}
	r.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	if saveErr := saveReport(*reportPath, r); saveErr != nil {
		return fmt.Errorf("save evidence: %w (qualification error: %v)", saveErr, err)
	}
	fmt.Printf("%s: %s (evidence: %s)\n", *mode, r.Status, *reportPath)
	return err
}

func defaults(o *releasecheck.Options) error {
	var err error
	o.Root, err = filepath.Abs(o.Root)
	if err != nil {
		return err
	}
	o.Out, err = filepath.Abs(o.Out)
	if err != nil {
		return err
	}
	actualCommit, err := git(o.Root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if o.Commit != "" && o.Commit != actualCommit {
		return fmt.Errorf("candidate commit %s differs from checkout %s", o.Commit, actualCommit)
	}
	o.Commit = actualCommit
	if o.Date == "" {
		o.Date, err = git(o.Root, "show", "-s", "--format=%cI", o.Commit)
		if err != nil {
			return err
		}
	}
	workflow, err := os.ReadFile(filepath.Join(o.Root, ".github", "workflows", "release.yml"))
	if err != nil {
		return err
	}
	match := regexp.MustCompile(`(?m)^  GO_VERSION: ([0-9.]+)$`).FindSubmatch(workflow)
	if len(match) != 2 {
		return fmt.Errorf("release workflow must pin GO_VERSION")
	}
	o.GoVersion = string(match[1])
	return o.Check()
}

func qualify(o releasecheck.Options, mode, target string, r *report) error {
	switch mode {
	case "build":
		return r.check("build "+target, func() error { return releasecheck.Build(o, target) })
	case "all":
		if err := buildAll(o, r); err != nil {
			return err
		}
		if err := assemble(o, r); err != nil {
			return err
		}
		return smoke(o, r)
	case "assemble":
		return assemble(o, r)
	case "validate":
		return validate(o, r)
	case "smoke":
		if err := validate(o, r); err != nil {
			return err
		}
		return smoke(o, r)
	default:
		return fmt.Errorf("unknown mode %q", mode)
	}
}

func buildAll(o releasecheck.Options, r *report) error {
	for _, target := range releasecheck.Targets {
		if err := r.check("build "+target, func() error { return releasecheck.Build(o, target) }); err != nil {
			return err
		}
	}
	return nil
}

func assemble(o releasecheck.Options, r *report) error {
	if err := r.check("assemble release assets", func() error { return releasecheck.Assemble(o) }); err != nil {
		return err
	}
	return validate(o, r)
}

func validate(o releasecheck.Options, r *report) error {
	return r.check("validate release assets", func() (err error) { r.Assets, err = releasecheck.Validate(o); return err })
}

func smoke(o releasecheck.Options, r *report) error {
	return r.check("platform installer checks", func() (err error) { r.Smoke, err = releasecheck.Smoke(o); return err })
}

func (r *report) check(name string, action func() error) error {
	fmt.Println(name)
	err := action()
	result := stage{Name: name, Passed: err == nil}
	if err != nil {
		result.Error = err.Error()
	}
	r.Stages = append(r.Stages, result)
	return err
}

func git(root string, args ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %s: %w", args, output, err)
	}
	return strings.TrimSpace(string(output)), nil
}

func saveReport(name string, r report) error {
	content, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}
	return os.WriteFile(name, append(content, '\n'), 0644)
}
