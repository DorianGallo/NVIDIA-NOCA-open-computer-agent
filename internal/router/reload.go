// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"context"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

type ConfigWatcher struct {
	Path     string
	OnChange func(Config)
	OnError  func(error)
}

// Start watches for changes to the config file. It watches the parent
// directory (not the file itself) so it works even when the file doesn't
// exist yet, and correctly detects atomic-save rename flows used by editors.
func (w *ConfigWatcher) Start(ctx context.Context) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer func() { _ = watcher.Close() }()

	// Watch the directory, not the file. This way:
	// - A missing file doesn't prevent the watcher from starting
	// - Atomic saves (write-to-temp + rename) trigger a Create event
	dir := filepath.Dir(w.Path)
	if err := watcher.Add(dir); err != nil {
		return err
	}

	targetName := filepath.Base(w.Path)

	debounce := time.NewTimer(0)
	if !debounce.Stop() {
		<-debounce.C
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			// Only react to events on our specific file.
			if filepath.Base(event.Name) != targetName {
				continue
			}
			if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) != 0 {
				debounce.Reset(100 * time.Millisecond)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			if w.OnError != nil {
				w.OnError(err)
			}
		case <-debounce.C:
			cfg, err := LoadConfig(w.Path)
			if err != nil {
				if w.OnError != nil {
					w.OnError(err)
				}
				continue
			}
			if err := cfg.Validate(); err != nil {
				if w.OnError != nil {
					w.OnError(err)
				}
				continue
			}
			if w.OnChange != nil {
				w.OnChange(cfg)
			}
		}
	}
}
