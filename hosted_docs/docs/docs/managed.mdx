---
title: Agent sandboxes
description: Select a runtime, manage its sandbox, link a target, and provide task inputs.
---

An agent sandbox runs on the operator machine under OpenShell. It holds the agent runtime, configuration, task state, and uploaded inputs. A linked target machine runs the computer, browser, and terminal controllers. Creating a sandbox does not create or register a target machine.

## Choose a runtime

| Capability | Native | Codex | Lite |
| --- | --- | --- | --- |
| Creation | `sandbox create` | `sandbox create --codex` | `sandbox create --lite` |
| Reasoning | Autonomous planner and executors | Autonomous Codex agent | Your local coding agent |
| Model routes | `nemocua/planning`, `nemocua/general` | `nemocua/general`, Responses API | No model required for direct requests |
| Persisted autonomous tasks | Start, resume, pause, stop, inspect, inject, respond | Start, resume, pause, stop, inspect, inject, respond | Unsupported |
| Direct controller requests | Unsupported through `task send` | Unsupported through `task send` | Sessions, screenshots, requests |
| Screen parser | Optional | Unsupported | Optional screenshot parsing |
| `sandbox tools` | Unsupported | Agent tool catalog | Controller route catalog |
| Sandbox skill upload | Supported | Supported | Unsupported |
| Managed MCP relay and `transfer_artifact` | Supported | Unsupported | Unsupported |

One active autonomous task is allowed per sandbox; paused, interrupted, and awaiting-feedback tasks also block a different task. Each registered target can be linked to one sandbox.

## Start the gateway

```bash
nemocua gateway start
nemocua gateway status
nemocua gateway info
```

NeMoCUA manages one OpenShell gateway service with a fixed identity and OpenShell 0.1.4 binaries. `gateway select` selects that managed gateway; it does not attach an arbitrary external gateway. The inference router has an independent lifecycle.

## Create and link

Configure [inference](/docs/docs/inference) for autonomous tasks and register a [target machine](/docs/docs/vm-byovm), then create and link the selected runtime:

```bash
nemocua sandbox create --name cua-1
nemocua sandbox link cua-1 desktop-1
nemocua sandbox info cua-1
nemocua sandbox status cua-1
```

Names accept lowercase letters, digits, and hyphens, with a maximum length of 19 characters. Omit `--name` to generate a name. Linking configures HTTPS controller endpoints, authentication, CA trust, and sandbox network policy. It preserves parser settings.

```mermaid
flowchart LR
    CLI[Operator CLI] --> Sandbox[Agent sandbox]
    Sandbox --> Router[Host model router]
    Sandbox --> Services[Linked target controllers]
    Services --> Desktop[Desktop, browser, terminal]
```

### Images

| Option | Behavior |
| --- | --- |
| Default native and Lite image | `ghcr.io/nvidia/nemocua:latest` |
| Default Codex image | `ghcr.io/nvidia/nemocua:v0.1.0-dev-codex-v1` |
| `--base-tag` | Select a native or Lite base tag |
| `--agent-image` | Select a repository, tag, or digest compatible with the chosen runtime |
| `--pull-policy always\|missing\|never` | Defaults to `always` for `latest`, `missing` for versioned images |
| `--skip-image-verification` | Explicitly bypass native image signature verification for this creation |

