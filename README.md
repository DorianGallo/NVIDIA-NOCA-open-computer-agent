# NeMoCUA CLI

NeMoCUA is a command-line interface for provisioning virtual machines, managing OpenShell sandboxes, routing model requests, and running computer-use agent tasks.

> [!IMPORTANT]
> This repository is being prepared for its initial public source release. The CLI builds and its unit tests run without NVIDIA-internal access. Managed sandbox workflows require access to the NeMoCUA image on GHCR, and complete workflows require compatible model-provider configuration. See [Open-source readiness](OPEN_SOURCE_CHECKLIST.md) before publishing.

## Features

- Create and manage local Multipass virtual machines or register existing SSH hosts.
- Create, inspect, link, edit, and remove OpenShell-managed agent sandboxes.
- Run the default NeMoCUA agent runtime or Codex in a managed sandbox.
- Configure a local model router with provider profiles and model aliases.
- Run persistent tasks against a sandbox and inspect task or sandbox logs.
- Use the bundled NeMoCUA agent skill from supported coding-agent environments.

## Requirements

- Go 1.26.7 or newer to build from source.
- Linux or macOS.
- Docker Engine, Docker Desktop, Colima, or another compatible Docker API for sandbox workflows.
- Access to `ghcr.io/nvidia/nemocua:latest`; authenticate Docker to `ghcr.io` first if your account requires it.
- [OpenShell](https://github.com/NVIDIA/OpenShell) v0.0.106 for managed sandbox workflows.
- Multipass for locally managed VM workflows, or SSH access to an existing machine.

Some features have additional environment-specific requirements. Run `nemocua <command> --help` before using a workflow against real infrastructure.

## Build from source

```bash
git clone https://github.com/NVIDIA/NemoCUA.git
cd NemoCUA
go build -o nemocua .
./nemocua --help
```

Published CLI releases attach Linux and macOS archives for amd64 and arm64 plus `checksums.txt`. The release workflow accepts tags such as `v1.2.3` and `v1.2.3-dev-v4`; until the first CLI release is published, build from source as shown above.

## Quick start

The following shows the shape of a managed workflow. It requires the relevant Docker, OpenShell, model-provider, and VM configuration.

```bash
# Create or register a VM.
nemocua vm create

# Configure authentication and the model router.
nemocua auth setup
nemocua router setup
nemocua router start

# Create a sandbox and link it to a VM.
nemocua sandbox create
nemocua sandbox link <sandbox-name> <vm-name>

# Run a task and inspect its logs.
nemocua task run <sandbox-name> --prompt "Describe the desktop"
nemocua task logs <task-id>
```

Use `--pull-policy always`, `--pull-policy missing`, or `--pull-policy never` with `nemocua sandbox create` when you need to override the default sandbox-image refresh behavior.

Managed sandbox creation pulls `ghcr.io/nvidia/nemocua:latest` directly through Docker. NeMoCUA uses the host's normal Docker credential store and does not perform a separate registry login. `--base-tag <tag>` selects the corresponding `ghcr.io/nvidia/nemocua:<tag>` image; `--codex` selects `ghcr.io/nvidia/nemocua:codex-v1`.

## Main command groups

| Command | Purpose |
| --- | --- |
| `nemocua auth` | Configure credentials and authentication. |
| `nemocua config` | Inspect and update CLI configuration. |
| `nemocua gateway` | Manage the OpenShell gateway lifecycle. |
| `nemocua router` | Configure and operate the local model router. |
| `nemocua sandbox` | Create and manage agent sandboxes. |
| `nemocua task` | Run persistent tasks and inspect task logs. |
| `nemocua vm` | Create, register, inspect, and remove target machines. |

Run `nemocua help`, `nemocua <command> --help`, or `nemocua <command> -h` for the authoritative command reference.

## Service packages for registered machines

The `nemocua vm add` workflow detects the remote platform, downloads the matching NeMoCUA services archive, verifies and caches it, uploads it over SSH, and starts the packaged service binaries directly on the registered machine.

Service packages are published as assets on [NVIDIA/NemoCUA GitHub Releases](https://github.com/NVIDIA/NemoCUA/releases) under tags named `services-v<version>`. Set `nemocua_services_version` in `~/.nemocua/config.yaml` or pass `--service-tag <version>` to pin a release such as `0.0.66-dev-v35`. If no version is configured, the CLI selects the newest published service release containing the required platform asset. Downloaded packages are SHA-256 verified when GitHub publishes an asset digest and cached under `~/.nemocua/cache/services/`.

Public release assets require no authentication. While the repository is private, first authenticate with `gh auth login`; the CLI retries a failed anonymous GitHub request using `GH_TOKEN`, `GITHUB_TOKEN`, or the active GitHub CLI login. The token is sent only over HTTPS to `api.github.com` or `github.com` and is never persisted by NeMoCUA.

## Configuration and local state

User-level configuration and state live under `~/.nemocua/`, including:

- `config.yaml` for CLI settings;
- `sandboxes.yaml` and `vms.yaml` for managed resource records;
- `router.yaml` for model-router configuration;
- `cache/services/` for downloaded service packages; and
- runtime manifests and logs created by individual workflows.

Do not commit real credentials, generated state, private certificates, or logs. Configuration values can also be provided by the environment; consult command help and the implementation for the currently supported names.

## Development

For the quickest setup, open the repository in its checked-in [Dev Container](docs/dev-container.md). It provides Go 1.26.7, Node.js 20, Docker tooling, GitHub CLI, and `act`; the initial setup downloads the project dependencies.

Run the standard checks from the repository root:

```bash
go test ./...
go vet ./...
go build ./...
```

Run the same GitHub Actions workflow locally with [`act`](https://github.com/nektos/act):

```bash
act pull_request
```

The checked-in `.actrc` uses the Docker host's native architecture. This is especially useful on Apple Silicon, where it avoids amd64 emulation. Setup details and targeted commands are in [docs/local-github-actions.md](docs/local-github-actions.md).

To build and start the documentation site, run from the repository root:

```bash
cd hosted_docs
npm ci
npm run build
npm run serve -- --host 127.0.0.1 --port 4174
```

For local development, keep this terminal running and open `http://127.0.0.1:4174/NemoCUA/explorer/`. Press `Ctrl+C` to stop the server.

## Architecture

[![NemoCUA architecture explorer: operator host, agent sandbox and target services](docs/architecture-explorer.svg)](https://github.com/NVIDIA/NemoCUA/deployments)

**[Open documentation deployments →](https://github.com/NVIDIA/NemoCUA/deployments)** Drill into components, trace requests, and explore Full/Lite paths, simulated failures, and proposed extensions.

Open the latest successful `github-pages` deployment, then choose **Explorer** in the documentation navbar. No local server is needed.

The Cobra command layer is in `cmd/`; implementation packages are under `internal/`; the Docusaurus documentation is under `hosted_docs/`; and the distributable agent skill is under `agent_skills/`.

## Contributing and support

This project is currently not accepting contributions.

Please do not open pull requests. You may use GitHub Issues for reproducible bugs and feature requests. For usage support, see [SUPPORT.md](SUPPORT.md), and review [CONTRIBUTING.md](CONTRIBUTING.md) for the current contribution policy.

Do not disclose security vulnerabilities in public issues. Follow [SECURITY.md](SECURITY.md) to report them privately to NVIDIA.

## License

Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.

NeMoCUA is licensed under the [Apache License 2.0](LICENSE).

Third-party dependencies, notices, attributions, and license texts are documented in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md), [THIRD_PARTY_DEPENDENCIES.csv](THIRD_PARTY_DEPENDENCIES.csv), [THIRD_PARTY_NPM_DEPENDENCIES.csv](THIRD_PARTY_NPM_DEPENDENCIES.csv), and [third_party/licenses](third_party/licenses/README.md).
