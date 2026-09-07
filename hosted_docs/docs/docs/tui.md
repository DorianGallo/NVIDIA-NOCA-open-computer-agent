---
title: TUI
description: Operator guide for the NeMoCUA CLI terminal user interface.
---

# TUI

The NeMoCUA TUI is the operator view for setup, task execution, target-machine management, inference routing, logs, and local settings. Use it when you want a guided view over the same state and commands exposed by the CLI.

## Launch

```bash
nemocua tui
```

You can open the TUI before a target machine, sandbox, or link exists. The setup flow can help create and manage those records, start task runs, and inspect logs.

Hard prerequisites are the installed CLI, host dependencies for the flow you choose, and model access for model-backed tasks. For example, local managed targets may require Docker and Multipass, BYOVM registration requires SSH access to the target, and model-backed tasks need an API key plus router/provider configuration. Start from the [Quickstart](../quickstart/index.md) if those host-level pieces are not ready yet.

For the default managed task flow, see [NeMoCUA agent](./managed.md). For provider and route setup, see [Inference](./inference.md). For registered target machines, Multipass VMs, and BYOVM links, see [VM and BYOVM](./vm-byovm.md).

## Setup from scratch

Use the setup flow when local state is empty or incomplete. It walks through gateway readiness, router/provider setup, and target-machine registration until the overview can run a task.

1. Open `nemocua tui`. When no target is linked, the overview points you at the setup wizard instead of the run-task action.
2. Press `Enter` on the setup action, then select the gateway stage. Press `Enter` to request `nemocua gateway start`, and wait for the gateway status to report connected.
3. Move to the router stage. Press `Enter` once to start the router daemon, then enter the router setup wizard to configure provider and route records.
4. In the router wizard, keep the chat capability, create or select the provider, confirm the provider name and type, provide the key environment variable, choose the model, set the alias and timeout, then finish on the review step.
5. Move to the target stage and open the target form. Choose whether to create a new sandbox or reuse an unlinked one, then choose a managed VM or BYOVM target.
6. Fill in the sandbox and target fields, submit the form, then return to the overview. The readiness row should show auth, gateway, router, and target as ready, and the primary action should become `Run task`.

## Run against a target

The target task flow starts from the overview and moves into the task surface once a run is active. Use it when you want to launch one managed task against a selected sandbox-target pair and watch the run progress.

1. On the overview, use `Tab` to focus the Targets pane if more than one target pair exists. Move with `↑/↓` and choose the sandbox-target pair that should receive the task.
2. Press `Esc` to return focus to the overview actions, then press `Enter` on `Run task`.
3. Enter the task query in the run form. The TUI uses the selected target pair and creates a managed task run for that sandbox.
4. Submit the form and watch the task move through phases such as initialization, preflight, executing, and completed.
5. Use the Tasks or Logs surfaces if the run needs attention. The task controls expose filtering plus operator actions such as abort, kill, and timeout.

## Advanced mode

Advanced mode keeps lower-level surfaces close by for operators who need to inspect routing, local records, and settings while testing a machine or task.

1. Press `m` from the simple overview to enter advanced mode.
2. Use the numbered tabs to move between major surfaces: `1` Tasks, `2` Sandboxes, `3` VMs, `4` Inference, `5` Logs, and `6` Settings.
3. Use `Tab` to move between panes inside a surface, `↑/↓` to move through rows, and the footer hints for surface-specific actions.
4. Press `m` again to return to simple mode after inspecting lower-level state.

## TUI overview

By default the TUI opens in simple mode: a single-page interface that is the main operator view. It shows the active target link, readiness chips for auth, gateway, router, and target setup, quick actions such as `Run task`, and a compact log feed for recent CLI and sandbox-manager activity. Press `m` to switch to advanced mode for the lower-level surfaces, and `m` again to return.

- **Simple mode (default)**: the single page shown on launch. Check readiness at a glance, choose the active target, start the setup wizard, or launch a task on the active target. Press `m` to enter advanced mode for the surfaces below.
- **Sandboxes**: create, inspect, link, unlink, and review sandbox records. The sandbox and task command details are covered in [CUA Task Management](../cua-task-management/index.md).
- **Target machines and VMs**: register existing machines, create local Multipass VMs, inspect credentials, manage tunnels, and link targets to sandboxes. See [VM and BYOVM](./vm-byovm.md).
- **Inference**: inspect provider records, route aliases, parser routes, router status, and sandbox probes. See [Inference](./inference.md).
- **Tasks**: start managed tasks, check active task state, and follow task output for the linked target. See [NeMoCUA agent](./managed.md).
- **Logs**: open gateway, router, sandbox, and task logs without jumping between shell commands.
- **Settings**: review local paths, cached service packages, and operator preferences. The underlying files are described in [Local state](./local-state.md).

