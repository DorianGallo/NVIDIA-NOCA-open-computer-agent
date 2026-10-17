---
title: Installation
description: Install NeMoCUA CLI and the local agent skill.
---

## Install the CLI

Download a CLI archive from [NVIDIA/NemoCUA Releases](https://github.com/NVIDIA/NemoCUA/releases). Choose `nemocua_<version>_<os>_<arch>.tar.gz` for your platform: `linux` or `darwin`, and `amd64` or `arm64`. Verify the archive against the same release's `checksums.txt` before extracting it. Keep the legal notices and third-party licenses included in the archive.

Alternatively, build from source with the Go version used by CI (`1.26.9`):

```bash
git clone https://github.com/NVIDIA/NemoCUA.git
cd NemoCUA
go build -o nemocua .
mkdir -p "$HOME/.local/bin"
install -m 0755 nemocua "$HOME/.local/bin/nemocua"
export PATH="$HOME/.local/bin:$PATH"
nemocua version
```

### Hosted installer pending migration

Installer and download URLs on this page are placeholders pending GitHub migration. Do not run the placeholder commands.

The checked-in installer uses GitHub release assets and verifies their checksums. Pin `NEMOCUA_INSTALL_VERSION` to a CLI release if the latest repository release contains services or an agent image instead. `NEMOCUA_INSTALL_BASE_URL` is a repository-style base URL, not a direct asset URL.

After the URLs are updated, install the latest tagged release with:

```bash
curl -LsSf https://docs-migration-pending.invalid/nemocua-cli/install.sh | sh
```

Pin a specific release with `NEMOCUA_INSTALL_VERSION`:

```bash
NEMOCUA_INSTALL_VERSION=0.0.1 \
  curl -LsSf https://docs-migration-pending.invalid/nemocua-cli/install.sh | sh
```

## Install Agent Skill

Install the editable `nemocua-cli` skill for local Codex, Claude, and generic agents:

```bash
nemocua agent-skill install
```

Or use the hosted installer after its URL is updated:

```bash
curl -LsSf https://docs-migration-pending.invalid/nemocua-cli/install-agent-skill.sh | sh
```

The packaged skill source lives in `agent_skills/nemocua-cli/`. The hosted archive URL will be updated after migration.

## Direct release downloads

These download links are placeholders. Their paths will be updated to match the GitHub release assets:

- [Linux amd64](https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_linux_amd64.tar.gz)
- [Linux arm64](https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_linux_arm64.tar.gz)
- [macOS Intel](https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_darwin_amd64.tar.gz)
- [macOS Apple Silicon](https://docs-migration-pending.invalid/nemocua-cli/releases/latest/nemocua_darwin_arm64.tar.gz)
- [Checksums](https://docs-migration-pending.invalid/nemocua-cli/releases/latest/checksums.txt)

The final release URLs and archive paths will be set after migration.

## Requirements

- Linux amd64, Linux arm64, macOS Intel, macOS Apple Silicon, or Windows through WSL2 using the Linux CLI artifact.
- `curl`, `tar`, and a POSIX shell for the installer.
- Docker Desktop or Docker Engine for OpenShell-managed sandboxes.
- OpenShell `v0.1.4`. NeMoCUA may use a compatible external binary or download verified fixed-release artifacts itself; it always owns the gateway lifecycle.
- Network access to release artifacts and container registries.
- Multipass for `nemocua vm create`, or SSH access for BYOVM target machines.

### macOS with Colima

On macOS, Colima is recommended as the Docker engine for OpenShell-managed sandboxes. Start Colima and confirm Docker can reach it:

```bash
colima start
docker ps
```

If NeMoCUA or OpenShell cannot find Docker through the default socket, point `DOCKER_HOST` directly at the Colima socket:

```bash
export DOCKER_HOST=unix:///Users/<user>/.colima/default/docker.sock
```

Keep that environment variable in the terminal where you run `nemocua gateway start`. A NeMoCUA-owned gateway persists the absolute socket in its user-service environment so launchd or systemd does not depend on an interactive shell.

## Start OpenShell

```bash
nemocua gateway start
nemocua gateway status
nemocua gateway info
```

NeMoCUA creates an isolated `nemocua-<suffix>` user service with TLS, mTLS user RPC authorization, OpenShell-managed sandbox bearer tokens, and file-backed gateway JWT signing keys, or starts the exact service recorded in its managed manifest when it is stopped. It does not attach to other OpenShell gateways.

Official CLI, gateway, and sandbox archives are downloaded only from the NVIDIA `v0.1.4` release and verified against their matching SHA-256 manifest. Exact local executables are reused through a NeMoCUA-owned cache symlink; the external executable is never changed.
