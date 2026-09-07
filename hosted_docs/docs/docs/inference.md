---
id: inference
title: Inference
description: Configure provider records, route aliases, and router probes.
---

## Clean start

Set `NVIDIA_API_KEY` to a key for your NVIDIA inference provider account:

```bash
nemocua gateway start
nemocua gateway status
export NVIDIA_API_KEY="<your-inference-hub-api-key>"
nemocua router provider create --name nvidia-prod --type nvidia --from-existing
nemocua router route add --alias nemocua/planning --provider nvidia-prod --model azure/openai/gpt-5.5 --timeout 60
nemocua router route add --alias nemocua/general --provider nvidia-prod --model azure/openai/gpt-5.5 --timeout 60
nemocua router start --foreground
```

When `public_url` is configured and the OpenShell gateway is reachable, `router start` registers the router as an OpenShell provider and configures `inference.local`.

## Providers and route capabilities

```bash
nemocua router provider create --name nvidia-prod --type nvidia --from-existing
nemocua router provider create --name local-dev --type local --base-url http://127.0.0.1:8000/v1 --api-key-env LOCAL_API_KEY
nemocua router route add --alias nemocua/general --provider nvidia-prod --model azure/openai/gpt-5.5 --timeout 60
nemocua router route add --alias local/dev --provider local-dev --model local-model --timeout 30
```

Route capability defaults to `chat`.

## Inspect and verify

```bash
nemocua router status
nemocua router provider list
nemocua router route list
nemocua router probe <sandbox-name>
```

The probe validates the full sandbox path: sandbox to `inference.local` to inference routing.

## Local files

```text
~/.nemocua/router.yaml
~/.nemocua/router.pid
~/.nemocua/router.log
```

`router.yaml` stores providers, routes, listen address, and optional public URL. Route and provider changes are config changes; the router can pick them up without recreating sandboxes.
