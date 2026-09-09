// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nvidia/nemocua-cli/internal/tui/state"
	"github.com/nvidia/nemocua-cli/internal/tui/ui"
)

// openSimpleRouterWizard returns a Model with the simple-mode router setup
// wizard open via the catalog dispatch intercept.
func openSimpleRouterWizard(t *testing.T) Model {
	t.Helper()
	model, cmd := New(state.NewRuntime()).dispatchCatalogCommand(routerSetupWizardCmdID)
	m := model.(Model)
	if !m.hasWizard {
		t.Fatal("dispatching the wizard sentinel should set hasWizard")
	}
	if cmd == nil {
		t.Fatal("opening the wizard should return a non-nil init cmd")
	}
	m.width, m.height = 140, 40
	return m
}

func TestSubmitRouterSetupWizardCallsSetupRouteWithExistingProvider(t *testing.T) {
	rt := &capturingInferenceRuntime{}
	toast := submitRouterSetupWizard(rt, map[string]string{
		"capability":      "chat",
		"provider_source": "nvidia-prod",
		"model":           "gpt-4o",
		"alias":           "nemocua/x",
		"timeout":         "60",
	})
	if rt.setupCalls != 1 {
		t.Fatalf("expected one SetupRoute call, got %d", rt.setupCalls)
	}
	if rt.lastNew != nil {
		t.Fatalf("expected nil NewProvider when reusing an existing provider, got %#v", rt.lastNew)
	}
	if rt.lastAlias != "nemocua/x" || rt.lastModel != "gpt-4o" || rt.lastCap != "chat" || rt.lastTimeout != 60 {
		t.Fatalf("unexpected SetupRoute args: %+v", rt)
	}
	if toast == "" {
		t.Fatal("expected a non-empty toast on success")
	}
}

func TestSubmitRouterSetupWizardTimeoutErrorSkipsSetupRoute(t *testing.T) {
	rt := &capturingInferenceRuntime{}
	toast := submitRouterSetupWizard(rt, map[string]string{
		"capability":      "chat",
		"provider_source": "nvidia-prod",
		"model":           "gpt-4o",
		"alias":           "nemocua/x",
		"timeout":         "not-a-number",
	})
	if rt.setupCalls != 0 {
		t.Fatalf("a bad timeout must not call SetupRoute, got %d calls", rt.setupCalls)
	}
	if toast == "" {
		t.Fatal("expected the timeout parse error as the toast")
	}
}

func TestBuildRouterSetupWizardStartsAtCapability(t *testing.T) {
	w := buildRouterSetupWizard(state.Snapshot{})
	card := stripANSI(ui.NewModalWizard(w).Card())
	if !strings.Contains(card, "Router Setup") {
		t.Fatalf("expected the Router Setup wizard title, got:\n%s", card)
	}
	if !strings.Contains(card, "Capability") {
		t.Fatalf("expected the first (capability) step, got:\n%s", card)
	}
}

// findSimpleNodeByLabel searches the (already pruned) simple tree recursively
// for the first node with the given label. The router group now lives under the
// top-level "manage" parent, so callers can no longer scan only the top level.
func findSimpleNodeByLabel(nodes []simpleNode, label string) *simpleNode {
	for i := range nodes {
		if nodes[i].Label == label {
			return &nodes[i]
		}
		if found := findSimpleNodeByLabel(nodes[i].Children, label); found != nil {
			return found
		}
	}
	return nil
}

func TestSimpleRouterTreeHasSetupWizardAsFirstChild(t *testing.T) {
	router := findSimpleNodeByLabel(simpleCommandTree(), "router")
	if router == nil {
		t.Fatal("router group missing from pruned simple tree")
	}
	if len(router.Children) == 0 {
		t.Fatal("router group has no children")
	}
	first := router.Children[0]
	if first.Label != "setup wizard" || first.CommandID != routerSetupWizardCmdID {
		t.Fatalf("expected first router child to be the setup wizard sentinel, got %+v", first)
	}
}

func TestSimpleRouterSubtreeBuriesEverythingUnderManage(t *testing.T) {
	router := findSimpleNodeByLabel(simpleCommandTree(), "router")
	if router == nil {
		t.Fatal("router group missing from pruned simple tree")
	}

	gotLabels := make([]string, 0, len(router.Children))
	for _, c := range router.Children {
		gotLabels = append(gotLabels, c.Label)
	}
	want := []string{"setup wizard", "manage"}
	if strings.Join(gotLabels, ",") != strings.Join(want, ",") {
		t.Fatalf("router children = %v, want %v", gotLabels, want)
	}

	var manage *simpleNode
	for _, c := range router.Children {
		if c.Label == "manage" {
			n := c
			manage = &n
		}
	}
	if manage == nil {
		t.Fatal("manage node missing under router")
	}
	manageLabels := make([]string, 0, len(manage.Children))
	for _, c := range manage.Children {
		manageLabels = append(manageLabels, c.Label)
	}
	for _, want := range []string{"start", "status", "stop", "restart", "probe", "provider", "route"} {
		found := false
		for _, got := range manageLabels {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("manage node missing %q; has %v", want, manageLabels)
		}
	}
	if strings.Contains(strings.Join(manageLabels, ","), "setup wizard") {
		t.Fatal("setup wizard should stay at the router top level, not under manage")
	}
}

func TestSimpleEnterOpensRouterSetupWizard(t *testing.T) {
	m := New(state.NewRuntime())
	m.width, m.height = 140, 40
	m.simplePath = []string{"manage", "router"}
	entries := m.simpleVisibleEntries()
	m.simpleRow = simpleEntryIndex(t, entries, "setup wizard")

	model, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := model.(Model)
	if !got.hasWizard {
		t.Fatal("pressing Enter on the setup wizard leaf should open the wizard")
	}
	if cmd == nil {
		t.Fatal("opening the wizard should return a non-nil cmd")
	}
	if view := stripANSI(got.View()); !strings.Contains(view, "Router Setup") {
		t.Fatalf("view should render the wizard card, got:\n%s", view)
	}
}

func TestRootWizardCapturesKeysSoModeToggleIsIgnored(t *testing.T) {
	m := openSimpleRouterWizard(t)
	if !m.simpleMode {
		t.Fatal("precondition: should start in simple mode")
	}
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	got := model.(Model)
	if !got.simpleMode {
		t.Fatal("'m' must not toggle advanced mode while the wizard is open")
	}
	if !got.hasWizard {
		t.Fatal("'m' should be routed to the wizard, keeping it open")
	}
}

func TestRootWizardEscCancels(t *testing.T) {
	m := openSimpleRouterWizard(t)
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	got := model.(Model)
	if got.hasWizard {
		t.Fatal("Esc on the first step should close the wizard")
	}
	if got.toast != "setup canceled" {
		t.Fatalf("expected 'setup canceled' toast, got %q", got.toast)
	}
}

func TestShortHelpSuppressesGlobalHintsWhileWizardOpen(t *testing.T) {
	m := openSimpleRouterWizard(t)
	for _, hint := range m.currentShortHelp() {
		if hint.Key == "m" || hint.Key == "q" {
			t.Fatalf("footer must suppress %q hint while the wizard is open", hint.Key)
		}
	}
}
