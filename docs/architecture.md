# NeMoCUA CLI Architecture

## System Overview

NeMoCUA CLI is a Go/Cobra-based operational CLI for NVLumina. It provisions managed sandboxes and BYOVM targets through OpenShell, manages multi-model inference routing through the NeMoCUA Model Router, and provides a persisted harness task surface through `nemocua task`.

It has two distinct roles:

- **Operator / admin surface** — provisioning sandboxes, managing BYOVM targets, configuring inference routing, viewing logs, and using lightweight direct-service commands.
- **Machine-oriented task surface** — in the current managed flow, launching `/app/run_with_harness.py` inside a sandbox via `openshell sandbox exec`, tracking the active task ID locally, and enforcing a single active task per sandbox.

In the current managed task-execution path, the CLI is not using a separate bridge session. The implemented path is `nemocua task start <target> --task-id <id> [--query "..."]`, which runs the harness inside the sandbox and stores task metadata in the local sandbox registry.

![Architecture Diagram](architecture.png)

`architecture.png` shows the broader product architecture; the implemented managed task path in this branch is the `nemocua task start ...` flow described below.

### OpenShell v0.0.106 gateway boundary

NeMoCUA provisions and manages exactly one OpenShell `v0.0.106` gateway and uses the default workspace for sandbox creation. Its manifest accepts only `ownership: owned` and binds all gateway and sandbox operations to the recorded name and endpoint, independent of OpenShell's externally selected registration. The isolated launchd or systemd user service uses a persisted Unix `DOCKER_HOST`, full mTLS, required client authentication, file-backed gateway JWT signing keys, and the digest-pinned supervisor image.

The service identity is deterministically derived from the canonical managed gateway directory. Manifest schema 2 records that directory's full hash, the canonical SQLite database path, and the exact service-definition hash. Lifecycle commands reconcile the real service, process, listener, and database holders under one mutation lock. They accept ownership only after exact executable, UID, configuration, database, port, and root checks; foreign or ambiguous processes fail closed. A stopped state is written only after the service, PID, listener, and database handle have all disappeared.

New gateway creation is manifest-first. NeMoCUA renders and hashes the config, environment, and platform service definition in memory, atomically publishes a create-only `provisioning` manifest, and only then materializes those files. A provisioning manifest permits a planned artifact to be absent so a crash can resume, but any artifact that exists must match its recorded hash; later lifecycle states require the complete recorded file set.

Schema-1 manifests remain readable for diagnostics. A mutating lifecycle command migrates only fully verified older NeMoCUA services, preserving the existing database, sandbox identity, registration, namespace, port, TLS, and JWT material. NemoClaw and other external services are never migrated or stopped.

The same binding covers harness tasks, managed log refreshes, router probes and OpenShell provider/settings configuration, and VM unlink cleanup. Legacy sandbox records with both gateway fields absent derive their scope from the manifest without being rewritten. One-sided or conflicting bindings are treated as drift and rejected before OpenShell runs. The router itself remains independently usable: if no valid managed gateway can be resolved, OpenShell configuration is skipped with a warning.

Sandbox ownership labels and the local installation ID remain recovery and drift-detection metadata. After confirmation, gateway destroy inventories every workspace, deletes every sandbox hosted by the managed gateway, clears the local registry, then removes the exact service, registration, and gateway state. The pinned binary cache remains.

OpenShell `sandbox create --output json` waits for the upstream Ready transition. NeMoCUA waits synchronously, verifies the returned object with one structured read-back, and persists `sandboxes.yaml` only after identity, labels, workspace, and phase match.

## Three-Layer Architecture

### Harness Layer (External)

The harness layer consists of AI agent orchestrators — Claude Code, Codex, OpenCode, OpenClaw, or a human operator — that drive NeMoCUA CLI and consume its NDJSON event stream.

A Harness Orchestrator coordinates one or more Harness Instances, each of which launches a separate CLI process. For parallelism, the orchestrator launches multiple CLI processes (one per task).

### NeMoCUA CLI Layer

The CLI product is broader than the currently implemented managed task surface. Its responsibilities are:

- **Cobra command surface** — structured commands for task execution, sandbox lifecycle, inference routing, log viewing, and lightweight actions.
- **Managed Task Launcher** — launches `/app/run_with_harness.py` inside a sandbox via `openshell sandbox exec`, waits for harness status, and records active task metadata locally.
- **Single-Task Guard / Stop Flow** — rejects conflicting task starts on the same sandbox and can stop the tracked task with `nemocua task stop`.
- **Sandbox Manager** — provisions, edits, destroys, and inspects managed sandbox targets through OpenShell.
- **Inference Control Plane** — manages the NeMoCUA Model Router, provider credentials, and route aliases for multi-model inference through `inference.local`.
- **Service Proxy / Lightweight Interface** — exposes a direct operator path to computer/browser/terminal services for `--view` / `--send` workflows.
- **Interactive UX** — Bubbletea/Lipgloss TUI for logs and operator-oriented inspection.

At the current managed-task boundary, the CLI does **not** own the in-sandbox workflow itself, but it does own the local record of linked VM metadata and active task metadata in `~/.nemocua/sandboxes.yaml`.

### OS Execution Layer

Two target modes are supported for task execution, plus a shared inference plane:

#### Managed Sandboxes (via OpenShell)

```
┌─────────────────────────────────────────────────┐
│  OpenShell Sandbox Manager                      │
│                        provisions (setup phase) │
│  ┌─────────────────┐  ┌─────────────────┐      │
│  │ Sandbox 1       │  │ Sandbox 2       │ ...  │
│  │ ┌─────────────┐ │  │ ┌─────────────┐ │      │
│  │ │ NeMoCUA      │ │  │ │ NeMoCUA      │ │      │
│  │ │ Agent       │ │  │ │ Agent       │ │      │
│  │ ├─────────────┤ │  │ ├─────────────┤ │      │
│  │ │ Tool Svcs   │ │  │ │ Tool Svcs   │ │      │
│  │ └─────────────┘ │  │ └─────────────┘ │      │
│  └─────────────────┘  └─────────────────┘      │
└─────────────────────────────────────────────────┘
```

