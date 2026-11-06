---
title: Architecture
---

import workflowImage from '@site/static/img/workflow.png';
import architectureSimpleImage from '@site/static/img/arch_simple.png';

# Architecture

## System Overview

NeMoCUA CLI is a Go/Cobra-based operational CLI for computer use agents. It provisions and manages agent sandboxes through OpenShell, manages multi-model inference routing and VMs, and provides a persisted harness task surface through `nemocua task`.

It has two distinct roles:

- **Operator / admin surface** — provisioning agent sandboxes, managing target machines, configuring inference routing, viewing logs, and using Lite direct-service commands.
- **Machine-oriented task surface** — running and managing tasks inside sandboxes, tracking the active task ID locally, and enforcing one active task per sandbox.

In the current managed task-execution path, the CLI starts work with `nemocua task start <target> --task-id <id> [--query "..."]`. That command runs the agent harness inside the selected sandbox and stores active-task metadata in the local sandbox registry.

### OpenShell managed gateway

The runtime is fixed to OpenShell `v0.1.4` and uses the default workspace for creation. NeMoCUA provisions exactly one managed user service with TLS and mTLS user RPC authorization and OpenShell-managed sandbox bearer tokens, file-backed gateway JWT keys, a persisted Docker Unix endpoint, and a digest-pinned supervisor. All operations use the name and endpoint in its manifest, even if OpenShell's active registration changes externally.

The launchd/systemd identity is deterministically derived from the canonical gateway-state directory. Lifecycle commands verify the real service, PID, listener, and every SQLite database holder before mutation, and record `stopped` only after all four are inactive. Unknown database users fail closed and are never terminated automatically. Verified older NeMoCUA service identities migrate without replacing the database or sandbox records; external and NemoClaw services are not migrated.

This scope applies to tasks, managed logs, router probes and OpenShell configuration, and VM unlink cleanup. Sandbox records with no gateway fields use the manifest without being rewritten; incomplete or conflicting bindings fail before OpenShell runs. The router remains usable without a managed gateway and warns when its OpenShell configuration is skipped.

Destroy requires confirmation, deletes every sandbox hosted by the managed gateway across all workspaces, clears the local registry, and removes the exact service, registration, and gateway state. The fixed-version binary cache remains.

Structured sandbox creation already waits for `Ready`. NeMoCUA validates the resulting object once more before saving local metadata, avoiding the former independent polling and process-termination race.

<figure className="architectureImage architectureImageWorkflow">
  <img src={workflowImage} alt="NeMoCUA CLI component workflow" />
</figure>

## Three-Layer Architecture

<figure className="architectureImage architectureImageSimple">
  <img src={architectureSimpleImage} alt="NeMoCUA CLI connects local agent sandboxes to target machines" />
</figure>

_Three-layer architecture: the operator machine runs `nemocua-cli`, OpenShell hosts agent sandboxes, and each sandbox links to a target machine, which can be a VM or physical machine._

### Harness Layer (External)

The harness layer consists of AI agent orchestrators such as Claude Code, Codex, OpenCode, OpenClaw, or a human operator that drive NeMoCUA CLI and consume command output, task state, and logs.

External orchestrators may launch separate CLI processes for parallel work. This repository does not implement a Harness Orchestrator/Instance protocol, a stdin-driven task bridge, or a streaming stdout event protocol; callers use CLI arguments, command output, and exit status.

### NeMoCUA CLI Layer

The CLI's responsibilities are:

- **Cobra command surface** — structured commands for task execution, sandbox lifecycle, inference routing, log viewing, and Lite actions. Accessible for AI harnesses.
- **Managed Task Launcher** — starts and manages sandbox tasks, waits for task status, and records active task metadata locally.
- **Single-Task Guard / Stop Flow** — rejects conflicting task starts on the same sandbox and can stop the tracked task with `nemocua task stop`. **Ensures a target only receives a single task at a time.**
- **Sandbox + Target Manager** — provisions, edits, destroys, and inspects agent sandboxes plus registered target machines.
- **Inference Control Plane** — manages provider credentials, and route aliases for multi-model inference through the fixed HTTP router.
- **Interactive UX** — Bubbletea/Lipgloss TUI for logs and operator-oriented inspection.

The CLI does **not** own the in-sandbox workflow itself, but it does own the local record of linked target-machine metadata and active task metadata in `~/.nemocua/sandboxes.yaml`.

