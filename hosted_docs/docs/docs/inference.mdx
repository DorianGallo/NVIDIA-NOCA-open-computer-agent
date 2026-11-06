---
title: Inference
description: Configure model providers, route aliases, screen parsing, and input checks.
---

The model router runs on the operator machine and forwards sandbox requests to configured providers. Sandboxes use `http://host.openshell.internal:8090/v1`; port 8090 and this managed URL are fixed. The router owns upstream credentials. It starts independently of the OpenShell gateway and initially has no providers or routes.

## Configure a provider and aliases

Use model IDs available to your account. Select a vision-capable general model for screenshot observations. Set the provider's key in the environment before running these commands:

```bash
nemocua router provider create --name nvidia-prod --type nvidia \
  --base-url https://integrate.api.nvidia.com --from-existing
nemocua router route add --alias nemocua/planning --provider nvidia-prod \
  --model '<planning-model-id>' --timeout 60
nemocua router route add --alias nemocua/general --provider nvidia-prod \
  --model '<vision-model-id>' --timeout 60
nemocua router start
```

Native tasks use `nemocua/planning` and `nemocua/general`. Codex uses `nemocua/general` through the Responses API. Lite uses the local coding agent for reasoning. Its direct controller requests do not require a NeMoCUA inference provider unless the requested operation uses a configured parser.

| Provider type | Default base URL | Default key variable |
| --- | --- | --- |
| `nvidia` | `https://inference-api.nvidia.com` (internal endpoint) | `NVIDIA_API_KEY` |
| `nvcf` | `https://api.nvcf.nvidia.com` | `NVCF_API_KEY` |
| `openai` | `https://api.openai.com` | `OPENAI_API_KEY` |
| `anthropic` | `https://api.anthropic.com` | `ANTHROPIC_API_KEY` |
| `local` | Explicit `--base-url` required | None unless configured |

For public NVIDIA API access, explicitly use `https://integrate.api.nvidia.com`. For an OpenAI-compatible provider, use `local` and the endpoint origin. Chat forwarding appends `/v1/chat/completions`; do not put that path in the provider base URL. Parser URLs have a different contract described below.

## Credentials

Choose one credential source when creating or updating a provider:

| Option | Meaning |
| --- | --- |
| `--api-key-env NAME` | Resolve the key from a named environment variable |
| `--from-existing` | Validate the configured or default environment variable |
| `--api-key-stdin` | Read one nonempty key line, at most 8192 bytes, into this CLI process |
| `--api-key-ref REFERENCE` | Resolve a Linux saved credential on the host |

Raw `--api-key` values are rejected. Environment-variable names and saved references can be persisted; raw provider keys are not saved in `router.yaml`.

```bash
nemocua router provider update nvidia-prod --api-key-stdin < /path/to/private-key-file
```

If a running owned router is restarted by the update, it inherits that process's key environment. A later independent `router start` still needs the configured variables. Stdin input does not persist a key for future shells. Use [Credentials](/docs/docs/credentials) for stored references and rotation.

## Routes and API support

```bash
nemocua router provider list
nemocua router provider update nvidia-prod --base-url https://integrate.api.nvidia.com
nemocua router route list
nemocua router route update nemocua/general --model '<vision-model-id>' --timeout 90
```

A route maps an alias to a provider, model, capability, and timeout. Capability defaults to `chat`; screen parsers require `parser`. Requests select the alias through `X-Model-Id` when present, otherwise through the request body's `model` field. The router replaces the alias with the configured upstream model.

OpenAI-compatible routes forward Chat Completions, Responses, and embeddings when the upstream supports them. Anthropic forwarding supports chat, not Responses. API availability is a provider/model property; a successful router health check does not establish compatibility.

Remove aliases with `router route remove <alias>`. `router provider delete <name>` is rejected while routes reference that provider. Provider and route changes do not require sandbox recreation. Configuration reloads are handled by the managed router; credential environment changes may require an owned-process restart.

## Screen parser

Use a screen parser to add element bounding boxes and labels to screenshot observations. Omniparser is the standard parser deployment. Parsing is optional: screenshot-capable models can act without it. The agent receives the screenshot and structured parser output in its observation context; bounding boxes are visual grounding hints, not accessibility references or an authorization mechanism.

Deploy Omniparser to an accessible inference endpoint and configure its route. For NVCF, set `NVCF_API_KEY` and use the full function POST URL:

```bash
nemocua router provider create --name screen-parser --type nvcf \
  --base-url 'https://api.nvcf.nvidia.com/v2/nvcf/pexec/functions/<function-id>' \
  --from-existing
nemocua router route add --alias nemocua/parser --provider screen-parser \
  --model omni-parser --capability parser --timeout 30
nemocua sandbox edit cua-1 --parser
```

Parser requests use the router's `/v1/completions` endpoint. The provider URL is the full upstream POST target; do not split the function URL between provider and model fields. Provider credentials and a reachable deployment are required separately from installing NeMoCUA.

Enable parsing with `sandbox create --parser` or `sandbox edit <sandbox> --parser`; disable it with `--no-parser`. These flags change only `[parser].enabled`, preserving the configured model, URL, key, and timeout. Target link changes preserve parser settings. Native and Lite support parsing; Codex rejects parser flags.

## Verify and diagnose

```bash
nemocua router status
nemocua router probe cua-1
```

The probe starts the router if needed, repairs its managed sandbox-policy block, and checks sandbox HTTP access through OpenShell. It uses a built-in probe response, so it does not validate an upstream key, model, quota, or parser deployment. Follow it with a real model-backed task or parser request.

Router status and the TUI expose routes, recent requests, and available traffic/latency metrics. Process diagnostics are in `~/.nemocua/router.log`. A port conflict fails rather than selecting another port or terminating an unverified process. Use `router stop` and `router start` for lifecycle control.

## Guardrails input checks

NeMo Guardrails runs as a separate Docker service on the host. It checks user text in Chat Completions and Responses requests before forwarding to the selected provider. It does not apply output rails, tool-action authorization, or checks to every controller request.

```bash
nemocua guardrail setup
nemocua guardrail configure --endpoint https://integrate.api.nvidia.com/v1 \
  --model '<safety-model-id>' --api-key-env NVIDIA_API_KEY
nemocua guardrail start
nemocua guardrail status
```

The safety model uses its own direct endpoint and credential configuration, independently of router aliases. `configure` requires the service to be stopped. `--api-key-stdin` saves a protected credential on Linux or a private file where file-backed storage applies; `--api-key-env` keeps an environment-variable reference. The default service binds host port 8000, which can conflict with local target controllers; use `--port` when needed. `--timeout-seconds` controls the router's check timeout.

`start` enables checks. `enable` and `disable` change router enforcement. `stop` stops the service but leaves enforcement enabled, so protected requests fail closed while it is unavailable. Disable checks explicitly when that is the intended operating mode.

See [Configuration](/docs/docs/configuration) for configuration scope and [CLI Reference](/docs/docs/cli-reference) for all options.