[NVIDIA OpenShell](https://github.com/NVIDIA/OpenShell) provisions isolated sandboxes. Each sandbox contains:

- A **NeMoCUA Agent** runtime
- Sandbox-local config pointing tool traffic at either `services-vm` or a linked VM IP
- **Tool Services** connectivity that is expected to terminate on a separate services VM

Sandbox provisioning is a setup-phase operation (`nemocua sandbox create` or equivalent). In the current managed-sandbox flow, `nemocua task start <target> --task-id <id> [--query "..."]` later launches `/app/run_with_harness.py` inside that sandbox with `openshell sandbox exec`. The services VM is provisioned separately and is not part of `sandbox create`.

VM service packages are GitHub Release assets in `NVIDIA/NemoCUA`. Release tags use `services-v<version>`, while assets use `nemocua-services-<platform>-v<version>.<extension>`. For an unset or `latest` version, the CLI lists published releases and selects the newest version containing the target platform archive, including prereleases. An explicit version looks up the matching release tag. Requests start anonymously; after a GitHub `401`, `403`, or `404`, the resolver retries with `GH_TOKEN`, `GITHUB_TOKEN`, or the active `gh auth` credential when one is available. Authenticated asset downloads use the GitHub asset API with `Accept: application/octet-stream`; anonymous downloads use the same API when its URL is present and fall back to `browser_download_url` for compatible metadata. Authorization is restricted to HTTPS requests for `api.github.com` and `github.com`. The asset SHA-256 digest is verified when present, and the archive plus required `service-transport.json` are validated before caching. A valid cache hit for an explicit version skips GitHub entirely.

Before `openshell sandbox create`, the CLI pulls the sandbox base image directly through Docker. The default is `ghcr.io/nvidia/nemocua:latest`; `nemocua sandbox create --base-tag v0.0.1` selects `ghcr.io/nvidia/nemocua:v0.0.1`, and `--codex` selects `ghcr.io/nvidia/nemocua:codex-v1`. NeMoCUA uses Docker's normal credential configuration and does not fetch a registry token, run `docker login`, or create a temporary `DOCKER_CONFIG`. The default pull policy always refreshes an untagged image or `:latest`, while a versioned tag or digest is pulled only when absent. `--pull-policy always|missing|never` overrides that choice, and pulled image layers remain in the local Docker daemon cache. When `AWS_ENV=1`, the CLI instead uses the pre-pulled local image `nemocua/agent:latest` and skips pulling.

The VM service-package resolver also branches on `AWS_ENV=1`. Cache hits continue to use `~/.nemocua/cache/services`. On a cache miss, AWS mode builds the platform-specific archive name from the explicitly pinned version and downloads it with `aws s3 cp` from the base URI supplied in `NEMOCUA_SERVICE_PACKAGE_S3_BASE_URI`. The AWS CLI obtains credentials from the EC2 instance profile. AWS mode never calls GitHub; it requires both the environment variable and an explicit version because the S3 layout has no latest-version index.

Managed Multipass VM creation is base-clone driven. The durable `nemocua-vm-base` instance remains stopped and is not stored in `vms.yaml`. Linux service packages are installed under `/opt/nemocua/services/<version>` so their launchers survive the cloned guest's boot-time cleanup of `/tmp`; after a verified installation, `/opt/nemocua/services/active-stage.json` records the exact version and path used by later refreshes. When the base exists, `vm create` clones and starts it, rotates the clone's SSH/VNC/service credentials, validates the clone, and registers only the generated clone name. When it is absent, the normal cloud-init, desktop, and service deployment sequence targets `nemocua-vm-base`; after successful deployment the CLI stops the base, clones it to the generated name, starts and validates the clone, restarts the cloned NeMoCUA service processes with the clone's auth token, and registers that clone. Failures before the base is complete remove the partial base; failures after the base is stopped preserve it and clean up only a partially created clone.

**Flag validation:**
- `--segment` requires `--lightweight`. The CLI rejects `--segment` without `--lightweight` at sandbox create time.
- `--lightweight` requires a managed sandbox. The CLI rejects `--lightweight` when `--byovm` is specified, because Lite requests run through the managed sandbox with `openshell sandbox exec`.

#### BYOVM — Bring Your Own VM

```
┌──────────────────────────┐     ┌────────────────────────┐
│ Agent Sandbox            │     │ External VM            │
│ (OpenShell-managed)      │────▶│                        │
│                          │ SSH │ ┌────────────────────┐ │
│ ┌──────────────────────┐ │     │ │ computer_use       │ │
│ │ NeMoCUA Agent         │ │     │ ├────────────────────┤ │
│ │ runtime              │ │     │ │ browser_use        │ │
│ └──────────────────────┘ │     │ ├────────────────────┤ │
└──────────────────────────┘     │ │ terminal_use       │ │
                                 │ └────────────────────┘ │
                                 └────────────────────────┘
```

For users who provide their own VMs:

- All three tool-service APIs (computer use, browser use, terminal use) are deployed to the target VM.
- A NeMoCUA Agent sandbox is still provisioned through OpenShell.
- The agent runtime remains in the OpenShell-managed sandbox and reaches VM services through SSH tunnels.
- The CLI exposes the same operator-level VM-link and sandbox-management model regardless of target mode.

#### Inference Routing (NeMoCUA Model Router)

OpenShell's `inference.local` supports only a single provider/model configuration at a time. NeMoCUA agents often need multiple models for planning, vision, reasoning, and general execution. The **NeMoCUA Model Router** bridges that gap.

```
┌─────────────────────────────────┐
│ Sandbox                                          │
│                                                  │
│ Agent calls inference.local                      │
│ model: "nemocua/planning"                         │
│ X-Model-Id: "nemocua/planning"  ← header      │
└──────────────────┬───────────────────────────────┘
                   │
                   ▼
┌──────────────────────────────────────────────────┐
│ OpenShell Privacy Router                         │
│ inference.local                                  │
│ provider: "nemocua-router"                        │
│ model: <default alias>                           │
│                                                  │
│ Rewrites body model → default alias              │
│ X-Model-Id header passes through untouched   │
└──────────────────┬───────────────────────────────┘
                   │ forwards all requests
                   ▼
┌──────────────────────────────────────────────────┐
│ NeMoCUA Model Router                              │
│ (lightweight Go proxy on :8090)                  │
│                                                  │
│ Reads X-Model-Id header first (if present),  │
│ falls back to body model field.                  │
│                                                  │
│  nemocua/planning  → claude-opus (NVIDIA)          │
│  nemocua/vision    → gpt-4.1 (NVIDIA)             │
│  nemocua/reasoning → o4-mini (NVIDIA)             │
│  nemocua/general   → nemotron (NVIDIA)            │
└──────────────────┬───────────────────────────────┘
                   │
                   ▼
┌──────────────────────────────────────────────────┐
│ Upstream providers                               │
│ NVIDIA API Catalog · OpenAI · Anthropic · Local  │
└──────────────────────────────────────────────────┘
```

The Model Router is:

- **OpenAI-compatible** — standard chat-completions style proxy
- **Parser-capable** — optional parser-capability routing through `POST /v1/completions` for image-in/parser-JSON-out providers such as NVCF
- **Stateless and config-driven** — route table + provider credentials from `~/.nemocua/router.yaml`
- **Low overhead** — HTTP rewrite + forward only
- **Hot-reloadable** — route table changes do not require sandbox recreation

Parser execution still happens in `nvlumina`: the computer-control screenshot flow decides whether parser is enabled, calls its configured parser endpoint, and combines parsed elements with vision analysis. When `nvlumina` is configured to use the NeMoCUA router, it sends parser requests to `/v1/completions` with `X-Model-Id: nemocua/parser`; OpenShell permits that standard inference path, and the router uses the alias header to select the parser-capability route. The router posts directly to the parser provider `base_url`, forwards only the screenshot image, and returns parser JSON unchanged. For parser providers, `base_url` is the exact upstream POST target. `lumina-services` remains raw desktop control and does not contain NVCF/parser client logic.

## Command Architecture (Go / Cobra)

The CLI exposes managed task commands plus richer operator/admin commands.

<!-- Hidden compatibility commands retained for future implementation:
nemocua
├── login                          Authenticate user
├── logout                         Clear credentials
-->

```
nemocua
├── version                        Print version
├── upgrade                        Self-update binary
├── status                         System health check
├── gateway
│   ├── status                                  Show current OpenShell connectivity
│   ├── start                                   Start the active OpenShell gateway
│   ├── stop                                    Stop the active OpenShell gateway
│   ├── destroy                                 Destroy the active OpenShell gateway
│   ├── info                                    Show managed gateway details
│   └── select <gateway>                        Select the active OpenShell gateway
├── task
│   ├── list    <target>                            List persisted tasks for a target
│   ├── start   <target> --task-id <id> [--query "..."]
│   ├── status  <target> --task-id <id>
│   ├── result  <target> --task-id <id>
│   ├── events  <target> --task-id <id> [--limit N]
│   ├── logs    <target> --task-id <id> [--limit N]
│   ├── pause   <target> --task-id <id>
│   ├── stop    <target> --task-id <id>
│   ├── inject  <target> --task-id <id> --message "..."
│   ├── respond <target> --task-id <id> --request-id <id> --message "..."
│   ├── destroy <target> --task-id <id>
│   ├── feedback list|show ...
│   ├── plan list|show ...
│   ├── session
│   │   ├── start <target> [--session-id <id>] [--force]        Start Lite session; rejects active sessions unless --force finalizes the old session as interrupted
│   │   └── terminate <target> [--status success|failed|interrupted] [--cleanup-policy preserve|reset|destroy]
│   ├── view    <target> [--segment]                Lightweight screenshot request
│   └── send    <target> --service ... --method ... --path ... [--json] [--param key=value]... Lightweight service request
├── router
│   ├── start [--foreground]                       Start the NeMoCUA Model Router
│   ├── stop                                       Stop the router
│   ├── status                                     Show router health + route table
│   ├── route add --alias ... --provider ... --model ... [--capability chat|parser] [--timeout]
│   ├── route list
│   ├── route remove <alias>
│   ├── provider create --name ... --type ... [--base-url] [--api-key-env] [--from-existing]
│   ├── provider update <name> [--type] [--base-url] [--api-key-env]
│   ├── provider list
│   ├── provider delete <name>
│   └── probe <sandbox-id>                         Verify inference.local from sandbox
├── mcp
│   └── confluence
│       ├── setup
│       ├── start [--foreground]
│       ├── stop
│       └── status
├── actions                                        List supported lightweight action strings
└── sandbox
    ├── create [--byovm <host> | --lightweight [--segment]] [--codex]
    ├── destroy <target>
    ├── link <sandbox> <vm>                       Persist sticky sandbox-to-VM mapping
    ├── mcp
    │   └── sync <target>                         Synchronize local MCP policy and discovery
    ├── model <target> --set <alias>=<provider>/<model> [...]
    ├── model <target> --list
    ├── list                                      List tracked sandboxes in a compact table
    ├── status <target>                           Print the parsed live state only (for example `ready`)
    ├── info <target>                             Print the full single-sandbox detail view
    ├── tools <target>                            Print the NVLumina-reported tool catalog
    ├── log <target>
    └── unlink <sandbox>
```

All levels support `--help`. Global flags include `--config`, `--verbose`, and `--output json|text`.

In this branch, the implemented task-execution surface is `nemocua task ...`.

### Command Surface Conventions

| Surface | Audience | Purpose | Runtime path |
|---|---|---|---|
| `nemocua task start` | Orchestrators / automation | Start or resume a persisted harness task | `openshell sandbox exec` + `/app/run_with_harness.py`, plus local VM-link preflight |
| `nemocua task status/result/events` | Orchestrators / automation | Read persisted harness state, result, and events | Harness JSON read commands |
| `nemocua task pause/stop/inject/respond/destroy` | Orchestrators / automation | Cooperative task control | Harness control commands |
| `nemocua task feedback/plan` | Orchestrators / automation | Inspect feedback requests and persisted plans | Harness JSON read commands |
| `nemocua task view/send` | Operators / external harnesses | Lightweight direct-service interface | `openshell sandbox exec` + `/app/run_lite.py request` |
| `nemocua gateway ...` | Operators / admin | OpenShell gateway lifecycle and selection | OpenShell gateway operations |
| `nemocua sandbox create` | Operators / admin | Provision sandbox and exit once creation succeeds | OpenShell sandbox create |
| `nemocua sandbox mcp sync` | Operators / admin | Strictly reconcile local MCP policy and discovery for an existing sandbox | Host MCP registry + OpenShell policy/registry operations |
| `nemocua sandbox list` | Operators / admin | Compact table of live sandboxes with reconciled local metadata | OpenShell sandbox list + local registry reconciliation |
| `nemocua sandbox status` | Operators / admin | Fast single-field live state check | OpenShell refresh + NeMoCUA state parsing |
| `nemocua sandbox info` | Operators / admin | Full single-sandbox detail dump | OpenShell refresh + rendered metadata |
| `nemocua sandbox tools` | Operators / harness authors | Discover the tool catalog reported by a specific sandbox image | `openshell sandbox exec` + `/app/run.py --tools` or `/app/run_lite.py tools` |
| `nemocua sandbox ...` | Operators / admin | Provisioning, editing, inspection, teardown | OpenShell lifecycle operations |
| `nemocua router ...` | Operators / admin | Model-router and provider management | Local Go router + OpenShell inference config |
| `nemocua actions` | Operators / harness authors | Discover supported lightweight action strings | Static command metadata |

## Internal Components

```
┌──────────────────────────────────────────────────────────────┐
│                        NeMoCUA CLI                             │
│                     (Go + Cobra command app)                  │
│                                                              │
│  ┌──────────────┐  ┌────────────────────┐  ┌──────────────┐  │
│  │ Auth Manager │  │ Config Store       │  │ TUI / Logs   │  │
│  │              │  │ config.yaml        │  │ Bubbletea    │  │
│  └──────────────┘  │ router.yaml        │  └──────────────┘  │
│                    └────────────────────┘                    │
│                                                              │
│  ┌────────────────────┐  ┌──────────────────────────────┐    │
│  │ Sandbox Manager    │  │ Managed Task Launcher        │    │
│  │ OpenShell create   │  │ sandbox exec + task metadata │    │
│  │ destroy/edit/info  │  │ kill flow + concurrency gate │    │
│  └────────────────────┘  └──────────────────────────────┘    │
│                                                              │
│  ┌────────────────────┐  ┌──────────────────────────────┐    │
│  │ Inference Manager  │  │ Service Proxy / SSH Manager  │    │
│  │ router lifecycle   │  │ lightweight view/send        │    │
│  │ route table        │  │ BYOVM deployment + tunnels   │    │
│  └────────────────────┘  └──────────────────────────────┘    │
└──────────────────────────────────────────────────────────────┘
```

<!-- | **Auth Manager** | Login/logout and credential handling for operator-facing CLI usage. | -->
| Component | Responsibility |
|---|---|
| **Config Store** | Local config under `~/.nemocua/`, including `config.yaml` and `router.yaml`. Service-package configuration remains separate from sandbox image access, which uses Docker's credential store. Does not store task records. |
| **Gateway Manager** | Wraps OpenShell gateway operations (`status`, `start`, `stop`, `destroy`, `info`, `select`) for operator/admin workflows. |
| **Sandbox Manager** | Wraps OpenShell for sandbox lifecycle (`create`, `destroy`, `edit`, `model`, `list`, `status`, `info`) and sandbox metadata (stored in `~/.nemocua/sandboxes.yaml`). `create` resolves the image pull policy, pulls the selected `ghcr.io/nvidia/nemocua` image directly with Docker when required, then invokes OpenShell and exits after successful provisioning. Mutable `:latest` defaults to refresh; versioned tags and digests default to cache-on-hit. After provisioning, creation performs best-effort local MCP synchronization: failures are warnings and do not discard the sandbox. `list` treats `openshell sandbox list` as the source of truth for live sandbox inventory, then reconciles `~/.nemocua/sandboxes.yaml` by merging preserved local metadata for matching sandbox names, importing newly discovered live sandboxes, and pruning stale local-only records that no longer exist in OpenShell. `status` renders the parsed live state only, while `info` renders the full single-sandbox detail view. Model alias overrides and sandbox-to-VM link metadata are per-sandbox and persisted in sandbox metadata. In the managed NVLumina flow, the sandbox manager provisions the sandbox and launches the in-sandbox runtime, while the services VM lifecycle is handled separately. |
| **Sandbox Linker** | Links or unlinks a managed sandbox to a registered VM, persists that relationship in the sandbox registry, rewrites `/app/config/config.toml` inside the sandbox so `[tool_servers]` points at the linked VM using the required Computer HTTP / Browser HTTPS / Terminal HTTPS transport, uploads the public VM CA, incrementally updates the OpenShell network policy for VM tool-service ports `8000-8002`, and restores the unlinked `services-vm` defaults on unlink. VM records without the required transport are rejected. VM ownership is exclusive at the CLI layer: one VM, one linked sandbox. VM occupancy is derived from sandbox records rather than persisted in both registries. |
| **Managed Task Launcher** | Runs `/app/run_with_harness.py` inside a managed sandbox via `openshell sandbox exec`, records active task metadata, rejects conflicting starts on the same sandbox, and supports cooperative cleanup. |
| **Inference Manager** | Starts/stops the NeMoCUA Model Router, manages provider credentials, and edits alias-to-upstream model routes. |
| **Local MCP Manager** | Manages host-side MCP daemons and reconciles sandbox access from `~/.nemocua/mcp/servers.yaml`. The Confluence implementation stores Cloud credentials under `~/.nemocua/mcp/confluence.yaml`, merges its discovery entry into the registry, and serves authenticated read-only MCP tools at the configured container-facing URL. Confluence setup prints `nemocua sandbox mcp sync <target>` for existing sandboxes. |
| **Lite Request Runner** | Executes lightweight `view` / `send` requests by invoking `/app/run_lite.py request` inside managed lightweight sandboxes. |
| **Action Catalog** | Static registry for lightweight action strings and expected argument shapes exposed by `nemocua actions` (e.g. `click <x> <y>`, `type <text>`). |
| **GUI Segmenter** | Future parsed-screen enrichment path for lightweight `view` / `send` responses. |
| **SSH Manager** | Deploys and validates BYOVM service endpoints and SSH tunnels. |
| **TUI / Log Viewer** | Bubbletea/Lipgloss interface for container logs and persisted execution logs. |

### Conditional Local MCP Access

The packaged sandbox policy contains no `allow_local_mcp` grant. The host registry is the source of truth: a nonempty valid registry produces the exact local MCP policy block and sandbox discovery file, while a missing or empty registry removes the discovery credentials before revoking the policy block. Unrelated policy sections, network rules, and registry entries are preserved.

`nemocua sandbox mcp sync <target>` is strict and intended for existing sandboxes after MCP setup or any registry change. All entries are validated before the first sandbox runtime call, so an invalid registry cannot partially mutate sandbox state. For nonempty state, synchronization applies policy before uploading discovery credentials. Sandbox creation invokes the same operation best-effort and continues with a warning if synchronization fails.

### Local MCP Port Reservations

Each built-in local MCP has a code-enforced name and endpoint reservation. The reservation keeps the service default, container discovery URL, and OpenShell egress policy aligned. Confluence is currently the only reservation.

| Port | Local MCP | Container-facing endpoint |
|---:|---|---|
| `8091` | Confluence | `http://host.openshell.internal:8091/mcp` |

New built-in MCPs must use an unused port and update the code reservation, this table, their CLI configuration defaults, registry entry, and sandbox network policy in the same change. Reserved ports must not be shared between built-in MCP services.

## Execution Interfaces

### Autonomous Mode

The currently implemented managed autonomous path is `nemocua task start <target> --task-id <id> [--query "..."]`.

- `nemocua task start <target> --task-id <id> [--query "..."]` launches `/app/run_with_harness.py` inside the sandbox with `openshell sandbox exec`.
- Managed sandbox query launches require a linked VM first. This is a local preflight check against sandbox metadata, not a live VM reachability guarantee.
- The CLI stores `active_task_id`, `active_task_runs_dir`, and `last_task_start_at` in `~/.nemocua/sandboxes.yaml`.
- The current CLI implements cooperative task reads and controls through the harness entrypoint.

**Task concurrency model:** Autonomous execution is single-lane per target. A given sandbox or VM should have at most one active autonomous task at a time for a given harness-controlled session lane. On the same target, the harness should enqueue subsequent work instead of launching parallel agents that share the same runtime, workspace, and background process state. Concurrency should come from multiple targets: the same harness process may coordinate separate autonomous tasks across different sandboxes or VMs in parallel, with one active task per target lane.

### Lightweight Mode

Lightweight mode is the direct-service path for harnesses or operators that want to do their own reasoning.

- Enabled at sandbox creation time with `--lightweight` (managed sandboxes only; mutually exclusive with `--byovm`)
- `nemocua task session start <target> [--session-id <id>] [--force]` calls `python3 /app/run_lite.py start [--session-id <id>] [--force]` inside the sandbox; nvlumina rejects an already-running Lite session unless `--force` finalizes it as `interrupted` and starts a replacement
- `nemocua task session terminate <target> [--status success|failed|interrupted] [--cleanup-policy preserve|reset|destroy]` calls `python3 /app/run_lite.py terminate --status <status> --cleanup-policy <policy>` inside the sandbox and finalizes Lite observability artifacts
- `nemocua task view <target>` calls `python3 /app/run_lite.py request --service computer --method GET --path /screenshot/` inside the sandbox
- `nemocua task send <target> --service <computer|browser|terminal> --method <HTTP_METHOD> --path <service-path> [--json '<body>'] [--param key=value]...` forwards direct Lite service requests inside the sandbox
- No bridge workflow or autonomous planning loop is involved
- `--segment` is stored as local sandbox metadata for future parsed-screen enrichment; current direct requests return the raw Lite service response
- In the current managed NVLumina flow, `nemocua task start <target> --task-id <id> [--query "..."]` launches work inside the sandbox and writes nohup logs under `/sandbox/logs/run_with_harness.log`
- Before a managed sandbox query launch, the CLI requires a linked VM and uses the sticky host written into `/app/config/config.toml` by the sandbox linker
- The current CLI enforces the single-task-per-target rule by rejecting a new `--query` launch when the target already has a live autonomous task. This avoids orphaning the older background process until target-local queueing is implemented.

#### Lightweight Response Shape

Both `view` and `send` return the raw Lite service response emitted by `run_lite.py request`:

| Field | Type | Presence | Description |
|---|---|---|---|
| `service` | string | always | Service group: `computer`, `browser`, or `terminal` |
| `method` | string | always | HTTP method used for the service request |
| `path` | string | always | Service endpoint path |
| `status_code` | number | always | HTTP status returned by the service |
| `headers` | object | always | Response headers from the service |
| `body` | object | always | Parsed response body from the service; screenshot responses contain a top-level `screenshot` field inside `body` |

**Session context ownership:** In lightweight mode, the CLI maintains no session memory. Each `view` / `send` invocation is stateless and independent. The harness is responsible for tracking its own action history, visual context, and reasoning state across calls. In the current managed autonomous path, the workflow runs inside the sandbox and the CLI only tracks local sandbox metadata such as the active task ID.

## Inference Layer

### The Problem

OpenShell's `inference.local` supports exactly one provider and one model at a time. NeMoCUA agents need multiple models simultaneously. The default router setup used by this repo defines two primary aliases: `nemocua/planning` and `nemocua/general`.

### The Solution: NeMoCUA Model Router

A lightweight, config-driven Go HTTP proxy that presents a single OpenAI-compatible endpoint to OpenShell while routing requests to multiple upstream models based on the `model` alias in the request.

```bash
# Configure upstream providers
nemocua router provider create --name nvidia-prod --type nvidia --from-existing

# Define alias routes
nemocua router route add --alias nemocua/planning --provider nvidia-prod --model aws/anthropic/bedrock-claude-opus-4-6 --timeout 120
nemocua router route add --alias nemocua/general --provider nvidia-prod --model nvidia/nvidia/nemotron-3-super-v3 --timeout 60

# Start the router (auto-configures OpenShell inference.local)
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
    provider: openai-prod
    model: gpt-5
    timeout: 120
  nemocua/general:
    provider: nvidia-prod
    model: nvidia/nvidia/nemotron-3-super-v3
    timeout: 60
providers:
  nvidia-prod:
    type: nvidia
    api_key_env: NVIDIA_API_KEY
  openai-prod:
    type: openai
    api_key_env: OPENAI_API_KEY
```

### How It Works

1. `nemocua router start` starts the proxy and auto-configures OpenShell to point `inference.local` at the router (via `openshell provider create` + `openshell inference set`).
2. Sandbox code calls `https://inference.local/v1` with a model alias and an `X-Model-Id` header.
3. OpenShell's inference gateway rewrites the body `model` field to the configured default, but the `X-Model-Id` header passes through untouched.
4. The router reads `X-Model-Id` first (falls back to body `model` if absent) and looks up the alias in `router.yaml`.
5. The router rewrites the `model` field to the upstream model ID, injects the correct credentials, and forwards the request.
6. For Anthropic providers, the router performs full protocol translation (OpenAI format ↔ Anthropic format, including streaming).
7. The response returns through the same chain to the sandbox.

### Provider Types

- **NVIDIA API Catalog** — credentials sourced from `NVIDIA_API_KEY`
- **NVIDIA Cloud Functions** — credentials sourced from `NVCF_API_KEY`
- **OpenAI-compatible** — arbitrary base URL plus API key
- **Anthropic** — credentials sourced from `ANTHROPIC_API_KEY`
- **Local server** — Ollama, vLLM, LM Studio, or host-backed inference reachable from the host

By default, the sandbox package in this repo points its primary LLM calls at `nemocua/general` and its planning-oriented calls at `nemocua/planning`.

### Model Alias Ownership

Model aliases are configured **per-sandbox** via `nemocua sandbox model`, not per-task. In the current managed flow, the sandbox's config and metadata determine which model aliases are available before `nemocua task start <target> --task-id <id> [--query "..."]` launches the task inside the sandbox. To change which models a sandbox uses:

```bash
nemocua sandbox model sbx_abc --set nemocua/planning=openai-prod/gpt-5
nemocua sandbox model sbx_abc --set nemocua/vision=nvidia-prod/gpt-4.1
nemocua sandbox model sbx_abc --list
```

Inside a sandbox, agent code uses aliases with the `X-Model-Id` header for multi-model routing:

```python
from openai import OpenAI

client = OpenAI(base_url="https://inference.local/v1", api_key="unused")

# Multi-model: X-Model-Id header bypasses OpenShell's model rewrite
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
- **Multi-model via X-Model-Id header** — bypasses OpenShell's single-model limitation
- **Full protocol translation** — Anthropic requests/responses translated to/from OpenAI format automatically
- **Low overhead** — simple HTTP rewrite and forward, no inference workload inside the router
- **Hot-reloadable** — route and provider updates do not require recreating sandboxes
- **Multi-provider** — different aliases can map to different upstream vendors
- **Auto-configured** — `nemocua router start` automatically registers with OpenShell
- **Operator-managed** — controlled through the `nemocua router ...` command group

### Router Command Tree

```
nemocua router
│
├── start [--foreground]           Start the Model Router proxy
│                                  • Daemonized by default (spawns background process, writes PID file)
│                                  • --foreground runs in the current terminal (Ctrl+C to stop)
│                                  • Auto-configures OpenShell inference.local on startup:
│                                    registers nemocua-router provider and sets inference route
│                                  • Hot-reloads ~/.nemocua/router.yaml via fsnotify
│
├── stop                           Stop the Model Router
│                                  • Reads PID file; if missing, finds process by port via lsof
│                                  • Sends SIGTERM, waits 5s, escalates to SIGKILL
│
├── status                         Show router health and configuration
│                                  • Reports: running/stopped, PID, listen address, uptime
│                                  • Prints route table and provider list from router.yaml
│                                  • Supports --output json
│
├── route                          Manage model alias routes
│   │
│   ├── add                        Add a route mapping alias → provider/model
│   │   --alias <alias>              Model alias (e.g. nemocua/planning)
│   │   --provider <name>            Provider name (must exist in config)
│   │   --model <model-id>           Upstream model ID (e.g. aws/anthropic/bedrock-claude-opus-4-6)
│   │   [--timeout <seconds>]        Per-request timeout (default: 60)
│   │
│   ├── list                       List all alias-to-model mappings
│   │                              Shows: ALIAS, PROVIDER, MODEL, TIMEOUT
│   │
│   └── remove <alias>             Remove a route by alias
│
├── provider                       Manage upstream inference providers
│   │
│   ├── create                     Create a new provider
│   │   --name <name>                Provider name (e.g. nvidia-prod)
│   │   --type <type>                nvidia | openai | anthropic | local
│   │   [--base-url <url>]           Override default base URL (required for local)
│   │   [--api-key-env <var>]        Override default env var name for API key
│   │   [--from-existing]            Validate that the API key env var is already set
│   │
│   │   Preset defaults by type:
│   │     nvidia    → https://inference-api.nvidia.com   NVIDIA_API_KEY
│   │     nvcf      → https://api.nvcf.nvidia.com        NVCF_API_KEY
│   │     openai    → https://api.openai.com             OPENAI_API_KEY
│   │     anthropic → https://api.anthropic.com          ANTHROPIC_API_KEY
│   │     local     → (must provide --base-url)          (no key needed)
│   │
│   ├── update <name>              Update an existing provider's configuration
│   │   [--type <type>]              Change provider type
│   │   [--base-url <url>]           Change base URL
│   │   [--api-key-env <var>]        Change API key env var name
│   │                              Only non-empty values are applied; others unchanged.
│   │                              Errors if provider does not exist (no upsert).
│   │
│   ├── list                       List providers with credential status
│   │                              Shows: NAME, TYPE, KEY ENV, CREDENTIALS (ok/missing/n/a)
│   │
│   └── delete <name>              Remove a provider
│                                  Blocked if any route still references the provider
│
└── probe <sandbox-id>             Verify inference.local reachability from a sandbox
                                   • Ensures router is running (auto-starts if needed)
                                   • Execs curl inside the sandbox via openshell sandbox exec
                                   • Sends nemocua/_probe request with X-Model-Id header
                                   • Reports OK if router responds with "pong"
```

### Configuration File (`~/.nemocua/router.yaml`)

```yaml
listen: ":8090"                              # Proxy listen address
public_url: http://host.openshell.internal:8090/v1  # URL OpenShell uses to reach router
                                             # (auto-derived from listen if not set)
routes:
  nemocua/planning:
    provider: nvidia-prod
    model: aws/anthropic/bedrock-claude-opus-4-6
    timeout: 120
  nemocua/general:
    provider: nvidia-prod
    model: nvidia/nvidia/nemotron-3-super-v3
    timeout: 60

providers:
  nvidia-prod:
    type: nvidia
    base_url: https://inference-api.nvidia.com
    api_key_env: NVIDIA_API_KEY
```

## Data Flows

### Inference Setup (one-time or infrequent)

```
User                    CLI                   Router Config       OpenShell
 │                       │                       │                  │
 │ router route add      │                       │                  │
 │──────────────────────▶│ write to router.yaml  │                  │
 │                       │──────────────────────▶│                  │
 │                       │                       │                  │
 │ router start          │                       │                  │
 │──────────────────────▶│ start proxy on :8090  │                  │
 │                       │ auto-configure:       │                  │
 │                       │ provider create +     │                  │
 │                       │ inference set         │                  │
 │                       │────────────────────────────────────────▶│
 │  router started       │                       │                  │
 │◀──────────────────────│                       │                  │
```

### Inference Request from a Sandbox

```
Sandbox Code / Agent    OpenShell Gateway    NeMoCUA Model Router    Upstream Provider
 │                           │                      │                     │
 │ inference.local/v1        │                      │                     │
 │ model: "nemocua/planning"  │                      │                     │
 │ X-Model-Id:           │                      │                     │
 │   "nemocua/planning"       │                      │                     │
 │──────────────────────────▶│ rewrite body model   │                     │
 │                           │ pass header through  │                     │
 │                           │─────────────────────▶│ read X-Model-Id │
 │                           │                      │ lookup alias        │
 │                           │                      │ rewrite model       │
 │                           │                      │ inject credentials  │
 │                           │                      │────────────────────▶│
 │                           │                      │◀────────────────────│
 │◀──────────────────────────│◀─────────────────────│                     │
```

### Managed Sandbox Creation

```
User                    CLI                   OpenShell
 │                       │                       │
 │ nemocua sandbox create │                       │
 │ --lightweight         │                       │
 │ --segment             │                       │
 │──────────────────────▶│ validate flags        │
 │                       │ create sandbox        │
 │                       │──────────────────────▶│
 │                       │◀──────────────────────│
 │                       │                       │
 │                       │ if --lightweight:     │
 │                       │ persist metadata      │
 │                       │ skip VM-link prompt   │
 │                       │                       │
 │  sandbox-id: abc123   │                       │
 │◀──────────────────────│                       │
```

### BYOVM Sandbox Creation

```
User                    CLI                 OpenShell        VM
 │                       │                     │              │
 │ sandbox create        │                     │              │
 │ --byovm user@host     │                     │              │
 │──────────────────────▶│ validate flags                      │
 │                       │ deploy service APIs via SSH        │
 │                       │───────────────────────────────────▶│
 │                       │ health check                       │
 │                       │◀───────────────────────────────────│
 │                       │ create agent sandbox              │
 │                       │────────────────────▶│             │
 │                       │◀────────────────────│             │
 │  sandbox-id: def456   │                     │              │
 │◀──────────────────────│                     │              │
```

### Task Execution — Managed Query Flow

```
User / Harness             CLI                    Sandbox                Services VM
  │                          │                       │                       │
  │ sandbox create abc123    │                       │                       │
  │─────────────────────────▶│ provision sandbox     │                       │
  │                          │──────────────────────▶│                       │
  │◀─────────────────────────│ sandbox ready         │                       │
  │                          │                       │                       │
  │ task start abc123        │                       │                       │
  │ --task-id task-1         │ sandbox exec + nohup  │                       │
  │─────────────────────────▶│──────────────────────▶│ connect via config    │
  │◀─────────────────────────│ task ID recorded      │──────────────────────▶│
```

In the current managed NVLumina flow, `sandbox create` provisions only the sandbox. A separate services VM may be created out-of-band, and the sandbox connects to it through the config mounted in the image. `nemocua task start <target> --task-id <id> [--query "..."]` then launches `python3 /app/run_with_harness.py` inside the sandbox with `openshell sandbox exec`, writes logs under `/sandbox/logs/run_with_harness.log`, and stores active task metadata locally.

### Task Control — Managed Query Flow

#### Prevent Concurrent Launches

```
User / Harness             CLI                    Sandbox
  │                          │                       │
  │ task start abc123        │                       │
  │ --task-id task-2         │                       │
  │─────────────────────────▶│ ask harness for       │
  │                          │ active task on target │
  │                          │──────────────────────▶│
  │                          │ active task exists    │
  │                          │◀──────────────────────│
  │◀─────────────────────────│ reject if task exists │
```

The CLI enforces one active managed query task per sandbox. Before a start, it asks the harness for active tasks on that target. If another task is active, the new start is rejected. If the active task ID matches the requested task ID, the command follows the resume path.

#### Stop an Active Task

```
User / Harness             CLI                    Sandbox
  │                          │                       │
  │ task stop abc123         │                       │
  │ --task-id task-1         │                       │
  │─────────────────────────▶│ read task metadata    │
  │                          │──────────────────────▶│
  │                          │ run harness stop      │
  │                          │──────────────────────▶│
  │◀─────────────────────────│ clear active task     │
```

`nemocua task stop <target> --task-id <id>` uses the harness stop command and clears matching local active-task metadata after the harness command succeeds.

### Interactive Log Viewer

```
User                    CLI (TUI)           OpenShell       Log Storage / DB
 │                       │                     │                  │
 │ sandbox log abc123    │                     │                  │
 │──────────────────────▶│ fetch container logs│                  │
 │                       │────────────────────▶│                  │
 │                       │ lookup log_path     │                  │
 │                       │───────────────────────────────────────▶│
 │                       │ tail NDJSON exec log                  │
 │                       │◀───────────────────────────────────────│
 │  container logs +     │                                        │
 │  execution events     │                                        │
 │◀──────────────────────│                                        │
```

## External State

The current managed implementation stores task-related state in local sandbox metadata plus in-sandbox log files:

| Store | Contents | Lifetime |
|---|---|---|
| **Local Sandbox Registry (`~/.nemocua/sandboxes.yaml`)** | Sandbox IDs, state, linked VM metadata, model aliases, `active_task_id`, `active_task_runs_dir`, `last_task_start_at` | Persists across CLI invocations on the same machine |
| **In-Sandbox Log File (`/sandbox/logs/run_with_harness.log`)** | stdout/stderr from the background harness process | Persists until sandbox teardown or manual cleanup |
| **OpenShell Sandbox Runtime** | The live harness process and current sandbox filesystem/config | Exists while the sandbox exists |

Local CLI configuration remains under `~/.nemocua/`:

```text
~/.nemocua/
├── config.yaml          # Credentials, defaults, CLI settings
├── credentials.json     # Plaintext VM SSH, VNC, and service credentials (mode 0600)
├── sandboxes.yaml       # Local sandbox registry (IDs, states, linked VM metadata, model aliases, active task metadata)
├── vms.yaml             # Non-secret VM metadata and Multipass details
└── router.yaml          # Model-router routes and provider config
```

The VM store separates durable metadata from credentials. `vms.yaml` stores VM metadata as a `vms:` sequence, while the `vms` object in `credentials.json` is keyed by `Record.ID`. Loads join each metadata record with its credentials through `Record.ID`, producing the existing in-memory VM record so callers do not handle storage details. Saves stage credentials first, atomically replace the metadata, and then prune credentials for removed VMs; this ordering favors recoverability if a write is interrupted. Legacy secrets found in `vms.yaml` are migrated under the existing registry lock before the metadata file is rewritten without them.

## Technology Stack

| Technology | Purpose |
|---|---|
| **Go** | NeMoCUA CLI implementation language |
| **spf13/cobra** | Command framework |
| **spf13/viper** | Configuration management |
| **charmbracelet/bubbletea** | Interactive TUI |
| **charmbracelet/lipgloss** | TUI styling |
| **golang.org/x/crypto/ssh** | BYOVM SSH connectivity and related tunnel/provisioning flows |
| **net/http** / `httputil` | Model Router HTTP handling |
| **NVIDIA OpenShell** | Sandbox provisioning, lifecycle, and `openshell sandbox exec` for managed task launches and Lite requests |
| **Python (asyncio)** | Task runner implementation inside the sandbox, such as `/app/run_with_harness.py` |
| **FastAPI** | Tool service HTTP APIs |
| **Redis / DB** | Task registry (task records, heartbeats, state tracking) |
| **GitHub Actions** | Cross-platform binary builds and GitHub Release assets |

## Installation and Release

```bash
git clone https://github.com/NVIDIA/NemoCUA.git
cd NemoCUA
go build -o nemocua .
```

GitHub Actions validates the Go code and documentation site. Publishing a CLI release with a supported `v<version>` tag runs four `CGO_ENABLED=0` builds on the repository's native amd64 and arm64 Linux runners, packages Linux and macOS archives, generates SHA-256 checksums, and uploads the assets to that GitHub Release. Service releases whose tags begin with `services-v` do not run the CLI build jobs.

Build and release assumptions:

- Go modules for dependency management
- native-architecture self-hosted runners for amd64 and arm64 release builds
- version metadata injected at build time

## Protocol Reference

`docs/cli-protocol-spec.md` describes a broader task protocol design. It should not be read as the current managed-sandbox implementation in this branch.

See [nemocua-message-schema.png](nemocua-message-schema.png) for the visual reference of inbound messages and outbound events.
