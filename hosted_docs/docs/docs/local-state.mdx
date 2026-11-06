---
title: Local State
description: Locate host, sandbox, and target state and understand cleanup scope.
---

NeMoCUA state is distributed across the operator host, agent sandbox, and target machine. The host registry tracks resources; the sandbox owns task history and artifacts; the target owns the desktop applications and files being controlled.

## Operator host

Paths below are relative to `~/.nemocua`, unless an alternate host state root is configured.

| Path | Contents |
| --- | --- |
| `config.yaml` | Host CLI defaults and controller-package settings |
| `sandboxes.yaml` | Sandbox identities, gateway bindings, target links, runtime flags, and active-task pointers |
| `vms.yaml` | Registered target metadata, controller version, desktop connection information |
| `credentials.json` | VM credential records or protected-store references, depending on platform and migration state |
| `known_hosts` | Trusted SSH host keys |
| `service-tls/` | Public target-controller CA trust material |
| `installation-id` | Local ownership identity for managed sandboxes |
| `router.yaml`, `router.pid`, `router.log` | Inference configuration, process tracking, and diagnostics |
| `guardrails/` | Safety-model configuration, policy, Docker build context, and credential-source metadata |
| `mcp/servers.yaml` | Host MCP registrations |
| `mcp/relay-control/` | Host relay authorization and transfer records |
| `relay/` | Managed relay worker state and macOS worker logs |
| `cache/services/` | Signed controller archives and matching manifests |
| `cache/sandbox-packages/` | Extracted sandbox build inputs |
| `openshell/v0.1.4/` | Versioned OpenShell binaries and supervisor assets |
| `openshell/gateway/` | Managed gateway manifest, database, TLS/JWT material, logs, and service state |
| `openshell/.mutation.lock` | Serialization for owned gateway/policy mutations |
| `operations/` | Durable recovery records for host operations |

The gateway manifest identifies the owned service and canonical database. A conflicting registry or gateway identity is drift, not an invitation to attach an arbitrary process. Avoid editing live registry identity fields manually.

Linux credentials use the selected protected backend and references. Non-Linux or unmigrated application files may contain plaintext under owner-only permissions. Guardrails stores stdin keys through the protected store on Linux and a private file where file-backed persistence applies. See [Credentials](/docs/docs/credentials) before copying or migrating state.

Relay diagnostics are platform-specific: macOS workers write under `relay/`; Linux workers use their systemd user service journal.

## Agent sandbox

| Location | Purpose |
| --- | --- |
| `/app/config/config.toml` | Runtime configuration |
| `/app/.nemocua_runs` | Packaged native task state, SQLite events, and task artifacts |
| Recorded `active_task_runs_dir` | Task-store location used by the host for that sandbox/runtime |
| `/sandbox/.nemocua/mcp/servers.yaml` | Synchronized MCP discovery configuration |
| `/sandbox/.nemocua/mcp/relay/socket` | Protected relay endpoint |
| Uploaded destination paths | Input files and directories |
| `/app/.codex-home/skills/` | Uploaded Codex skills |

Lite keeps session/request history separately from autonomous task records. Task log commands read persisted history; a process `agent.log` is only stdout/stderr and may be empty. Active-task metadata in the host registry is a pointer, not a backup of the task database.

## Target machine

Target controllers retain their platform-specific installation, TLS/authentication material, logs, browser sessions, terminal operations, and application files. Artifact uploads use the SSH account's home under `.nemocua-transfers/<scope>`. Desktop files created during tasks remain on the target unless explicitly removed.

Local Multipass targets use regenerated credentials per clone. Their noVNC URLs point at localhost tunnel ports. A target registration does not copy its desktop data to the host registry.

## Cleanup boundaries

| Operation | Removes | Retains |
| --- | --- | --- |
| `task stop` | Active reservation after confirmed stop | Persisted task history and artifacts |
| Lite session termination | Running-session state | Recorded session/request history |
| `sandbox unlink` | Target link, controller policy/configuration, associated relay binding | Sandbox and target data |
| `sandbox destroy` | Sandbox instance and its filesystem | Target machine and its files |
| `vm remove` | Registration, associated links, local CA/credential cleanup | Target machine and its files |
| `vm destroy` | Managed Multipass instance and registration | Unrelated targets |
| `gateway destroy --yes` | All hosted sandboxes, local sandbox registry, managed gateway state | Versioned binary cache and independently registered targets |

Backend failures may leave queued cleanup or recovery records. Inspect command errors and [diagnostics](/docs/docs/diagnostics) before deleting state manually. Gateway and sandbox destruction are not log-retention operations; export required results first.
