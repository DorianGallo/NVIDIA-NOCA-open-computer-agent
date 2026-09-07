---
id: vm-byovm
title: VM and BYOVM Targets
description: Create, register, link, tunnel, and remove target machines.
---

## Register an existing machine

```bash
nemocua vm add
```

**This is the recommended path.** `vm add` registers an existing Multipass instance, external VM, or physical machine, stores the SSH/desktop metadata, and prepares the target machine where computer, browser, and terminal services run. BYOVM service packages are cached under `~/.nemocua/cache/services/`.

NeMoCUA downloads the matching platform archive from `NVIDIA/NemoCUA` GitHub Releases. Pin a release with `--service-tag 0.0.66-dev-v35`, or omit the flag to select the newest published service release containing the required asset. GitHub-provided SHA-256 asset digests are verified before installation. Public assets download anonymously; while the repository is private, run `gh auth login` first so NeMoCUA can retry with the active GitHub CLI credential.

## Create a local Multipass VM

```bash
nemocua vm create
```

`vm create` provisions a local Ubuntu 24.04 Multipass VM target, deploys NeMoCUA services, stores generated SSH/VNC credentials, and starts a detached localhost noVNC tunnel.

```text
created vm vm-... at 192.168.2.x
View desktop: http://127.0.0.1:5901/vnc.html
```

The localhost tunnel avoids direct browser access to the Multipass guest IP on macOS. If the tunnel process exits, run the printed `vm tunnel` command again and leave it running.

## Desktop credentials and tunnel

```bash
nemocua vm credentials <vm-name>
nemocua vm tunnel <vm-name>
```

`vm credentials` prints SSH, VNC, noVNC, and `NOVNC_TUNNEL` details for the target machine. Multipass noVNC uses a localhost URL backed by `vm tunnel`; BYOVM noVNC can use the target-hosted URL directly when the network allows it.

## Link a sandbox

```bash
nemocua sandbox create
nemocua sandbox link <sandbox-name> <vm-name>
```

A target machine may be linked to only one sandbox at a time. `vm list` shows the linked sandbox as a derived view from sandbox records.

## Unlink or remove

```bash
nemocua sandbox unlink <sandbox-name>
nemocua vm remove <vm-name>
nemocua vm destroy <vm-name>
```

`unlink` restores the sandbox tool-service host to `services-vm`. `remove` deletes only the local VM registry record. `destroy` deletes a managed Multipass VM and removes its record.

## Dashboard

```bash
nemocua vm dashboard
```

The dashboard opens a local web view for registered VM desktops.
