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

The default native image is `ghcr.io/nvidia/nemocua:latest`; `--lite` uses the same image. Install Cosign before creation: the CLI verifies the selected image signature with its embedded key and builds from the verified manifest digest. Cached images are checked too, so `--pull-policy never` does not remove the need to access the signature repository.

For a private GHCR package, authenticate Docker with a GitHub token that can read packages, or set `NEMOCUA_REGISTRY_USERNAME` and `NEMOCUA_REGISTRY_TOKEN` before a pull. These credentials are used only for GHCR and are separate from VM service-release credentials. Custom registries use the operator's Docker credentials.

With `AWS_ENV=1`, default native creation uses the pre-pulled `nemocua-agent:latest` alias. Its image and mirrored signatures must still pass verification. The optional Codex runtime uses `ghcr.io/nvidia/nemocua:v0.1.0-dev-codex-v1` with the same GHCR authentication flow.

The target-machine link is required before `nemocua task start`. Linking rewrites `[services].base_host` in the sandbox config from `services-vm` to the linked target IP.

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

## Lite entrypoints

`nemocua task session`, `nemocua task view`, and `nemocua task send` work only with sandboxes created with `--lite`; see [Lite mode](./lite.md). Use the `task start` pattern for autonomous execution.
