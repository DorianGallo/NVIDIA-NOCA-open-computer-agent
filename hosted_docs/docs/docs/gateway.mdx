---
title: Managed Gateway
description: Start, inspect, stop, and recover the owned OpenShell gateway.
---

The operator host runs one NeMoCUA-managed OpenShell v0.1.4 user service. Its manifest identifies the service, endpoint, trust material, and canonical database. Other OpenShell registrations do not become NeMoCUA gateways automatically. The inference router has a separate lifecycle.

## Start and inspect

First make Docker reachable in the intended operator environment; see [Platform requirements](/docs/quickstart/requirements).

```bash
nemocua gateway start
nemocua gateway status
nemocua gateway info
```

Confirm the connection, lifecycle, and observed service state. Startup resolves the pinned OpenShell CLI/gateway/supervisor assets and verifies downloaded artifacts. The managed service records its selected Docker Unix endpoint.

The lifecycle is persisted separately from observed process state. An interrupted operation can leave `starting` while the process is already running. Inspect both fields before changing state.

## Recover an interrupted operation

| Recorded lifecycle | Recovery |
| --- | --- |
| `provisioning` or `starting` | Rerun `gateway start` to resume reconciliation |
| `stopping` | Rerun `gateway stop` |
| `destroying` | Inspect the operation, then rerun `gateway destroy` to resume its destructive cleanup |

Ownership, process/listener identity, and database holders are checked at mutation boundaries. Conflicting bindings or unrecognized holders require diagnosis; do not delete the manifest or adopt another process to make a status indicator green.

`gateway select <gateway>` restores/selects the managed gateway named by its manifest. It does not switch NeMoCUA to an arbitrary external gateway.

## Stop and resume service

```bash
nemocua gateway stop
nemocua gateway status
nemocua gateway start
nemocua gateway status
```

Use stop when you intend to stop the service. Confirm actual task/runtime state separately rather than inferring task completion from a gateway operation. The router may continue running independently.

## Destruction scope

`gateway destroy` asks for confirmation; `--yes` supplies it noninteractively. It removes **every sandbox hosted by that gateway across workspaces**, clears the local sandbox registry, and removes managed gateway state. The pinned binary cache remains.

Retain required sandbox results and inspect hosted resources before choosing destruction. For one demo, use its sandbox/target cleanup rather than gateway-wide destruction. See [Resource lifecycles](/docs/docs/lifecycles).
