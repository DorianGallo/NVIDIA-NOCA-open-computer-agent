---
id: inference
title: Inference
description: Configure provider records, route aliases, parser-capability routes, and router probes.
---

## Clean start

Use an API key and model IDs available to your account. This example sets the NVIDIA API endpoint explicitly. The default `nvidia` provider URL still points to NVIDIA's internal Inference Hub; public users must set `--base-url`. Replace the model placeholders before running the commands, and use a vision-capable model for screenshot requests.

```bash
nemocua gateway start
nemocua gateway status
printf 'NVIDIA API key: '
read -r -s NVIDIA_API_KEY
printf '\n'
export NVIDIA_API_KEY
nemocua router provider create --name nvidia-prod --type nvidia --base-url https://integrate.api.nvidia.com --from-existing
nemocua router route add --alias nemocua/planning --provider nvidia-prod --model '<available-model-id>' --timeout 60
nemocua router route add --alias nemocua/general --provider nvidia-prod --model '<available-vision-model-id>' --timeout 60
nemocua router start --foreground
```

The router stays HTTP on fixed port **8090**, with sandbox API base **`http://host.openshell.internal:8090/v1`**. The existing generated sandbox policy grants access at creation; there is no OpenShell provider, profile, inference route, or per-sandbox attachment for the router. The router owns upstream credentials and model selection. Router startup does not require a gateway.

Conflicting listener ports or `public_url` values fail validation. Correct those fields in `~/.nemocua/router.yaml`; port conflicts never choose another port or stop an unverified process. Native, Lite, Codex, parser requests, policy generation, and probes share the fixed endpoint.

## Providers and route capabilities

```bash
nemocua router provider create --name nvidia-prod --type nvidia --base-url https://integrate.api.nvidia.com --from-existing
nemocua router provider create --name local-dev --type local --base-url http://127.0.0.1:8000 --api-key-env LOCAL_API_KEY
nemocua router route add --alias nemocua/general --provider nvidia-prod --model '<available-vision-model-id>' --timeout 60
nemocua router route add --alias local/dev --provider local-dev --model local-model --timeout 30
```

Route capability defaults to `chat`. Parser routes must be explicit with `--capability parser`; see [Optional parsing](#optional-parsing) for the `nvcf-parser` provider setup.

OpenAI and Anthropic providers use their own defaults and credentials. For another OpenAI-compatible endpoint, use `--type local --base-url <endpoint-origin> --api-key-env <variable-name>`. Chat requests append `/v1/chat/completions` to the base URL; do not include that path in the provider URL.

### Credential input

Raw `--api-key <secret>` arguments are no longer accepted. Use an environment variable reference as above, or `--api-key-stdin` on provider create/update. For example, to rotate the key of an already-running router from a private file:

```bash
nemocua router provider update nvidia-prod --api-key-stdin < /path/to/private-key-file
```

Stdin input accepts one non-empty key line, up to 8192 bytes, without printing it or storing it in `router.yaml`. The key is set only in this CLI process; a running router restarted by `update` inherits it. A later, separately invoked `router start` still needs the configured key environment variable. `--api-key-env` selects the variable name; it does not contain the secret. Do not put literal secrets in shell commands or enable shell tracing while reading them. Environment variables are not a security boundary against a sufficiently privileged local process. Protect secret files with `0600` permissions under a `0700` directory.

## Optional parsing

If you want parsing, which is only needed with worse grounding models in very few cases, create an `NVCF_API_KEY` and host Omniparser from [microsoft/omniparser](https://github.com/microsoft/omniparser).

```bash
printf 'NVCF API key: '
read -r -s NVCF_API_KEY
printf '\n'
export NVCF_API_KEY
nemocua router provider create \
  --name nvcf-parser \
  --type nvcf \
  --base-url 'https://api.nvcf.nvidia.com/v2/nvcf/pexec/functions/<your-function-id>' \
  --from-existing
nemocua router route add --alias nemocua/parser --provider nvcf-parser --model omni-parser --capability parser --timeout 30
```

Parser providers use the full upstream POST target as `base_url`. Do not split the NVCF function URL across provider and route fields.

Replace `<your-function-id>` with your deployed function ID. Parser access is separate from GitHub release and GHCR credentials; publishing the CLI does not grant access to an NVCF deployment. See the [support policy](https://github.com/NVIDIA/NemoCUA/blob/main/SUPPORT.md) for reporting sanitized setup problems.

## Enable parser in a sandbox

```bash
nemocua sandbox create --parser
nemocua sandbox edit <sandbox-name> --parser
nemocua sandbox edit <sandbox-name> --no-parser
```

The CLI rewrites only `[parser].enabled`. It preserves `model`, `base_url`, `api_key`, and `timeout` from the packaged sandbox config.

## Inspect and verify

```bash
nemocua router status
nemocua router provider list
nemocua router route list
nemocua router probe <sandbox-name>
```

The probe repairs only the owned router policy block under the same lock used for VM/MCP changes, waits for activation, and validates sandbox HTTP access through OpenShell enforcement to the host-local router. Model/backend changes behind the same URL do not require sandbox policy changes.

VM link and unlink must not change parser state. Codex rejects parser creation and edit flags.

## Local files

```text
~/.nemocua/router.yaml
~/.nemocua/router.pid
~/.nemocua/router.log
```

`router.yaml` stores providers, routes, fixed listen port, and fixed managed public URL. Route and provider changes are config changes; the router can pick them up without recreating sandboxes.
