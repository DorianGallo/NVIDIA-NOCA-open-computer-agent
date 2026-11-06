---
title: Configuration
description: Configuration ownership, precedence, runtime defaults, and environment lifetime.
---

## Configuration boundaries

| Configuration | Default location | Scope |
| --- | --- | --- |
| Host CLI YAML | `~/.nemocua/config.yaml` | Controller-package selection and host defaults |
| Router YAML | `~/.nemocua/router.yaml` | Providers, aliases, listener, input-check settings |
| Native agent TOML | `/app/config/config.toml` in the sandbox | Models, controllers, parser, budgets, skills, MCP, transfers |
| Codex configuration | Packaged `/app/config/config.toml` | Codex model and Responses endpoint; distinct from native settings |
| Host MCP registry | `~/.nemocua/mcp/servers.yaml` | Server registrations and host credential bindings |
| Sandbox MCP registry | `/sandbox/.nemocua/mcp/servers.yaml` | Synchronized discovery and execution metadata |
| Guardrails configuration | `~/.nemocua/guardrails/config.yaml` | Safety model, direct endpoint, credentials, port, timeout |

Global `--config` selects the host CLI YAML. It does not select the router file or an agent TOML, relocate all state, or automatically inject host environment variables into a sandbox.

## Host settings

The host YAML supports `nemocua_services_version` for controller-package version selection and `service_release_api_url` for the release API endpoint. An explicit `--service-tag` takes precedence over the configured version. Environment values override YAML values; unset values use built-in defaults.

`NEMOCUA_CREDENTIAL_ROOT` changes the host state root used by resource managers. `credentials --root` selects the credential metadata root for that command group. The global CLI YAML search still defaults to `~/.nemocua/config.yaml`; use `--config` explicitly when maintaining an alternate root.

## Router settings

| Field | Meaning |
| --- | --- |
| `listen` | Router listener on fixed port 8090 |
| `public_url` | Managed sandbox endpoint, `http://host.openshell.internal:8090/v1` |
| `providers.<name>.type` | `nvidia`, `nvcf`, `openai`, `anthropic`, or `local` |
| `providers.<name>.base_url` | Upstream API origin, or full parser POST URL |
| `providers.<name>.api_key_env` | Key environment-variable name |
| `providers.<name>.api_key_ref` | Saved credential reference, mutually exclusive with `api_key_env` |
| `routes.<alias>` | `provider`, `model`, `capability`, and `timeout` in seconds |
| `guardrails` | Input-check enablement, URL, config ID, model, and timeout |

Prefer `router provider`, `router route`, and `guardrail` commands for validated changes. A credential reference is resolved by the host router. An environment key must be present when its process starts or receives a replacement configuration requiring that key. A key supplied through stdin is not persisted for subsequent CLI invocations.

## Native agent defaults

Packaged sandbox configuration supplies these effective values:

| Setting | Packaged value |
| --- | --- |
| `state_dir` | `/app/.nemocua_runs` |
| `models.default.model` | `nemocua/general` |
| `models.planner.model` | `nemocua/planning` |
| Model `base_url` | `http://host.openshell.internal:8090/v1` |
| Model `api_key` | `dummy`, a placeholder for host-router requests |
| `services.base_host` | `services-vm` until linked |
| Controller ports | Computer 8000, browser 8001, terminal 8002 |
| `parser.enabled` | `false` |
| `parser.model` | `nemocua/parser` |
| `parser.base_url` | `http://host.openshell.internal:8090/v1/completions` |
| `parser.timeout_seconds` | 30 |
| `limits.request_timeout_seconds` | 180 |
| `mcp.registry_file` | `/sandbox/.nemocua/mcp/servers.yaml` |

Linking sets target endpoints, controller authentication, CA trust, and policy. Parser edits change enablement only. Upstream model keys belong on the host router; the packaged dummy key is not an upstream credential.

### Models

Native model roles are `default`, `planner`, `computer_use`, `browser_use`, `terminal_use`, and `vision`. A configured role entry is complete; it is not an implicit partial merge with `models.default`.

Each model entry accepts `model`, `base_url`, `api` (`chat` or `responses`), `profile_model`, `schema_compatibility` (`native` or `tagged_unions`), `api_key`, `ca_file`, `max_output_tokens`, `context_window`, `temperature`, and `reasoning_effort`. Output and context limits must be positive; context must exceed output tokens. Temperature accepts 0–2. API and schema settings must match the upstream model.

### Execution budgets

These are native TOML settings, not `task start` flags:

| `[limits]` key | Default or constraint |
| --- | --- |
| `max_steps` | 400 |
| `max_substeps` | 400 |
| `max_model_requests` | Unset; optional positive request budget |
| `concurrency` | 4; executor concurrency limit, not a CLI parallel task mode |
| `request_timeout_seconds` | 180 in the packaged sandbox, 60 when omitted from standalone settings |
| `tool_retries` | 3, accepts 0–20 |
| `model_retries` | 4, accepts 0–20 |
| `model_retry_seconds` | 120 |
| `context_compaction_tokens` | Optional positive threshold |
| `context_compaction_fraction` | Optional fraction strictly between 0 and 1 |

Fraction-based compaction needs model context capacity or an explicit token threshold. When both thresholds can be computed, the smaller applies after reserving model output capacity. Retries consume time and model requests; they do not remove task budgets.

<a id="services-skills-mcp-and-transfers" />

### Controllers, skills, MCP, and transfers

`[services]` accepts `base_host`, per-controller ports or explicit URLs, `ca_file`, `auth_header`, and `auth_token`. Explicit URLs take precedence over URLs derived from `base_host`. Managed target controllers use HTTPS. CA paths must identify existing regular files.

`[parser]` accepts `enabled`, `model`, `base_url`, `api_key`, `ca_file`, and `timeout_seconds`. `[skills].enabled` defaults to true. `NEMOCUA_SKILLS_DIR` selects the native skill directory.

`[mcp]` accepts a registry file and server definitions. Inline definitions override registry entries with the same name. Registrations specify transport, arguments or URL, execution location, summaries, and authentication bindings; use the [MCP guide](/docs/docs/mcp) for managed synchronization.

Native artifact transfer uses `[transfer].relay_socket`, defaulting to `/sandbox/.nemocua/mcp/relay/socket`. Target SSH credentials remain on the host. Configuring an agent socket does not establish the target link or start the host worker.

### Native precedence

Native settings apply in this order, from lowest to highest priority: schema defaults, selected TOML, namespaced environment values, explicit runtime path arguments. `NEMOCUA_AGENT_CONFIG` selects the TOML when no explicit config path is supplied. Nested overrides use double underscores, for example `NEMOCUA_AGENT_LIMITS__MAX_STEPS=200`.

TOML-relative paths resolve from the configuration directory; environment and runtime paths resolve from the process working directory. Unknown fields fail validation. This environment belongs to the agent process inside the sandbox. Exporting a variable in the operator shell does not automatically change that process.

See [Local State](/docs/docs/local-state) for persisted data and [Credentials](/docs/docs/credentials) for host secret storage.
