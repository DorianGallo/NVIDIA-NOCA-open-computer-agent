---
title: Quickstart
description: Quickstart for NeMoCUA CLI.
---

NeMoCUA CLI manages the lifecycle of OpenShell agent sandboxes on the operator machine, links each sandbox to a target machine, and provides an operator surface for task execution, inference routing, target management, logs, and local state.

It runs the NeMoCUA agent, or the optional Codex runtime, within OpenShell. The agent acts on a linked VM or physical machine where computer, browser, and terminal services run. Both native and Codex images use GHCR; private packages require registry credentials.

## 1. Install the CLI

Download a CLI archive from [NVIDIA/NemoCUA Releases](https://github.com/NVIDIA/NemoCUA/releases), or follow the source-build steps in [Installation](./installation.md). Hosted installer URLs remain placeholders until migration is complete.

Confirm the binary is on your `PATH`:

```sh
nemocua version
```

## 2. Confirm Docker

NeMoCUA uses Docker through OpenShell for managed sandboxes. Confirm the Docker CLI can reach the active Docker engine:

```sh
docker ps
docker run --rm python:3.10-slim python -c 'import platform; print(platform.system(), platform.machine())'
```

Expected output starts with `Linux`:

```text
Linux ...
```

On macOS, Colima is recommended. Start Colima and make sure `DOCKER_HOST` points directly at the Colima socket if NeMoCUA or OpenShell cannot find Docker through the default socket:

```sh
colima start
export DOCKER_HOST=unix:///Users/<user>/.colima/default/docker.sock
```

## 3. Install the Agent Skill

Install the `nemocua-cli` skill from the installed CLI:

```sh
nemocua agent-skill install
```

This installs into local Codex, Claude, and generic agent skill directories:

```text
~/.codex/skills/nemocua-cli
~/.claude/skills/nemocua-cli
~/.agents/skills/nemocua-cli
```

## 4. Start the Openshell Gateway

```sh
nemocua gateway start
nemocua gateway status
```

This resolves exactly OpenShell `v0.1.4` and creates the single NeMoCUA-managed authenticated user service or starts it when it is stopped. Other OpenShell registrations are ignored. Set an absolute Unix `DOCKER_HOST` before this step when Docker uses a nondefault socket such as Colima.

Expected status:

```text
Status: Connected
Server: https://127.0.0.1:8080
```

## 5. Configure the Inference Router

Use an API key for a model provider you can access. The example below uses the NVIDIA API endpoint with an explicit base URL. The default `nvidia` provider URL still points to NVIDIA's internal Inference Hub, so do not omit the override for this setup.

Read the key without putting it in shell history:

```sh
printf 'NVIDIA API key: '
read -r -s NVIDIA_API_KEY
printf '\n'
export NVIDIA_API_KEY
```

Configure the provider and routes:

```sh
nemocua router provider create --name nvidia-prod --type nvidia --base-url https://integrate.api.nvidia.com --from-existing
nemocua router route add --alias nemocua/planning --provider nvidia-prod --model '<available-model-id>' --timeout 60
nemocua router route add --alias nemocua/general --provider nvidia-prod --model '<available-vision-model-id>' --timeout 60

nemocua router provider list
nemocua router route list
```

Replace the model placeholders with IDs available to your account. Use a vision-capable model for routes that receive screenshots. OpenAI, Anthropic, and local providers are also supported; see [Inference](../docs/inference.md).

Start the router in the terminal where the key is set and leave it running:

```sh
nemocua router start --foreground
```

In another terminal, verify:

```sh
nemocua router status
```

Expected running status includes:

```text
Status: running
Listen: :8090
Routes: 2
Providers: 1
```

## 6. Prepare a Target Machine

Use Multipass if you want NeMoCUA to create a local VM target. You must ensure that Multipass exists on your machine:

```sh
nemocua vm create
```

Or register an existing physical machine or VM. When prompted for the target kind, use `byovm`:

```sh
nemocua vm add
```

Confirm the target machine:

```sh
nemocua vm list
```

## 7. Create and Link a Sandbox

```sh
nemocua sandbox create
nemocua sandbox list
nemocua sandbox link <sandbox-name> <vm-name>
```

The sandbox hosts the agent runtime on the operator machine. Linking connects that sandboxed agent to the target machine that hosts the computer, browser, and terminal services.

To use the pinned `ghcr.io/nvidia/nemocua:v0.1.0-dev-codex-v1` image instead of the default NeMoCUA agent:

```sh
nemocua sandbox create --codex
```

To enable parser support for the default NeMoCUA agent runtime:

Omniparser is the default parser. For inference setup, sandbox state, and runtime details, see [Inference](../docs/inference.md).

```sh
nemocua sandbox create --parser
nemocua sandbox edit <sandbox-name> --parser
nemocua sandbox edit <sandbox-name> --no-parser
```

## 8. Run a Test Task

```sh
nemocua task start <sandbox-name> --task-id demo-task --query "Take a screenshot and tell me what you see."
nemocua task status <sandbox-name> --task-id demo-task
nemocua task logs <sandbox-name> --task-id demo-task --limit 100
```

Prefer a guided operator view? Open the [TUI guide](../docs/tui.md) after this step to manage sandboxes, targets, tasks, logs, and inference routes from one interface.

## Useful Checks

```sh
docker context ls
docker ps
nemocua gateway status

nemocua router status
nemocua router provider list
nemocua router route list

nemocua vm list
nemocua sandbox list
```

On macOS with Colima:

```sh
colima status
export DOCKER_HOST=unix:///Users/<user>/.colima/default/docker.sock
```

## Core surfaces

- **Managed sandboxes** run the NeMoCUA Agent or Codex runtime inside OpenShell on the operator machine.
- **Target machines** are VMs or physical machines that provide the desktop, browser, and terminal services the agent controls.
- **Inference management** manages provider records and route aliases such as `nemocua/planning`, `nemocua/general`, and `nemocua/parser`.
- **Agent skill installation** copies the embedded `nemocua-cli` skill to local Codex, Claude, and generic agent directories.
- **Task commands** start, inspect, stop, and read logs for persisted harness tasks.

## Architecture

See [Docs](../docs/index.md) for focused setup notes and [Architecture](../architecture/index.md) for the component-level design and implemented CUA task flow.
