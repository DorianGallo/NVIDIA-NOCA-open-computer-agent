# NeMoCUA Managed Harness Task Execution

> Date: 2026-04-23 | Status: Current implementation in this branch

This document describes the task-execution path implemented by the `nemocua task` command group today.

![Architecture Diagram](architecture.png)

---

## Table of Contents

- [1. Overview](#1-overview)
- [2. Implemented Commands](#2-implemented-commands)
- [3. Transport](#3-transport)
- [4. Task Launch](#4-task-launch)
- [5. Task Control and Concurrency](#5-task-control-and-concurrency)
- [6. State and Logs](#6-state-and-logs)
- [7. Not Implemented](#7-not-implemented)

---

## 1. Overview

### 1.1 Scope

This document defines the current behavior of:

- `nemocua sandbox create [--codex] [--lightweight] [--segment] [--base-tag <tag>] [--pull-policy always|missing|never]`, including direct Docker pull and refresh behavior for the selected sandbox base image
- `nemocua task start <target> --task-id <id> [--query "..."]`
- `nemocua task view <target>` and direct `nemocua task send <target> --service ... --method ... --path ...` Lite requests
- `nemocua task list|status|result|events|logs|pause|stop|inject|respond|destroy`
- `nemocua task feedback list|show`
- `nemocua task plan list|show`
- the local preflight that requires a sandbox-to-VM link for task starts
- task metadata written to `~/.nemocua/sandboxes.yaml`
- the in-sandbox harness and Codex log paths used by managed task launches

This document does not define:

- any stdin-driven JSON task protocol
- any bridge process or control socket
- direct in-container use of `run_lite.py`; callers should use the `nemocua task session` and lightweight request commands instead

### 1.2 Terminology

| Term | Definition |
|---|---|
| **CLI** | The `nemocua` binary. In the implemented managed task flow, it launches and controls persisted harness tasks inside a sandbox through `openshell sandbox exec`. |
| **Managed sandbox** | An OpenShell-managed sandbox tracked in `~/.nemocua/sandboxes.yaml`. |

## OpenShell gateway contract

The public gateway surface is fixed to `start`, `status`, `info`, `select`, `stop`, and `destroy`. NeMoCUA accepts exactly OpenShell `v0.0.106`.

`gateway start` creates or restarts the one gateway recorded in the managed manifest. With no manifest it creates an isolated `nemocua-<suffix>` user service with full mTLS, required client authentication, file-backed Ed25519 gateway JWT keys, `ttl_secs = 0` for the local single-user deployment, a pinned supervisor image, and the Docker daemon's absolute Unix endpoint in the service environment. The service binds all host interfaces for Docker sandbox callbacks through `host.openshell.internal`, but the CLI registration remains at loopback HTTPS and unauthenticated clients are disabled. No separate workspace is created.

For a new gateway, `start` computes all deterministic artifact contents and hashes before atomically creating a `provisioning` manifest without replacement. It then creates or verifies each planned artifact. Rerunning `start` after interruption recreates missing artifacts, accepts exact hash matches, and refuses renderer or on-disk drift without overwriting it.

The managed launchd/systemd identity is derived from the canonical gateway-state path and is stable across registration names. Before a lifecycle mutation, NeMoCUA reconciles the exact service with its PID, executable, UID, configuration, port, and SQLite database users. Unknown database holders cause a non-mutating failure. `stop` persists `stopped` only after the job, process, listener, and database handle are gone; it does not automatically escalate to SIGKILL. Verified schema-1 NeMoCUA services are migrated to the deterministic identity while retaining their database and sandbox state. Status and info diagnose schema-1 or service drift without migrating it.

Gateway ownership is always `owned`; other manifest values are invalid. `select` accepts only the exact managed name. Status, info, stop, and sandbox operations use the manifest binding instead of an arbitrary active OpenShell registration. `destroy` requires confirmation, inventories and deletes every sandbox individually across all workspaces, clears the local registry, and then removes the exact service, registration, and gateway state while retaining the pinned binary cache.

Task commands, managed log reads, router probes, router-to-OpenShell settings/provider/inference mutations, and VM unlink cleanup also carry the exact manifest gateway and endpoint. Sandbox-specific calls additionally carry the record's workspace, defaulting to `default`. Legacy records with neither gateway field use the manifest without migration; one-sided or mismatched bindings fail before runtime resolution. Router startup is not coupled to gateway availability: a missing or invalid managed manifest skips OpenShell configuration and emits `warning: OpenShell configuration skipped: <reason>`.

OpenShell release archives and their separate official checksum manifests use fixed `v0.0.106` URLs. Exact external binaries are linked into the NeMoCUA cache after a version probe; their targets are never overwritten or removed.
| **Linked VM** | A VM record associated with a sandbox through `nemocua sandbox link <sandbox> <vm>`. Its IP is written into `/app/config/config.toml` inside the sandbox as `[tool_servers].base_host`. |
| **Harness task** | A persisted task managed by `/app/run_with_harness.py` inside the sandbox. |
| **Active task ID** | The task identifier stored as `active_task_id` in `~/.nemocua/sandboxes.yaml`. |

### 1.3 Design Summary

| Property | Current behavior |
|---|---|
| Launch mechanism | `openshell sandbox exec -n <sandbox> --no-tty --timeout 5 -- sh -lc "<nohup command>"` |
| In-sandbox entrypoint | `/app/run_with_harness.py` |
| Input protocol | CLI flags only |
| Output protocol | Human-readable stdout for command status; JSON payloads are pretty-printed for read commands |
| Task tracking | Local sandbox metadata (`active_task_id`, `active_task_runs_dir`, `last_task_start_at`) plus harness state under the internal runs directory |
| Concurrency model | One active harness task per sandbox target |
| Stop mechanism | `nemocua task stop <target> --task-id <id>` delegates to the harness stop command |
| VM requirement | `task start` requires the sandbox to be linked to a VM first |

### 1.4 Sandbox Base Image

`nemocua sandbox create` pulls `ghcr.io/nvidia/nemocua:latest` directly through Docker before it invokes OpenShell. The CLI does not fetch a registry token, run `docker login`, or create a temporary `DOCKER_CONFIG`; private-image access is resolved by Docker's normal credential configuration. Run `docker login ghcr.io` separately when the current Docker environment is not already authorized.

`sandbox create --base-tag <tag>` selects `ghcr.io/nvidia/nemocua:<tag>`. `--codex` selects `ghcr.io/nvidia/nemocua:codex-v1` and cannot be combined with `--base-tag`.

When `--pull-policy` is omitted, an untagged image or `:latest` is always refreshed, while a versioned tag or digest is pulled only if absent locally. Explicit `always` forces a pull, `missing` reuses a local hit and pulls on a miss, and `never` requires a local hit. Pulled layers remain in the local Docker cache. A rollback selects a previously validated version with `--base-tag <tag>` and creates a replacement sandbox; changing defaults does not mutate existing sandboxes. If `AWS_ENV=1`, pulling is skipped and sandbox creation uses the already-present local image `nemocua/agent:latest`. Unset, `0`, and other AWS values retain the GHCR behavior.

The same AWS switch applies to VM service-package resolution. With `AWS_ENV=1`, an exact service version must be supplied through `--service-tag` or `nemocua_services_version`, and `NEMOCUA_SERVICE_PACKAGE_S3_BASE_URI` must contain the private `s3://` base URI. On a cache miss, the CLI invokes `aws s3 cp --only-show-errors` for `<base-uri>/nemocua-services-<platform>-v<version>.<extension>`. This path uses the AWS credential chain exposed to the AWS CLI, normally the EC2 instance profile, and does not contact GitHub.

### 1.5 VM Service Packages

VM packages are downloaded from `NVIDIA/NemoCUA` GitHub Releases. Tags are `services-v<version>` and assets are `nemocua-services-<platform>-v<version>.<extension>`. An unset or `latest` version selects the newest published release, including prereleases, that contains the requested platform asset. An explicit version uses the matching tag directly, and a valid explicit-version cache hit skips GitHub. Requests are anonymous for public resources. A `401`, `403`, or `404` from GitHub triggers one retry using `GH_TOKEN`, `GITHUB_TOKEN`, or the active GitHub CLI credential, enabling pre-publication access without NeMoCUA-specific credential configuration. Authenticated asset downloads use the release asset API with `Accept: application/octet-stream`. The downloader verifies the advertised `sha256:` digest when one is present before validating the archive and its transport manifest.

---

## 2. Implemented Commands

### 2.1 Start or Resume

```bash
nemocua task start <target> --task-id <id> [--query "..."]
```

Behavior:

1. Resolves the fixed OpenShell `v0.0.106` runtime bound to the managed gateway manifest and the sandbox workspace.
2. Verifies the target sandbox is linked to a VM.
3. Rejects conflicting active tasks reported by the harness.
4. Launches `/app/run_with_harness.py start --task-id <id> [--query ...]` in the sandbox.
5. Waits briefly until the task is visible in harness status.
6. Stores `active_task_id`, `active_task_runs_dir`, and `last_task_start_at` in `~/.nemocua/sandboxes.yaml`.
7. Prints a human-readable success line.

Use `--query` for a brand-new task. Omit `--query` when resuming an existing task with the same task ID.

### 2.2 Read Commands

```bash
nemocua task list <target>
nemocua task status <target> --task-id <id>
nemocua task result <target> --task-id <id>
nemocua task events <target> --task-id <id> [--limit N]
nemocua task logs <target> --task-id <id> [--limit N]
nemocua task feedback list <target> --task-id <id>
nemocua task feedback show <target> --task-id <id> --request-id <id>
nemocua task plan list <target> --task-id <id>
nemocua task plan show <target> --task-id <id> (--latest | --version <v>)
```

These commands invoke `/app/run_with_harness.py` inside the sandbox and pretty-print the harness JSON response, except `task logs`, which reads raw log files. For Codex sandboxes, `task logs` adds the latest Codex stdout/stderr files referenced by the task manifest.

### 2.3 Control Commands

```bash
nemocua task pause <target> --task-id <id>
nemocua task stop <target> --task-id <id>
nemocua task inject <target> --task-id <id> --message "..."
nemocua task respond <target> --task-id <id> --request-id <id> --message "..."
nemocua task destroy <target> --task-id <id>
```

`pause`, `inject`, and `respond` delegate to the harness and print a short confirmation or updated state. `stop` and `destroy` clear matching local active-task metadata after the harness command succeeds.

### 2.4 Sandbox Runtime

```bash
nemocua sandbox create --codex
```

Behavior:

1. `create --codex` creates the OpenShell sandbox from `ghcr.io/nvidia/nemocua:codex-v1`, installs the embedded Codex config, configures Codex to use the `nemocua/general` model alias for inference, and saves `agent_runtime: codex` in `~/.nemocua/sandboxes.yaml`.
2. VM link/unlink is independent and changes the `[tool_servers]` VM connection settings—host, the required Computer HTTP / Browser HTTPS / Terminal HTTPS schemes, CA path, and service authentication—and the OpenShell network policy for the linked VM service endpoints and allow rules.

### 2.5 Lightweight Entry Points

```bash
nemocua task session start <target> [--session-id <id>] [--force]
nemocua task view <target> [--segment]
nemocua task send <target> --service <computer|browser|terminal> --method <HTTP_METHOD> --path <service-path> [--json '<body>'] [--param key=value]... [--segment]
nemocua task session terminate <target> [--status success|failed|interrupted] [--cleanup-policy preserve|reset|destroy]
```

These are the lightweight task entrypoints. They require a local sandbox record with `lightweight: true`, then execute the matching `python3 /app/run_lite.py` subcommand inside the managed sandbox with `openshell sandbox exec`.

`task session start` invokes `python3 /app/run_lite.py start` inside the sandbox. When `--session-id` is omitted, Lite mode generates the session id. If a Lite session is already running, nvlumina rejects the start unless `--force` is supplied. `--force` forwards to `run_lite.py start --force`, which finalizes the previous running session as `interrupted` with preserved cleanup before starting the replacement session. The command returns the raw Lite start JSON payload as pretty-printed JSON.

`task session terminate` invokes `python3 /app/run_lite.py terminate --status <status> --cleanup-policy <policy>` inside the sandbox. The CLI defaults to `--status success` and `--cleanup-policy preserve`, then returns the raw Lite termination JSON payload as pretty-printed JSON.

`--segment` currently has no runtime effect on `task view` or `task send`. It does not change the service path, modify the JSON payload, add headers, set environment variables, or pass an extra `run_lite.py` flag. Current direct requests return the raw Lite service response; the command flag is reserved for future parsed-screen enrichment.

`task view` is a convenience wrapper for a fixed screenshot request:

```bash
# CLI call
nemocua task view sbx_lite --segment

# run_lite.py argv
python3 /app/run_lite.py request --service computer --method GET --path /screenshot/

# OpenShell exec argv
openshell sandbox exec -n sbx_lite --no-tty --timeout 30 -- python3 /app/run_lite.py request --service computer --method GET --path /screenshot/
```

`task send` forwards the direct service request fields supplied by the caller. The CLI validates `--service`, `--method`, `--path`, JSON syntax, and repeated `--param key=value` flags before invoking OpenShell:

```bash
# CLI call
nemocua task send sbx_lite --service browser --method POST --path /navigation/go_to_url --json '{"session_id":"browser-1","url":"https://example.com"}' --param wait=true --segment

# run_lite.py argv
python3 /app/run_lite.py request --service browser --method POST --path /navigation/go_to_url --json '{"session_id":"browser-1","url":"https://example.com"}' --param wait=true

# OpenShell exec argv
openshell sandbox exec -n sbx_lite --no-tty --timeout 30 -- python3 /app/run_lite.py request --service browser --method POST --path /navigation/go_to_url --json '{"session_id":"browser-1","url":"https://example.com"}' --param wait=true
```

---

## 3. Transport

### 3.1 User to CLI

| Channel | Direction | Format | Description |
|---|---|---|---|
| `argv` | User -> CLI | shell arguments | Command, sandbox target, task ID, and flags |
| `stdin` | User -> CLI | not used | No stdin task protocol is implemented |
| `stdout` | CLI -> User | plain text or pretty JSON | Status lines and harness read payloads |
| `stderr` | CLI -> User | plain text | Errors and diagnostics |
| `exit code` | CLI -> User | integer | Success/failure of the command |

### 3.2 CLI to Sandbox

| Channel | Direction | Format | Description |
|---|---|---|---|
| `openshell sandbox exec` argv | CLI -> OpenShell | shell arguments | Executes the harness entrypoint inside the sandbox |
| sandbox stdout | Sandbox -> CLI | plain text / JSON | Harness responses |
| sandbox stderr | Sandbox -> CLI | plain text | Diagnostics from the in-sandbox process |
| process exit code | Sandbox/OpenShell -> CLI | integer | Indicates command success/failure |

### 3.3 Harness Command Shape

The CLI invokes the harness entrypoint with an internal runs directory:

```sh
python3 /app/run_with_harness.py --runs-dir /app/.nemocua_runs <command> ...
```

The `--runs-dir` value is an internal CLI implementation detail and is not exposed as a public NeMoCUA flag.

---

## 4. Task Launch

### 4.1 Sequence

```
User / Harness             CLI                        Sandbox              Services VM
  |                          |                           |                     |
  | task start sbx --task-id |                           |                     |
  | --query "..."            | ensure linked_vm exists   |                     |
  |------------------------->|                           |                     |
  |                          | list active harness tasks |                     |
  |                          |-------------------------->|                     |
  |                          | launch run_with_harness.py|                     |
  |                          |-------------------------->| connect via config  |
  |                          | wait for visible status   |                     |
  |<-------------------------| store active_task_id      |                     |
```

### 4.2 Success Output

On success, the CLI prints:

```text
Started harness task <task-id> in sandbox <target>
```

### 4.3 Failure Cases

The launch fails if any of the following is true:

- the sandbox record does not exist locally
- no VM is linked to the sandbox
- the harness reports a conflicting active task
- `openshell sandbox exec` fails
- the task does not become visible in harness status before timeout
- writing updated sandbox metadata fails

When the sandbox is not linked, the error message instructs the user to run:

```text
nemocua sandbox link <sandbox> <vm>
```

---

## 5. Task Control and Concurrency

### 5.1 Single Active Task Per Target

The implemented concurrency rule is:

- one active harness task per sandbox target
- no CLI-side queueing
- no multi-agent task-control protocol at the CLI boundary

Before a start, the CLI asks the harness for active tasks on that target. If another task is already active, the new start is rejected. If the active task ID matches the requested task ID, the command is treated as a resume path.

### 5.2 Stop and Destroy

`nemocua task stop` and `nemocua task destroy` invoke the matching harness command. If the stopped or destroyed task matches `active_task_id`, the CLI clears `active_task_id` and `active_task_runs_dir` from local sandbox metadata.

---

## 6. State and Logs

### 6.1 Local Sandbox Registry

The managed task path stores local metadata in:

```text
~/.nemocua/sandboxes.yaml
```

Relevant sandbox fields include:

| Field | Meaning |
|---|---|
| `id` | Sandbox name |
| `state` | Last known sandbox state |
| `linked_vm` | Linked VM ID |
| `linked_vm_host` | Linked VM IP address |
| `agent_runtime` | Optional sandbox runtime marker; `codex` means task logs include Codex stdout/stderr manifest refs |
| `parser_enabled` | Whether the sandbox agent config should run screenshot parser |
| `lightweight` | Whether the sandbox is persisted in Lite/lightweight mode |
| `segment` | Whether the Lite sandbox records the parsed-screen response preference; requires `lightweight` |
| `active_task_id` | Currently tracked harness task ID |
| `active_task_runs_dir` | Internal harness runs directory for the active task |
| `last_task_start_at` | Last time the CLI started or resumed a task |
| `last_refresh_at` | Last local refresh/update time |

Sandbox list, status, and info output derive an `interface` value from this metadata: `lite` when `lightweight` is true and `regular` otherwise. The same `interface` field is included in their JSON sandbox records and displayed in the full and simple TUI sandbox views. The internal lifecycle `mode` is not used for this distinction.

### 6.2 In-Sandbox Logs

Managed harness launches write stdout/stderr to:

```text
/sandbox/logs/run_with_harness.log
```

The interactive `nemocua sandbox log <target>` viewer and `nemocua task logs <target> --task-id <id> [--limit N]` read this harness log when loading managed sandbox execution output. `nemocua sandbox log <target> --tail N` prints the most recent N container log lines without starting the interactive viewer, which lets the main TUI ingest them into its contextual Logs tab. For Codex sandboxes, these commands also read the active task manifest and append the latest Codex stdout/stderr log paths when present.

### 6.3 VM Link State

VM linking is local-registry-backed and config-backed:

- local metadata is stored in `~/.nemocua/sandboxes.yaml`
- sandbox config is rewritten at `/app/config/config.toml`
- `[tool_servers].base_host` points at either:
  - `services-vm` when unlinked
  - the linked VM IP when linked

If the config rewrite fails during link or unlink, the CLI rolls back the local registry change instead of leaving partial local state behind.

---

## 7. Not Implemented

The following surfaces exist but are not implemented as working behavior in this branch:

- stdin-driven JSON task messages such as `start_task`
- NDJSON bridge events such as `session_init`, `task_started`, `feedback_request`
- a bridge process launched via `CreateSshSession`
- cross-invocation task control through a Unix domain control socket

If those features are implemented later, this document should be revised again rather than treated as a forward-looking protocol promise.
