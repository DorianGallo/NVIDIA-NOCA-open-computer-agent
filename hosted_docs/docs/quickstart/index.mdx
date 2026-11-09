---
title: Quickstart
description: Link a native sandbox to a managed desktop target and inspect a screenshot task's persisted result.
---

This guide describes the [NVIDIA/NemoCUA](https://github.com/NVIDIA/NemoCUA) CLI. This path runs a native autonomous task against a new Multipass desktop target. Run commands on the operator host. You will create a target VM and an agent sandbox; cleanup is separate from task completion.

Before starting, [install the CLI](/docs/quickstart/installation), configure [artifact access](/docs/quickstart/access), and satisfy [platform requirements](/docs/quickstart/requirements), including Docker, Multipass, and Cosign. Obtain access to a planning model and a vision-capable general model.

An existing prepared target can replace the Multipass step; see [Target machines](/docs/docs/vm-byovm). For actions chosen by your local coding agent, use [Lite](/docs/docs/lite).

## 1. Check Docker and start the gateway

```bash
docker ps
nemocua gateway start
nemocua gateway status
nemocua gateway info
```

Confirm the managed gateway's connection and lifecycle state. The CLI resolves OpenShell v0.1.4 and owns its user service. On macOS with Colima, set the [absolute Docker socket](/docs/quickstart/requirements#docker-on-macos) first.

## 2. Configure inference

The example uses NVIDIA's public endpoint. Export `NVIDIA_API_KEY` from your protected credential source into this terminal. Replace both model placeholders with actual IDs available to that account:

```bash
nemocua router provider create --name docs-nvidia --type nvidia \
  --base-url https://integrate.api.nvidia.com --from-existing
nemocua router route add --alias nemocua/planning --provider docs-nvidia \
  --model '<planning-model-id>' --timeout 180
nemocua router route add --alias nemocua/general --provider docs-nvidia \
  --model '<vision-model-id>' --timeout 180
nemocua router start
nemocua router status
nemocua router provider list
nemocua router route list
```

These provider/alias names must be unused. If they exist, inspect them and use `provider update` or `route update` for the intended change. Avoid replacing shared routes blindly. The daemon inherits environment credentials when started; exporting a key elsewhere does not update it.

Confirm both routes and a running router. This does not prove upstream model access. [Inference](/docs/docs/inference) covers other providers and credential references.

## 3. Create and identify the target

```bash
nemocua vm create
nemocua vm list
```

Creation provisions a managed Ubuntu 24.04 Multipass desktop with signed controllers. Record its printed name and replace `<target-name>` below with it:

```bash
nemocua vm test '<target-name>'
nemocua vm services status '<target-name>'
```

Check SSH and controller health separately. Creation prints a localhost noVNC URL for viewing the desktop. A healthy controller alone does not prove screenshot permissions; the task below checks that path.

## 4. Create and link the sandbox

Use a new sandbox name; this example reserves `docs-native`:

```bash
nemocua sandbox create --name docs-native
nemocua sandbox link docs-native '<target-name>'
nemocua sandbox info docs-native
nemocua router probe docs-native
```

Creation verifies the native image signature. Linking configures controller endpoints, token, CA trust, and network policy. Each registered target can be linked to one sandbox at a time.

Confirm the intended target in sandbox info. The router probe checks a built-in response through sandbox policy; it does not call the upstream model. Resolve link/probe failures before task launch.

## 5. Start and observe the task

Choose an unused task ID and retain it across inspection/control commands:

```bash
nemocua task start docs-native --task-id docs-screenshot-1 \
  --query 'Take a screenshot of the current desktop and describe what is visible. Do not interact with applications or change files on the target.'
nemocua task status docs-native --task-id docs-screenshot-1
nemocua task events docs-native --task-id docs-screenshot-1 --limit 100
```

Start returns after ownership is acknowledged. Poll status while work runs; launch acknowledgement is not task completion.

Native tools require approval by default. If status contains a pending approval, inspect its arguments and request ID. To approve the intended screenshot operation, replace `<request-id>` with that ID:

```bash
nemocua task respond docs-native --task-id docs-screenshot-1 \
  --request-id '<request-id>' --decision approve
nemocua task start docs-native --task-id docs-screenshot-1
```

Use `--message` instead of `--decision` for an input question. Input requests appear in `task feedback list`; approvals appear in task status. See [Tasks](/docs/cua-task-management#questions-and-approvals).

## 6. Verify the saved result

```bash
nemocua task status docs-native --task-id docs-screenshot-1
nemocua task result docs-native --task-id docs-screenshot-1
nemocua task events docs-native --task-id docs-screenshot-1 --limit 100
```

Require completed state and a saved result describing the visible desktop. Inspect recorded tool/observation evidence that a screenshot was obtained. A generic success message alone is insufficient. Native runtime `status: succeeded` normalizes to CLI `state: completed`.

For a failure or pending request, inspect its details before retrying. Paused, interrupted, and awaiting-feedback tasks reserve the sandbox. Resume a resumable task with the same ID and no query. Use a new ID for a new task after a terminal result.

## Stop or clean up

To stop unfinished work and confirm its state:

```bash
nemocua task stop docs-native --task-id docs-screenshot-1
nemocua task status docs-native --task-id docs-screenshot-1
```

Stopping retains history. Retain required results/artifacts before removing demo resources:

```bash
nemocua sandbox destroy docs-native
nemocua vm destroy '<target-name>'
```

Sandbox destruction removes its filesystem and task database. VM destruction deletes the managed target. `gateway destroy` has a broader scope: every sandbox hosted by that gateway across workspaces. See [Lifecycle and cleanup](/docs/docs/lifecycles).

Continue with [Tasks](/docs/cua-task-management), [Artifact transfers](/docs/docs/transfers), or [TUI](/docs/docs/tui).
