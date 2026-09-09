---
title: Installation
description: Install NeMoCUA CLI and the local agent skill.
---

## Install the CLI

Install the latest published CLI release:

```bash
curl -fsSL https://raw.githubusercontent.com/NVIDIA/NemoCUA/main/scripts/install.sh | sh
```

Set `NEMOCUA_INSTALL_VERSION=v<version>` to select an exact GitHub release or `NEMOCUA_INSTALL_DIR` to change the destination from `~/.local/bin`. The installer selects the versioned release archive for the host platform from `checksums.txt` and verifies it before installation.

Alternatively, build the current source release:

```bash
git clone https://github.com/NVIDIA/NemoCUA.git
cd NemoCUA
go build -o nemocua .
./nemocua --help
```

The installation script requires a published GitHub release. Release automation produces the four supported platform archives and SHA-256 checksums; signing and provenance remain tracked in `OPEN_SOURCE_CHECKLIST.md`.

## Install Agent Skill

Install the editable `nemocua-cli` skill for local Codex, Claude, and generic agents:

```bash
nemocua agent-skill install
```

Or copy the checked-in skill from a source checkout:

```bash
mkdir -p ~/.codex/skills
cp -R agent_skills/nemocua-cli ~/.codex/skills/
```

The skill source lives in `agent_skills/nemocua-cli/`.

To install it directly from the public GitHub repository without first installing the CLI:

```bash
curl -fsSL https://raw.githubusercontent.com/NVIDIA/NemoCUA/main/scripts/install-agent-skill.sh | sh
```

Set `NEMOCUA_AGENT_SKILL_REF` to install the skill from a different branch, tag, or commit.

## Requirements

- Linux amd64, Linux arm64, macOS Intel, macOS Apple Silicon, or Windows through WSL2 using the Linux CLI artifact.
- Go 1.26.7 or newer and Git for the source build.
- Docker Desktop or Docker Engine for OpenShell-managed sandboxes.
- OpenShell `v0.0.106`. NeMoCUA may use a compatible external binary or download verified fixed-release artifacts itself; it always owns the gateway lifecycle.
- Network access to GitHub, Go modules, required package artifacts, and `ghcr.io/nvidia/nemocua:latest`.
- Multipass for `nemocua vm create`, or SSH access for BYOVM target machines.

Managed sandbox creation pulls the agent image directly with Docker. If the image is private for your account, authenticate before creating a sandbox:

```bash
docker login ghcr.io
docker pull ghcr.io/nvidia/nemocua:latest
```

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

NeMoCUA creates an isolated `nemocua-<suffix>` user service with full mTLS and file-backed gateway JWT signing keys, or starts the exact service recorded in its managed manifest when it is stopped. It does not attach to other OpenShell gateways.

Official CLI, gateway, and sandbox archives are downloaded only from the NVIDIA `v0.0.106` release and verified against their matching SHA-256 manifest. Exact local executables are reused through a NeMoCUA-owned cache symlink; the external executable is never changed.
