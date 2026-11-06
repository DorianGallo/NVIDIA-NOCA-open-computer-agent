---
title: Credentials
description: Store host credentials, inspect health, migrate persisted secrets, and retire generations.
---

Linux saved credentials use an operating-system protected backend. Configuration stores opaque references instead of secret bytes. Host providers and MCP workers resolve these references where needed. Do not copy the host vault into a sandbox.

## Configure and diagnose

```bash
nemocua credentials configure --backend secret-service
nemocua credentials doctor
```

`secret-service` uses the desktop user's default login collection. Unlock it through the desktop controls; the CLI does not prompt to unlock it. For a headless account, explicitly select `--backend systemd`. That backend requires working systemd credential encryption for the selected account. `doctor` checks the backend with an encryption/decryption round trip.

An unavailable or locked backend fails without a plaintext fallback. Backend selection does not silently switch. The default metadata root is `~/.nemocua`; use an absolute `--root` or `NEMOCUA_CREDENTIAL_ROOT` for another root. A metadata backup alone cannot recover OS-encrypted secrets on another machine. These backend commands target Linux; credential persistence on other host platforms follows their supported application storage paths.

## Create and use a reference

```bash
nemocua credentials put --family provider --resource research-model < /path/to/private-key-file
nemocua router provider create --name research --type openai --api-key-ref '<reference>'
```

`put` requires a stable resource ID, reads the secret from stdin, and returns reference metadata. References contain namespace, family, resource hash, and generation identifiers without the secret value. `api_key_ref` and `api_key_env` are mutually exclusive.

MCP accepts complete Authorization-header references, individual header references, and stdio environment references. These force host execution. VM SSH, desktop, and controller credentials can be stored as a referenced bundle tied to the stable VM ID. Linux Guardrails stdin keys use the saved store and private runtime delivery.

## Reveal only when needed

```bash
nemocua credentials read '<reference>' --raw
nemocua vm credentials desktop-1
```

These commands explicitly reveal secret values. Normal lists, metadata, health checks, and recovery records omit values. Protect any destination receiving revealed output.

## Migrate application-owned credentials

```bash
nemocua credentials migrate --dry-run
nemocua credentials migrate
nemocua credentials inspect
nemocua credentials generations
```

Use `--agent-config /absolute/path/config.toml` on migrate or inspect for an explicitly selected agent configuration. Migration handles known application stores; it does not discover arbitrary external files. It verifies the protected replacement, keeps encrypted recovery information, and rewrites references before removing the source. Interrupted operations retain recoverable records and can be retried.

`inspect` (also named `migration-status`) reports local persistence evidence. It does not prove that every running process or remote client has adopted a replacement credential. `generations` lists recovery records, including interrupted writes. Retain recovery generations until the intended consumers have been verified.

## Rotation and retirement

Create a replacement credential, update its consumers, verify their operation, then retire the previous reference:

```bash
nemocua credentials delete '<previous-reference>'
```

Deletion checks local references. `--force` bypasses that check; external files and remote consumers still require explicit verification. No automatic retirement should be inferred from a configuration edit.

For target controller token rotation, verify clients with the active token before removing previous remote verifiers:

```bash
nemocua credentials retire-service-tokens desktop-1 --clients-updated
```

The command verifies the active token over TLS before retiring previous verifiers. Gateway runtime keys can be restored from protected storage using `credentials prepare-gateway --manifest <owned-manifest>`; use the manifest belonging to the managed gateway.

Some non-Linux application state and unmigrated credential files can contain plaintext under owner-only permissions. Do not infer encryption solely from a filename or file mode. Running processes may retain resolved credentials in memory after a backend is locked. See [Local State](/docs/docs/local-state) for storage and cleanup boundaries.
