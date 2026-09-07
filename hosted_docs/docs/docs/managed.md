---
id: managed
title: NeMoCUA Agent
description: Default managed sandbox setup and task flow.
---

## Setup

```bash
nemocua gateway start
nemocua router start --foreground
nemocua vm add
nemocua sandbox create
nemocua sandbox link <sandbox-name> <vm-name>
```

The agent runs in an OpenShell sandbox on the operator machine. The target machine is the linked VM or physical machine that hosts computer, browser, and terminal services.

The target-machine link is required before `nemocua task start`. Linking rewrites `[tool_servers].base_host` in the sandbox config from `services-vm` to the linked target IP.

## Run a task

```bash
nemocua task start <sandbox-name> --task-id demo-task --query "open settings"
nemocua task status <sandbox-name> --task-id demo-task
```

Today there is one active task per linked target. If a task is already active, a second start is rejected instead of orphaning the first task.

## Inspect and clean up

```bash
nemocua sandbox list
nemocua sandbox status <sandbox-name>
nemocua sandbox log <sandbox-name>
nemocua sandbox unlink <sandbox-name>
```

Unlink removes the target-machine service endpoints from OpenShell policy and restores `base_host = "services-vm"`. **It does not destroy the sandbox.** If the in-sandbox config rewrite fails, the CLI rolls back the local registry change.

For the full sandbox and task command surfaces, see [CUA Task Management](../cua-task-management/index.md).

## Lightweight entrypoints

`nemocua task view` and `nemocua task send` are exposed command surfaces, but they are not implemented for working task execution yet. Use the `task start` pattern today.