Authenticate to GHCR before pulling private images; see [Artifact access](/docs/quickstart/access#image-registry). Native and Lite creation verify the image with Cosign and build from its verified manifest digest. Install Cosign before creation. Cached images are verified too: `--pull-policy never` does not itself bypass access to signatures. Codex images are outside the native signing-key check. Changing a runtime or image requires a replacement sandbox. If `--agent-image` already includes a tag or digest, omit `--base-tag`.

If `--agent-image` specifies an image repository without a tag or digest, `--base-tag` supplies the tag. For example, `--agent-image registry.example/team/agent --base-tag v1.2.3` selects `registry.example/team/agent:v1.2.3`.

### Codex

```bash
nemocua sandbox create --name codex-1 --codex
nemocua sandbox link codex-1 desktop-1
```

Configure `nemocua/general` with a vision-capable model and a provider that supports the Responses API. A Chat Completions-only endpoint is insufficient. Codex rejects `--base-tag`, `--lite`, parser flags, and explicit `task start --approve-tools` flags, including `--approve-tools=false`. Its tools run without operator approval prompts within sandbox policy restrictions.

### Lite

Lite allows local coding agents to inspect and control a linked target machine through computer, browser, and terminal requests. The local coding agent interprets observations, chooses each action, and manages the task context. Lite executes those requests inside the sandbox and records session history.

```bash
nemocua sandbox create --name lite-1 --lite
nemocua sandbox link lite-1 desktop-1
nemocua task session start lite-1
nemocua sandbox tools lite-1
nemocua task view lite-1
```

Lite uses the native image and supports `--base-tag`, `--agent-image`, and optional parsing. `sandbox edit --lite` cannot convert an existing sandbox. See [Lite sessions](/docs/cua-task-management#lite-sessions) for request validation and session control.

### Screen parser

To add element bounding boxes to screenshot observations, configure a [screen parser](/docs/docs/inference#screen-parser). Native and Lite sandboxes support `--parser` at creation and `sandbox edit --parser` or `--no-parser`. These flags change only parser enablement; they do not deploy a parser or configure its provider.

## Upload inputs and skills

```bash
nemocua sandbox upload cua-1 ./report.pdf /app/workspace/report.pdf
nemocua sandbox upload cua-1 ./inputs /app/workspace
nemocua sandbox skill upload cua-1 ./research-skill
```

A directory upload appends the source basename to the destination parent: the second command creates `/app/workspace/inputs`. Uploads reject an existing destination and do not merge directories. `.gitignore` exclusions apply unless `--no-git-ignore` is set. Symbolic links, hard links, and special files are rejected. Native uploads with an explicit absolute destination register input grants bound to the sandbox instance for subsequent artifact transfer.

A skill directory must contain `SKILL.md` with a name and description. Native skills may specify planning or execution kind and compatible profiles. Codex skills are installed under `/app/.codex-home/skills/<name>`. Start a separate task to load uploaded skills. This differs from installing the local [NeMoCUA CLI skill](/docs/docs/agent-skills).

## Artifact transfers

| Operation | Interface | Destination |
| --- | --- | --- |
| Host input to sandbox | `sandbox upload` | Selected sandbox path |
| Native task artifact to target | Agent `transfer_artifact`, upload direction | Target SSH home under `.nemocua-transfers/<scope>` |
| Target artifact to native task | Agent `transfer_artifact`, download direction | Task workspace |
| Inspect transfer records | `transfer list`, `transfer status` | Host metadata, no file movement |

The host relay transfers files over the registered target's SSH/SFTP connection. It does not expose target SSH credentials to the agent and does not require an MCP server registration. A target registered with `vm add local` has no SSH transfer transport merely because its controllers run locally.

Uploads may read the task workspace or registered sandbox inputs. Transfers allow regular files and directories, reject symbolic links and special files, and enforce 1 GiB and 10,000-entry limits with SHA-256 verification. Existing destinations require explicit overwrite approval, even when ordinary tool approvals are automatic. Directory replacement replaces the destination rather than merging it; a backup is retained.

Inspect interrupted transfers before retrying. A receiving upload can resume with the same transfer ID and arguments. An uncertain publication result must be inspected rather than replayed automatically; download staging may also require inspection.

```bash
nemocua transfer list cua-1
nemocua transfer status cua-1 --transfer-id <transfer-id>
```

## Inspect and clean up

```bash
nemocua sandbox list
nemocua sandbox info cua-1
nemocua sandbox log cua-1
nemocua sandbox unlink cua-1
nemocua sandbox destroy cua-1
```

`unlink` removes the target endpoints from sandbox policy, clears the link and associated relay state, and restores the default controller host. It leaves the sandbox intact. `sandbox destroy` removes the sandbox, including its task state and uploaded files. Export required artifacts first.

`gateway stop` stops the managed service. `gateway destroy --yes` deletes every sandbox hosted by that gateway across workspaces, clears the local sandbox registry, and removes gateway state. It retains the versioned binary cache.

See [Tasks](/docs/cua-task-management) for execution and [CLI Reference](/docs/docs/cli-reference) for every command and flag.
