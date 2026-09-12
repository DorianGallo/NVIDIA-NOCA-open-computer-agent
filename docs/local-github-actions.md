# Run GitHub Actions locally with act

[`act`](https://github.com/nektos/act) runs the repository's GitHub Actions jobs in Docker containers. The checked-in `.actrc` selects `.github/workflows/ci.yml` and a runner image with the tools needed by the Go and documentation jobs.

## Prerequisites

- Docker Engine, Docker Desktop, Colima, or another Docker-compatible daemon.
- `act` 0.2.89 or newer.
- At least 4 CPUs and 4 GB of memory available to the Docker VM. The Docusaurus production build can fail or stall with a smaller limit.

On macOS with Homebrew and Colima:

```bash
brew install act colima docker
colima start --cpu 4 --memory 4
```

Verify the setup:

```bash
act --version
docker info
```

## Run CI

From the repository root:

```bash
# List the jobs act finds.
act --list

# Validate planning without running containers.
act pull_request --dryrun

# Run the shared Go checks and documentation jobs.
act pull_request --job go
act pull_request --job docs

# List the platform matrix without running it.
python3 live_tests/verification/verify.py matrix

# List the OpenAI, Anthropic, and local inference qualification axis.
python3 live_tests/verification/verify.py providers
```

The first run may download the runner image, action implementations, Go toolchain, and Node dependencies. Native unit tests now run in the `native` matrix; `--job go` runs shared vet/build/lint/vulnerability checks. Run `go test ./...` locally or use the [platform verifier](../live_tests/verification/README.md) for native tests and packaged installation together. Running the complete new matrix through `act` does not supply native macOS or WSL environments.

## Architecture behavior

The repository intentionally does not set `--container-architecture` in `.actrc`. Docker therefore runs the CI container using the host VM's native architecture: arm64 with an arm64 Colima/Docker VM on Apple Silicon, and amd64 on an amd64 host. Hosted native verification separately selects Ubuntu amd64/arm64 and macOS arm64/Intel from the profile manifest. It checks the observed OS/CPU before running tests.

To explicitly try the amd64 container on an arm64 host:

```bash
act pull_request --container-architecture linux/amd64
```

That mode uses emulation and may be slower or fail in toolchains that do not behave reliably under emulation. Use the default native mode for routine local CI and GitHub Actions for the authoritative hosted amd64 result.

## Secrets and event data

The current CI workflow does not require secrets. The [trusted live-inference guide](live-inference-ci.md) defines how a separate workflow should obtain protected OpenAI and Anthropic environment secrets and reach a keyless local provider. If a future workflow is exercised through `act`, keep local values in `.act.secrets`, `.act.vars`, or `.act.event.json`; these files are ignored by Git. Never commit credentials.

```bash
act pull_request --secret-file .act.secrets
```

Local `act` success is a fast compatibility check, not a replacement for GitHub's required status checks.

## Release builds

Release packaging is defined in `.github/workflows/release.yml` and runs only on GitHub when a release is published. CLI tags must match `vX.Y.Z` or `vX.Y.Z-dev-vN`; service release tags such as `services-v0.0.66-dev-v35` skip the CLI build jobs.

The build matrix uses the repository's self-hosted Linux runners:

- amd64 targets use `[self-hosted, Linux, X64, amd64]` on `nemocua-lnx-amd64`;
- arm64 targets use `[self-hosted, Linux, ARM64]` on `nemocua-lnx-arm64`.

Each native architecture runner builds both its Linux and macOS target with `CGO_ENABLED=0`. The workflow uploads four `nemocua_<version>_<os>_<arch>.tar.gz` archives and a shared `checksums.txt` to the published GitHub Release. The self-hosted release workflow is intentionally outside `.actrc`; local `act` remains scoped to the non-publishing CI workflow.