### OS Execution Layer

Task execution spans three runtime areas: an OpenShell agent sandbox on the operator machine, a linked target machine where desktop services run, and a shared inference plane.

#### Agent Sandboxes (OpenShell on the operator machine)

```mermaid
flowchart LR
  subgraph operator["Operator machine"]
    cli["nemocua-cli"]
    subgraph openshell["OpenShell Sandbox Manager"]
      sbx1["Sandbox 1<br>NeMoCUA or Codex agent"]
      sbx2["Sandbox 2<br>NeMoCUA or Codex agent"]
      sbxN["Additional sandboxes"]
    end
    cli --> sbx1
    cli --> sbx2
    cli --> sbxN
  end
```

[NVIDIA OpenShell](https://github.com/NVIDIA/OpenShell) provisions isolated agent sandboxes on the operator machine. Each sandbox contains:

- A **NeMoCUA Agent** runtime or Codex runtime
- Sandbox-local config pointing tool traffic at a linked target machine
- Optional sandbox-local parser enablement through `[parser].enabled`

Sandbox provisioning is a setup-phase operation (`nemocua sandbox create` or equivalent). In the current managed-sandbox flow, `nemocua task start <target> --task-id <id> [--query "..."]` later starts work inside that sandbox. The sandbox does not host the desktop services itself; it acts on the linked target machine.

Parser enablement is sandbox state, not target-link state. `nemocua sandbox create --parser` and `nemocua sandbox edit <sandbox> --parser/--no-parser` rewrite only `[parser].enabled` in the sandbox agent config. Target link/unlink rewrites the target service host and must preserve parser state. Parser endpoint, model, credentials, and timeout remain owned by the packaged agent config.

**Flag validation:**
- `--lite` cannot be combined with `--codex`.
- `sandbox edit --lite` is exposed but deliberately fails before mutation: converting an existing sandbox runtime is not implemented. Create a replacement with `sandbox create --lite` instead.

#### Target Machines (VM or physical machine)

```mermaid
flowchart LR
  subgraph operator["Operator machine"]
    sandbox["OpenShell agent sandbox<br>NeMoCUA or Codex runtime"]
  end

  subgraph target["Target machine<br>VM or physical machine"]
    direction TB
    targetSpacer[" "]
    services["Target services"]
    computer["computer-use service"]
    browser["browser-use service"]
    terminal["terminal-use service"]
  end

  targetSpacer ~~~ services

  sandbox -- "linked target connection" --> services
  services --> computer
  services --> browser
  services --> terminal

  style targetSpacer fill:transparent,stroke:transparent,color:transparent
```

The target machine is where the controlled desktop services run:

- Computer-use, browser-use, and terminal-use services run on the linked target machine.
- `nemocua vm add` registers an existing Multipass instance, external VM, or physical machine.
- `nemocua vm create` can provision a local Multipass VM.
- `nemocua sandbox link <sandbox> <vm>` connects one OpenShell agent sandbox to one registered target.
- The agent runtime remains in the OpenShell-managed sandbox and calls computer, browser, and terminal services directly over HTTPS on ports 8000, 8001, and 8002. SSH is used separately for target provisioning, validation, and noVNC forwarding.

#### Inference

Agents call `http://host.openshell.internal:8090/v1` through OpenShell binary, destination, and HTTP-rule enforcement. The router owns aliases, upstream credentials, and per-request model selection.

```mermaid
flowchart TB
  agent["Sandbox agent<br>model alias: nemocua/planning<br>header: X-Model-Id"]
  openshell["OpenShell network policy<br>binary, destination, HTTP rules"]
  router["Inference router<br>Go proxy on :8090<br>alias lookup in router.yaml"]
  upstream["Upstream providers<br>NVIDIA Inference Hub, NVCF, OpenAI-compatible, local"]

  agent --> openshell --> router --> upstream

  router -. "nemocua/planning -> configured upstream model" .-> upstream
  router -. "nemocua/general -> configured upstream model" .-> upstream
  router -. "nemocua/parser -> optional parser route" .-> upstream
```

The inference router is:

- **OpenAI-compatible** — standard chat-completions style proxy
- **Parser-capable** — optional parser-capability routing through `POST /v1/completions` for image-in/parser-JSON-out providers such as NVCF
- **Stateless and config-driven** — route table + provider credentials from `~/.nemocua/router.yaml`
- **Low overhead** — HTTP rewrite + forward only
- **Hot-reloadable** — route table changes do not require sandbox recreation

Parser execution is optional. When enabled, the agent runtime sends parser requests through `nemocua/parser`, and the inference router selects a parser-capability route. Parser providers use the exact upstream POST target as `base_url`; the target-machine services remain raw desktop/browser/terminal APIs and do not contain parser client logic.

## Commands

The CLI exposes managed task commands plus richer operator/admin commands.

| Command group | Primary commands | Purpose |
|---|---|---|
| Root | `login`, `logout`, `version`, `upgrade`, `status` | Authentication, versioning, upgrade, and system health checks. |
| `gateway` | `status`, `start`, `stop`, `destroy`, `info`, `select` | Managed OpenShell gateway lifecycle and registration restoration. |
| `task` | `list`, `start`, `status`, `result`, `events`, `logs`, `pause`, `stop`, `inject`, `respond`, `destroy` | Persisted CUA task launch, inspection, logs, and cooperative control. |
| `task feedback` / `task plan` | `list`, `show` | Inspect feedback requests and persisted plans. |
| `task session` / `task view` / `task send` | `session start\|status\|terminate <target>`, `view <target>`, `send <target> --service ... --method ... --path ...` | Lite direct-service entrypoints. |
| `router` | `start`, `stop`, `status`, `route ...`, `provider ...`, `probe` | Inference router lifecycle, provider records, route aliases, and sandbox probes. |
| `actions` | `actions` | Describe Lite service actions and request shapes. |
| `sandbox` | `create`, `destroy`, `edit`, `link`, `model`, `list`, `status`, `info`, `log`, `tools`, `unlink` | OpenShell sandbox lifecycle, parser state, target linking, and inspection. |

All levels support `--help`. Global flags include `--config`, `--verbose`, and `--output json|text`.

In this branch, the implemented task-execution surface is `nemocua task ...`.

### Command Surface Conventions

| Surface | Purpose |
|---|---|
| `nemocua task start` | Start or resume a persisted harness task after the sandbox target-link preflight. |
| `nemocua task status/result/events` | Read persisted harness state, result, and events. |
| `nemocua task pause/stop/inject/respond/destroy` | Cooperative task control. |
| `nemocua task feedback/plan` | Inspect feedback requests and persisted plans. |
| `nemocua task session/view/send` | Lite direct-service interface. |
| `nemocua gateway ...` | OpenShell gateway lifecycle and selection. |
| `nemocua sandbox create` | Provision a sandbox and exit once creation succeeds. |
| `nemocua sandbox list` | Compact table of live sandboxes with reconciled local metadata. |
| `nemocua sandbox status` | Fast single-field live state check. |
| `nemocua sandbox info` | Full single-sandbox detail dump. |
| `nemocua sandbox ...` | Provisioning, editing, inspection, target linking, and teardown. |
| `nemocua router ...` | Inference provider and route management. |
| `nemocua actions` | Discover Lite service actions and request shapes. |

## Internal Components

| Component | Responsibility |
|---|---|
| **Auth Manager** | Login/logout and credential handling for operator-facing CLI usage. |
| **Config Store** | Local state under `~/.nemocua/`, including `router.yaml`, `sandboxes.yaml`, `vms.yaml`, logs, OpenShell assets, and service caches. Does not store task records. |
| **Gateway Manager** | Wraps OpenShell gateway operations (`status`, `start`, `stop`, `destroy`, `info`, `select`) for operator/admin workflows. |
| **Sandbox Manager** | Wraps OpenShell for sandbox lifecycle (`create`, `destroy`, `edit`, `list`, `status`, `info`) and sandbox metadata stored in `~/.nemocua/sandboxes.yaml`. `create` prepares temporary Docker registry credentials for the selected sandbox image, invokes OpenShell, and exits after successful provisioning. `list` treats OpenShell sandbox inventory as the source of truth, then reconciles local metadata. `status` renders the parsed live state only, while `info` renders the full single-sandbox detail view. Sandbox-to-target-machine link metadata is persisted per sandbox. |
| **Sandbox Linker** | Links or unlinks a managed sandbox to a registered target machine, persists that relationship in the sandbox registry, rewrites `/app/config/config.toml` inside the sandbox so `[services].base_host` points at the linked target IP, incrementally updates the OpenShell network policy for target service ports `8000-8002`, and restores `services-vm` plus removes those endpoints on unlink. Target ownership is exclusive at the CLI layer: one target machine, one linked sandbox. Target occupancy is derived from sandbox records rather than persisted in both registries. |
| **VM Manager** | Creates or registers target machines, deploys and validates VM/BYOVM service endpoints over SSH, stores credentials, and manages the noVNC tunnel. Sandbox-to-service API traffic is not tunneled through SSH. |
| **Managed Task Launcher** | Starts tasks inside managed sandboxes, records active task metadata, rejects conflicting starts on the same sandbox, and supports cooperative cleanup. |
| **Inference Router** | Starts/stops the inference router, manages provider credentials, and edits alias-to-upstream model routes. |
| **Lite Request Runner** | Runs lite `task session` / `task view` / `task send` commands through the native agent inside the sandbox, which forwards allowlisted requests to target-machine services. |
| **Action Catalog** | Static description of Lite service actions and request shapes exposed by `nemocua actions` (e.g. `POST /mouse/click` with a `state_id` and target). |
| **TUI / Log Viewer** | Bubbletea/Lipgloss interface for container logs and persisted execution logs. |

## Execution Interfaces

### Autonomous Mode

The **currently implemented** managed autonomous path is `nemocua task start <target> --task-id <id> [--query "..."]`.

- `nemocua task start <target> --task-id <id> [--query "..."]` starts or resumes a persisted task inside the sandbox.
- Managed sandbox query launches require a linked target machine first. This is a local preflight check against sandbox metadata, not a live target reachability guarantee.
- The CLI stores `active_task_id`, `active_task_runs_dir`, and `last_task_start_at` in `~/.nemocua/sandboxes.yaml`.
- The current CLI implements cooperative task reads and controls through the harness entrypoint.

**Task concurrency model:** Autonomous execution is single-lane per target. A given sandbox or VM should have at most one active autonomous task at a time for a given harness-controlled session lane. On the same target, the harness should enqueue subsequent work instead of launching parallel agents that share the same runtime, workspace, and background process state. Concurrency should come from multiple targets: the same harness process may coordinate separate autonomous tasks across different sandboxes or VMs in parallel, with one active task per target lane.

### Lite Mode

Lite mode is the direct-service path for local IDE harnesses or operators that want to do their own reasoning.

- Enabled at sandbox creation time with `--lite`; the sandbox runs the native agent image
- `nemocua task session start|status|terminate <target>` manage the single running Lite session
- `nemocua task view <target>` captures a screenshot and returns its `state_id`; `nemocua task send <target> --service ... --method ... --path ...` sends one request to a route listed by `nemocua sandbox tools <target>`
- No bridge workflow or autonomous planning loop is involved
- Use the `task start` pattern for autonomous execution
- The current CLI enforces the single-task-per-target rule by rejecting a new `--query` launch when the target already has a live autonomous task. This avoids orphaning the older background process until target-local queueing is implemented.

**Session context ownership:** In Lite mode, the CLI maintains no session memory; the agent records the session and its requests inside the sandbox. Each `view` / `send` invocation is independent. The harness is responsible for tracking its own action history, visual context, and reasoning state across calls. In the current managed autonomous path, the workflow runs inside the sandbox and the CLI only tracks local sandbox metadata such as the active task ID.

## Inference Layer

### The Problem

OpenShell grants network access; the router selects an upstream per request. The default router setup used by this repo defines two primary aliases: `nemocua/planning` and `nemocua/general`.

### The Solution: Inference Router

Use a provider and model IDs available to your account. The NVIDIA examples below override the internal default endpoint. Replace the model placeholders before running them; screenshot requests need a vision-capable model. The default endpoint reference remains unchanged because it describes current code, not the public setup.

A lite, config-driven Go HTTP proxy that presents a single OpenAI-compatible endpoint to OpenShell while routing requests to multiple upstream models based on the `model` alias in the request.

```bash
# Configure upstream providers
nemocua router provider create --name nvidia-prod --type nvidia --base-url https://integrate.api.nvidia.com --from-existing

# Define alias routes
nemocua router route add --alias nemocua/planning --provider nvidia-prod --model '<available-vision-model-id>' --timeout 60
nemocua router route add --alias nemocua/general --provider nvidia-prod --model '<available-vision-model-id>' --timeout 60

# Start the host-local HTTP router on fixed port 8090
nemocua router start

# Verify inference reachability from a sandbox
nemocua router probe <sandbox-id>
```

### Route Table

The route table lives in `~/.nemocua/router.yaml`:

```yaml
listen: ":8090"
routes:
  nemocua/planning:
    provider: nvidia-prod
    model: <available-vision-model-id>
    timeout: 60
  nemocua/general:
    provider: nvidia-prod
    model: <available-vision-model-id>
    timeout: 60
providers:
  nvidia-prod:
    type: nvidia
    base_url: https://integrate.api.nvidia.com
    api_key_env: NVIDIA_API_KEY
```

### How It Works

1. `nemocua router start` starts the HTTP proxy on fixed port `8090`, independently of gateway state.
2. Sandbox creation includes the router block in the existing policy and writes the fixed API base `http://host.openshell.internal:8090/v1` into agent configuration.
3. OpenShell enforces the binary, destination, and HTTP rules without rewriting model aliases.
4. The router reads `X-Model-Id` first (falls back to body `model` if absent) and looks up the alias in `router.yaml`.
5. The router rewrites the `model` field to the upstream model ID, injects the correct credentials, and forwards the request.
6. For Anthropic providers, the router performs full protocol translation (OpenAI format ↔ Anthropic format, including streaming).
7. The response returns through the same chain to the sandbox.

### Provider Types

- **NVIDIA internal Inference Hub** — credentials sourced from `NVIDIA_API_KEY`
- **NVIDIA Cloud Functions** — credentials sourced from `NVCF_API_KEY`
- **OpenAI-compatible** — arbitrary base URL plus API key
- **Anthropic** — credentials sourced from `ANTHROPIC_API_KEY`
- **Local server** — Ollama, vLLM, LM Studio, or host-backed inference reachable from the host

By default, the sandbox package in this repo points its primary LLM calls at `nemocua/general` and its planning-oriented calls at `nemocua/planning`.

### Model Alias Use

Aliases are configured through `nemocua router route ...`. Inside a sandbox, agent code uses aliases with the `X-Model-Id` header for multi-model routing:

```python
from openai import OpenAI

client = OpenAI(base_url="http://host.openshell.internal:8090/v1", api_key="unused")

# The optional X-Model-Id header takes precedence over the body model
plan = client.chat.completions.create(
    model="nemocua/planning",
    messages=[...],
    extra_headers={"X-Model-Id": "nemocua/planning"}
)
general = client.chat.completions.create(
    model="nemocua/general",
    messages=[...],
    extra_headers={"X-Model-Id": "nemocua/general"}
)
```

### Design Properties

- **No direct model selection in sandbox code** — agents see aliases only
- **Multi-model routing** — selects aliases from `X-Model-Id` or the JSON `model` field
- **Full protocol translation** — Anthropic requests/responses translated to/from OpenAI format automatically
- **Low overhead** — simple HTTP rewrite and forward, no inference workload inside the router
- **Hot-reloadable** — route and provider updates do not require recreating sandboxes
- **Multi-provider** — different aliases can map to different upstream vendors
- **Policy-authorized** — sandbox creation supplies router access; router startup does not register an OpenShell provider
- **Operator-managed** — controlled through the `nemocua router ...` command group

### Router Command Tree

| Command | Purpose | Notes |
|---|---|---|
| `nemocua router start [--foreground]` | Start the inference router. | Daemonizes by default, writes a PID file, uses fixed port 8090 independently of gateway state, and hot-reloads `~/.nemocua/router.yaml`. |
| `nemocua router stop` | Stop the inference router. | Reads the PID file, falls back to port lookup when needed, then stops the process. |
| `nemocua router status` | Show router health and configuration. | Reports running state, PID, listen address, uptime, route table, provider list, and supports `--output json`. |
| `nemocua router route add` | Add an alias route. | Requires `--alias`, `--provider`, and `--model`; supports `--capability chat\|parser` and `--timeout`. |
| `nemocua router route list` | List alias-to-model mappings. | Shows alias, provider, model, capability, and timeout. |
| `nemocua router route remove <alias>` | Remove an alias route. | Deletes the route from `router.yaml`. |
| `nemocua router provider create` | Create an upstream provider. | Supports `--name`, `--type`, `--base-url`, `--api-key-env`, `--from-existing`, and process-local `--api-key-stdin`; raw `--api-key` values are rejected. |
| `nemocua router provider update <name>` | Update provider configuration. | Applies only non-empty values; errors if the provider does not exist. |
| `nemocua router provider list` | List providers. | Shows provider name, type, key environment variable, and credential status. |
| `nemocua router provider delete <name>` | Remove a provider. | Blocked while any route still references the provider. |
| `nemocua router probe <sandbox-id>` | Repair policy and verify sandbox-to-router access. | Repairs the owned router block and waits for activation, ensures the router is running, sends a probe request with `X-Model-Id`, and reports success when the router responds. |

Provider defaults:

| Type | Default base URL | Default key env |
|---|---|---|
| `nvidia` | `https://inference-api.nvidia.com` | `NVIDIA_API_KEY` |
| `nvcf` | `https://api.nvcf.nvidia.com` | `NVCF_API_KEY` |
| `openai` | `https://api.openai.com` | `OPENAI_API_KEY` |
| `anthropic` | `https://api.anthropic.com` | `ANTHROPIC_API_KEY` |
| `local` | Must provide `--base-url` | No key required |

### Sample Configuration File (`~/.nemocua/router.yaml`)

```yaml
listen: ":8090"                              # Proxy listen address
public_url: http://host.openshell.internal:8090/v1  # URL OpenShell uses to reach router
                                             # (auto-derived from listen if not set)
routes:
  nemocua/planning:
    provider: nvidia-prod
    model: <available-vision-model-id>
    timeout: 60
  nemocua/general:
    provider: nvidia-prod
    model: <available-vision-model-id>
    timeout: 60

providers:
  nvidia-prod:
    type: nvidia
    base_url: https://integrate.api.nvidia.com
    api_key_env: NVIDIA_API_KEY
```

## Data Flows

### Inference Setup (one-time or infrequent)

```mermaid
sequenceDiagram
  participant User
  participant CLI as nemocua CLI
  participant Config as router.yaml
  participant OpenShell

  User->>CLI: nemocua router route add
  CLI->>Config: persist provider and alias route
  User->>CLI: nemocua router start
  CLI->>CLI: start proxy on :8090
  User->>CLI: nemocua sandbox create
  CLI->>OpenShell: create with image and router access policy
  CLI-->>User: router started
```

### Inference Request from a Sandbox

```mermaid
sequenceDiagram
  participant Agent as Sandbox agent
  participant OpenShell as Network policy enforcement
  participant Router as Inference router
  participant Upstream as Upstream provider

  Agent->>OpenShell: HTTP host.openshell.internal:8090/v1 with model alias
  OpenShell->>Router: authorize binary, destination and HTTP path
  Router->>Router: resolve alias and inject credentials
  Router->>Upstream: forward with upstream model ID
  Upstream-->>Router: model response
  Router-->>OpenShell: normalized response
  OpenShell-->>Agent: response
```

### Sandbox and Target Setup

```mermaid
sequenceDiagram
  participant User
  participant CLI as nemocua CLI
  participant OpenShell
  participant Target as Target machine

  User->>CLI: nemocua vm add
  CLI->>Target: deploy and validate services
  CLI-->>User: target ready
  User->>CLI: nemocua sandbox create
  CLI->>OpenShell: create agent sandbox
  OpenShell-->>CLI: sandbox ready
  User->>CLI: nemocua sandbox link sbx vm
  CLI->>OpenShell: rewrite sandbox tool host
  CLI->>CLI: persist sandbox-to-target link
  CLI-->>User: linked
```

### Task Execution — Managed Query Flow

```mermaid
sequenceDiagram
  participant User as User / Harness
  participant CLI as nemocua CLI
  participant Sandbox
  participant Target as Target machine

  User->>CLI: nemocua task start sbx --task-id task-1 --query "..."
  CLI->>CLI: verify target link and concurrency
  CLI->>Sandbox: start managed task
  Sandbox->>Target: call computer/browser/terminal services
  CLI-->>User: task ID recorded
```

`sandbox create` provisions only the agent sandbox. `vm add` or `vm create` prepares the target machine separately, and `sandbox link` connects the two. `nemocua task start <target> --task-id <id> [--query "..."]` then starts work inside the sandbox and stores active task metadata locally.

### Task Control — Managed Query Flow

#### Prevent Concurrent Launches

```mermaid
sequenceDiagram
  participant User as User / Harness
  participant CLI as nemocua CLI
  participant Sandbox

  User->>CLI: nemocua task start sbx --task-id task-2
  CLI->>Sandbox: check active task for target
  Sandbox-->>CLI: active task exists
  CLI-->>User: reject conflicting start
```

The CLI enforces one active managed query task per sandbox-linked target. Before a start, it asks the harness for active tasks on that target. If another task is active, the new start is rejected. If the active task ID matches the requested task ID, the command follows the resume path.

#### Stop an Active Task

```mermaid
sequenceDiagram
  participant User as User / Harness
  participant CLI as nemocua CLI
  participant Sandbox

  User->>CLI: nemocua task stop sbx --task-id task-1
  CLI->>Sandbox: read task metadata
  CLI->>Sandbox: request stop
  Sandbox-->>CLI: stopped
  CLI-->>User: clear active task
```

`nemocua task stop <target> --task-id <id>` uses the harness stop command and clears matching local active-task metadata after the harness command succeeds.

### Interactive Log Viewer

```mermaid
sequenceDiagram
  participant User
  participant CLI as nemocua CLI TUI
  participant OpenShell
  participant Logs as Log storage

  User->>CLI: nemocua sandbox log sbx
  CLI->>OpenShell: fetch sandbox container logs
  CLI->>Logs: read task execution logs
  OpenShell-->>CLI: container logs
  Logs-->>CLI: execution events
  CLI-->>User: combined log view
```

## Local Configuration

Local CLI configuration remains under `~/.nemocua/`:

| Path | Purpose |
|---|---|
| `cache/` | Service packages and reusable setup artifacts. |
| `openshell/` | Local OpenShell assets. |
| `router.yaml` | Inference routes and provider config. |
| `sandboxes.yaml` | Local sandbox registry and active task metadata. |
| `vms.yaml` | Registered VM or physical-machine targets. |

## Technology Stack

| Technology | Purpose |
|---|---|
| **Go** | NeMoCUA CLI implementation language |
| **Python** | NeMoCUA agent runtime |
| **Rust (binary)** | Codex binary packaged inside OpenShell sandboxes |
| **spf13/cobra** | Command framework |
| **spf13/viper** | Configuration management |
| **charmbracelet/bubbletea** | Interactive TUI |
| **charmbracelet/lipgloss** | TUI styling |
| **golang.org/x/crypto/ssh** | VM/BYOVM provisioning, validation, and noVNC forwarding |
| **net/http** / `httputil` | Inference router and lite HTTP proxying |
| **NVIDIA OpenShell** | Sandbox provisioning, lifecycle, and managed task execution inside sandboxes |
| **FastAPI** | Tool-service API implementation behind the target machine's required HTTPS endpoints |
| **In-sandbox filesystem** | Persisted harness task state, run metadata, and logs under the harness runs directory |
| **GitHub Actions** | Go and documentation checks, plus cross-platform CLI release packaging |
| **Docusaurus / React** | Documentation site |

## Installation and Release

The GitHub Actions release workflow builds Linux and macOS CLI archives for x86-64 and ARM64 when a stable or development GitHub Release is published. It uploads `nemocua_<version>_<os>_<arch>.tar.gz` archives and `checksums.txt`, with legal notices and third-party licenses in each archive. Go builds inject the version, source commit, and build date.

CLI and signed service packages use [NVIDIA/NemoCUA GitHub Releases](https://github.com/NVIDIA/NemoCUA/releases), under separate CLI and `services-v<version>` tags. Native and Lite agent images use `ghcr.io/nvidia/nemocua` with signature verification enabled by default (`--skip-image-verification` permits unsigned development images); the optional Codex image uses the pinned `ghcr.io/nvidia/nemocua:v0.1.0-dev-codex-v1` tag.

The release workflow also publishes checksummed installer scripts and a `nemocua-cli.tar.gz` skill archive. The installers use GitHub release paths and versioned CLI archive names. Pin a CLI release with `NEMOCUA_INSTALL_VERSION` or `NEMOCUA_AGENT_SKILL_VERSION` when the repository's latest release is not a CLI release. Hosted site links remain placeholders; no site deployment is configured. Repository access, image access, and model-provider credentials are separate.

## CUA Task Management

[CUA Task Management](../cua-task-management/index.md) describes the current sandbox and task command surfaces.
