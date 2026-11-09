---
title: MCP
description: Register tools, choose their execution location, authenticate, and synchronize native sandboxes.
---

MCP extends the native agent with tools from registered servers. NeMoCUA supports stdio, Streamable HTTP, and SSE transports. Servers can execute in the sandbox or on the operator machine through the host relay. The managed relay is available for autonomous native sandboxes; Codex and Lite do not use this integration.

## Register a server

```bash
nemocua mcp add research --url https://mcp.example.com/mcp \
  --summary "Search and retrieve research documents"
nemocua mcp add workspace --command <executable> \
  --summary "Read the approved workspace" --execution-host host -- <server-argument>
nemocua mcp list
```

Choose either `--url` or `--command`. An SSE URL ends in `/sse`. Pass stdio arguments after `--`; `--cwd` sets the working directory on the selected execution host. The executable and dependencies must exist there. Supply a capability summary of at most 600 characters. Use `--replace` to replace a registration and `mcp remove <name>` to remove it.

Registrations default to `~/.nemocua/mcp/servers.yaml`. Registry-oriented commands accept `--registry`; managed relay synchronization uses the default registry.

## Execution location and credentials

| `--execution-host` | Behavior |
| --- | --- |
| `auto` | Host execution for OAuth, environment-bound credentials, or loopback endpoints; otherwise sandbox execution |
| `host` | Execute or connect from the operator machine through the relay |
| `agent` | Execute or connect inside the sandbox, subject to credential-placement constraints |

Stored credential references and literal Authorization values require host execution. An explicit agent placement with environment bindings requires those variables in the sandbox. Host environment variables are not automatically copied into it.

| Binding | Use |
| --- | --- |
| `--header-env HEADER=ENV_VAR` | HTTP header from an environment variable |
| `--env-var KEY=ENV_VAR` | Stdio environment variable binding |
| `--authorization-ref REFERENCE` | Saved complete Authorization header |
| `--header-ref HEADER=REFERENCE` | HTTP header from a saved credential |
| `--env-ref KEY=REFERENCE` | Stdio variable from a saved credential |

Bindings are repeatable where indicated in the [CLI Reference](/docs/docs/cli-reference#mcp). Saved credentials are resolved only on the host. For host placement, the synchronized sandbox registry contains public connection metadata rather than host secrets.

## OAuth

```bash
nemocua mcp add research --url https://mcp.example.com/mcp \
  --summary "Search research documents" --oauth
nemocua mcp login research
```

OAuth runs on the operator machine with a loopback callback. Configure approved scopes, an optional pre-registered client ID, callback host, and callback port during registration or login. Port 0 selects an available port. Dynamic client registration is used when supported and no client ID is supplied. `login --force` replaces an existing authorization; `mcp logout <name>` removes local authorization state.

## Discovery and synchronization

```bash
nemocua mcp check research
nemocua sandbox mcp sync cua-1
nemocua mcp check research --sandbox cua-1
```

`mcp check` validates connection and tool discovery without invoking a model or server tool. `--timeout` accepts 1–300 seconds. A host-side check alone does not establish sandbox connectivity; use `--sandbox` for the selected runtime path.

The agent receives short server summaries, searches available tools, and loads matching schemas on demand. It does not insert every registered tool schema into each model request. Tool calls remain subject to agent approvals and server-side permissions.

Sync after registration, placement, or credential-binding changes. Editing the registry alone does not restart existing workers. `sandbox mcp sync` updates the selected sandbox and restarts its relay; in-flight calls or artifact transfers can be interrupted.

## Host relay

```mermaid
flowchart LR
    Agent[Native sandbox agent] --> Socket[Protected Unix socket]
    Socket --> Relay[Host relay over OpenShell SSH]
    Relay --> MCP[Host MCP servers]
    Relay --> SFTP[Target SSH/SFTP for artifacts]
```

A linked native sandbox receives a managed relay worker using launchd on macOS or a systemd user service on Linux. The host connects into the sandbox through OpenShell SSH and serves the protected socket at `/sandbox/.nemocua/mcp/relay/socket`.

```bash
nemocua mcp relay cua-1
```

For a linked sandbox, this command ensures the managed worker is running. For an unlinked native sandbox, it serves foreground MCP discovery until stopped. `mcp relay` rejects `--registry`; it uses the synchronized default registry. Target artifact transfer requires a target link and registered SSH/SFTP access, independently of MCP server registrations.

## Audit and recovery

```bash
nemocua mcp audit cua-1 --task-id report-1
```

Audit records provide task-level MCP activity. When tools are unavailable, check registration, authorization, execution location, discovery, and synchronization in that order. Reauthenticate expired OAuth credentials on the host. See [Diagnostics and Recovery](/docs/docs/diagnostics) for relay logs and [Artifact transfers](/docs/docs/transfers) for transfer constraints.
