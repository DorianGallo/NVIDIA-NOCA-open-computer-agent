---
title: Artifact Transfers
description: Move native-task files between sandbox and target through the host relay.
---

Native agents use `transfer_artifact` to move files/folders between their sandbox and the linked target. The host relay performs SSH/SFTP operations with host-owned credentials. The agent does not receive the target SSH password, and transfer does not require an MCP server registration.

This integration is available for autonomous native sandboxes. Codex and Lite do not use the managed transfer tool. A `vm add local` registration provisions controllers without establishing SSH/SFTP transport, so local registration alone does not enable this path.

## Prerequisites

- A native sandbox linked to the intended registered remote target.
- Working target SSH/SFTP credentials and verified SSH host trust on the operator host.
- The sandbox's managed native host relay and synchronized configuration.
- An input in the task workspace or a registered sandbox input grant for upload.

Inspect the sandbox link, target connectivity, and [MCP/host relay](/docs/docs/mcp#host-relay) before beginning. Controller HTTPS trust and SSH host-key trust are separate.

## Provide an input

For example, upload an existing host file to an explicit absolute sandbox destination:

```bash
nemocua sandbox upload docs-native ./report.pdf /app/workspace/report.pdf
```

This rejects an existing destination. For directories, the destination is a parent and the source basename is appended. An explicit native absolute upload registers input access bound to that sandbox instance. See [Sandbox inputs](/docs/docs/managed#upload-inputs-and-skills).

In the native task, request transfer of that input to the linked target using `transfer_artifact`. Target uploads are confined to the SSH account's task-scoped `.nemocua-transfers` directory. Downloads read from that scoped target area into the task workspace. An arbitrary target path is not implicitly authorized.

## Inspect progress and results

```bash
nemocua transfer list docs-native
nemocua transfer list docs-native --task-id '<task-id>'
nemocua transfer status docs-native --transfer-id '<transfer-id>'
```

Use identifiers returned by the actual task/transfer. The transfer commands inspect host records; they do not themselves move files. Inspect final publication state, returned artifact location, and verification results before reporting success. Task events/results provide the agent-side history.

Transfers validate paths, permit regular files/directories, reject symbolic links and special files, and enforce 1 GiB/10,000-entry limits with SHA-256 checks. Upload chunks are bounded. Target checks rely on trusted SSH/SFTP account metadata and do not provide identical no-follow guarantees to sandbox local file opens.

## Replacement and interruption

An existing destination requires explicit overwrite approval, even when ordinary tools are automatically approved. Directory replacement replaces the destination rather than merging it; the publication flow retains a backup.

Inspect interrupted or uncertain transfers before retrying. A receiving upload may resume with the original ID and arguments. A lost response after dispatch does not establish that publication failed; do not automatically repeat an uncertain publication. Download staging may also require inspection.

Retain required task artifacts and target files before sandbox/target removal. Transfer records are metadata, not another copy of file contents. See [Diagnostics](/docs/docs/diagnostics#relay-and-transfer-recovery).
