---
title: Diagnostics and Recovery
description: Isolate failures across the gateway, router, sandbox, target, relay, and task store.
---

## Check each boundary

```bash
nemocua version
nemocua gateway status
nemocua router status
nemocua router provider list
nemocua router route list
nemocua sandbox list
nemocua vm list
```

The root `status` and `upgrade` commands are unimplemented. Use the component commands below and the installation procedure for upgrades.

| Symptom | Check | Interpretation and recovery |
| --- | --- | --- |
| Sandbox cannot be reached | `gateway status`, `sandbox status <sandbox>` | Verify the managed gateway and actual sandbox instance before changing local records |
| Router is unreachable | `router probe <sandbox>` | Repairs the owned policy block and verifies host-router reachability; does not test the provider |
| Model gateway/provider call fails | Provider URL, key source, route alias, API compatibility, `router.log` | Check the actual upstream response; router health alone does not validate credentials, quota, model access, or Responses support |
| Port 8090 is occupied | Router status and local listener ownership | Resolve the conflicting listener; the router does not select another port |
| Input checks fail closed | `guardrail status` | Start the configured service or explicitly disable checks if intended; stopping it leaves enforcement enabled |
| Target SSH times out | `vm test <target> --ssh-details` | Verify address, SSH port, machine availability, and network route |
| SSH works but tools fail | `vm services status <target>` and a Lite request | Verify HTTPS controller health, token, CA, and sandbox-to-target connectivity |
| Browser fails to start | Browser executable, dependencies, CDP configuration | Provision a compatible browser and verify the graphical session where required |
| Screenshots or input fail on macOS | Desktop session and OS permissions | Unlock the session and grant Screen Recording/Accessibility to the controller process |
| MCP tools are missing | `mcp list`, `mcp check <name>`, `mcp check <name> --sandbox <sandbox>` | Validate host and sandbox execution paths separately, then sync the sandbox |
| Another task blocks start | `task status` and `task list` | Resume or stop the reserving task; paused/interrupted tasks retain the reservation |

## Empty agent logs

```bash
nemocua task status cua-1 --task-id report-1
nemocua task events cua-1 --task-id report-1 --limit 100
nemocua task logs cua-1 --task-id report-1 --limit 100
nemocua task result cua-1 --task-id report-1
```

Task history is stored in SQLite inside the sandbox. `agent.log` captures stdout/stderr and can be empty during successful execution. Task log views read persisted records rather than streaming model tokens. Confirm the sandbox instance, task ID, and event scope; a replacement sandbox does not inherit the previous instance's history.

If status exists but output appears absent, inspect full events and saved results. If startup produced no task record, inspect sandbox process diagnostics, router configuration, and link preflight. An empty compact viewer is not evidence that the model received no requests.

## Relay and transfer recovery

```bash
nemocua mcp relay cua-1
nemocua transfer list cua-1 --task-id report-1
nemocua transfer status cua-1 --transfer-id <transfer-id>
```

A native linked sandbox needs a managed worker for host MCP and artifact transfers. On macOS, inspect relay logs under `~/.nemocua/relay/`; on Linux, inspect the worker's systemd user service and journal. Confirm the sandbox instance and target binding before restarting or synchronizing.

`sandbox mcp sync` restarts the selected relay and can interrupt in-flight work. For transfer failures, inspect the recorded phase and destination. Resume a receiving upload only with its original ID and arguments. Do not automatically replay a transfer whose final publication is uncertain. A local target registration does not supply SSH/SFTP transport.

## Credential recovery

```bash
nemocua credentials doctor
nemocua credentials inspect
nemocua credentials generations
```

Run these on Linux when saved credentials cannot be resolved. Unlock the selected backend using its operating-system controls or restore the required systemd credential configuration. Do not substitute a plaintext file for an unavailable protected store. See [Credentials](/docs/docs/credentials) for migration, recovery generations, and retirement.

## Confirm runtime termination

The TUI can mark an operator run canceled, failed, or timed out before its best-effort backend stop finishes. Verify `task status` after using those controls. The TUI kill path also attempts task deletion, which native and Codex do not support; do not infer that persisted history was removed.

Use `task stop` and verify the result before launching a different task. Keep persisted state available during diagnosis. Destroying a sandbox removes its task database and artifacts; gateway destruction affects all sandboxes hosted by that gateway.