The footer is part of the UI contract. It lists the active shortcuts for the current surface, so prefer those hints over memorizing a global key map.

## Common workflows

Common workflows usually start from the task surface. The task list keeps active, queued, and completed runs together with status, sandbox, age, and duration, while the footer exposes operator controls for navigation, new task creation, fullscreen mode, abort, kill, timeout, and filtering.

### Create, link, and run

From the TUI, use this path when you need to create a sandbox and target before starting work:

1. Open `nemocua tui` and choose the setup wizard from the overview.
2. Complete gateway and router readiness first. Do not create the target until the router stage is started or intentionally skipped for a non-model-backed flow.
3. On the target stage, set **Sandbox source** to `new` to create a fresh sandbox, then enter the new sandbox name.
4. Set **Compute source** to the target type you want. For BYOVM, enter the VM/BYOVM name, SSH target such as `ubuntu@10.0.0.12`, and the password when prompted.
5. Submit the form. Return to the overview and confirm the target list shows the new pair and the readiness row says the target is ready.
6. Select `Run task`, enter the task query, submit, then monitor the run from Tasks and Logs.

The equivalent scripted setup is:

```bash
nemocua gateway start
nemocua router start --foreground
nemocua vm add
nemocua sandbox create
nemocua sandbox link <sandbox-name> <vm-name>
nemocua tui
```

The target creation form captures both sides of the link before submission: the sandbox source/name on the left, and the VM or BYOVM connection details on the right.

For repeatable setup scripts, keep the CLI commands as the source of truth and use the TUI to inspect or recover the operator state.

### Inspect logs

Use the logs surface when a task stalls, a link does not look ready, or the router probe fails.

1. Press `5` to open Logs.
2. Keep follow mode on while a command is running so new CLI, sandbox-manager, SSH, inference, and bridge messages stay visible.
3. Press `/` to search when you know the run ID, route alias, target name, or error text.
4. Use `s` to narrow by source and `l` to narrow by level. This is useful when inference messages are noisy but you only need bridge or SSH output.
5. Use `j` when you need the structured event payload, or `c` to clear the local view before reproducing a problem.

Use Logs alongside Tasks so status changes can be compared with the underlying runtime events.

### Manage inference and router state

The inference surface shows route aliases, provider health, route capabilities, model names, live latency/traffic metrics, and recent router requests.

1. Press `4` to open Inference.
2. Confirm required aliases such as `nemocua/general`, `nemocua/planning`, and parser routes point at the expected provider and model.
3. Use `↑/↓` to select a route. The live metrics panel scopes latency and traffic to the selected alias.
4. Press `Tab` to focus providers when provider health or key configuration looks suspicious.
5. Use the setup or edit actions from the footer when a route, provider, model, or timeout needs to change.

If a model-backed task cannot start, verify the route configuration here first, then run a probe from the TUI or CLI.

### Adjust local settings

The settings surface separates guide, gateway, config, and preference views. Use it when you need to inspect runtime state, understand where configuration came from, or adjust local operator preferences.

1. Press `6` to open Settings.
2. Choose **Guide** for an in-TUI reminder of what each major surface does.
3. Choose **Gateway** for gateway setup and lifecycle actions.
   The destroy action opens a confirmation form. Selecting `no` runs no subprocess; selecting `yes` dispatches `nemocua gateway destroy --yes`, which deletes every sandbox hosted by the managed gateway and then destroys it.
4. Choose **Config** to inspect the effective runtime tree. Use `h/l` to fold and expand nodes such as router routes, provider count, and gateway status.
5. Choose **Preferences** for local operator behavior such as polling intervals.

For state files, logs, router config, and service caches, see [Local state](./local-state.md).

## TUI vs CLI

Use the TUI for guided setup, live inspection, and operator workflows where seeing sandboxes, targets, inference, tasks, logs, and settings together is useful.

Use CLI commands for automation, scripts, CI, and copyable runbooks. The TUI is a view over local NeMoCUA state; the CLI remains the stable interface for repeatable command execution.

## Current limits

`nemocua task view` and `nemocua task send` are exposed command surfaces, but they are not implemented for working task execution yet. Use the managed `task start` pattern today, as described in [NeMoCUA agent](./managed.md) and [CUA Task Management](../cua-task-management/index.md).
