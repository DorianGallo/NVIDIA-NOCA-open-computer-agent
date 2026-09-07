---
id: local-state
title: Local State
description: Local NeMoCUA state files and what each file stores.
---

## Directory layout

```text
~/.nemocua/
├── cache/
├── known_hosts
├── installation-id
├── openshell/
│   ├── .mutation.lock
│   ├── v0.0.106/
│   │   ├── <host-platform>/{openshell,openshell-gateway}
│   │   └── supervisor/<docker-linux-arch>/openshell-sandbox
│   └── gateway/
│       ├── manifest.yaml
│       ├── gateway.toml
│       ├── data/
│       ├── tls/
│       ├── jwt/
│       ├── logs/
│       └── service/
├── router.log
├── router.pid
├── router.yaml
├── sandboxes.yaml
└── vms.yaml
```

Task records are stored in the shared task registry used by the harness. Local sandbox metadata still tracks the active task ID and runs directory for the managed task path.

## What each item stores

- `cache/`: downloaded service packages and reusable artifacts for target-machine setup.
- `known_hosts`: SSH host fingerprints trusted by NeMoCUA when connecting to registered VM or physical-machine targets.
- `installation-id`: private local identity used in NeMoCUA sandbox ownership labels.
- `openshell/v0.0.106/`: verified fixed-release binaries. Compatible external binaries may appear here as symlinks; NeMoCUA never modifies their targets.
- `openshell/gateway/manifest.yaml`: strict `ownership: owned` identity and lifecycle record for the one NeMoCUA-managed service. Schema 2 includes the canonical database path, full gateway-root hash, deterministic service identity, and service-definition hash. Secrets are not embedded.
- `openshell/gateway/data/openshell.db`: the single SQLite database for the managed gateway. Lifecycle mutations fail closed unless every process holding this file is verified as the exact NeMoCUA service.
- `openshell/gateway/tls/` and `jwt/`: owner-only mTLS and gateway JWT files for the managed gateway.
- `router.log`: local log output from the inference router process.
- `router.pid`: process ID file for the running inference router.
- `router.yaml`: provider records, route aliases, listen address, and optional router settings.
- `sandboxes.yaml`: tracked OpenShell sandboxes, live object/workspace/gateway identity, ownership-label snapshot, linked target-machine metadata, parser state, model aliases, and active task metadata.

Legacy sandbox records with both gateway fields absent are scoped at runtime through `openshell/gateway/manifest.yaml` and are not rewritten merely by use. One-sided or conflicting gateway bindings are rejected as drift.

After confirmation, `gateway destroy` deletes every sandbox hosted by the managed gateway, clears `sandboxes.yaml`, and removes `openshell/gateway/`. The versioned binary cache remains.
- `vms.yaml`: registered VM or physical-machine targets, credentials, desktop metadata, service package version, and noVNC URLs.

Multipass noVNC URLs in `vms.yaml` point at localhost ports because browser access goes through `nemocua vm tunnel`.
