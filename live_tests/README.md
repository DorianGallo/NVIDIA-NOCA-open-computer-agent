# Live end-to-end tests

The separate [platform verifier](verification/README.md) checks native CLI behavior and packaged installation without Docker or desktop services. It generates evidence for the five host profiles and keeps unexecuted live capabilities visible.

Inference verification has two stages. The native verifier runs credential-free router contracts for OpenAI-compatible, Anthropic Messages, and local providers. Real endpoint/model checks remain a trusted live task: qualify all three providers on the reference Linux host, then smoke-test the selected provider through `inference.local` on each supported host. The router's synthetic `nemocua/_probe` response proves the sandbox path reaches the router; it does not prove an upstream provider works.

These tests exercise real Docker, OpenShell, router, and sandbox resources. They are intentionally separate from `go test ./...` because they require host services, network access, registry credentials, and destructive cleanup.

## Managed gateway lifecycle

[`managed_gateway_e2e.sh`](managed_gateway_e2e.sh) validates:

- building and optionally testing the current checkout;
- creation, idempotent start, status, info, stop, and restart of the single managed gateway;
- the pinned OpenShell `v0.0.106` version and manifest-recorded CLI hash;
- rejection of an external name by `nemocua gateway select`;
- manifest scoping while an unreachable decoy registration is active and hostile `OPENSHELL_GATEWAY`, `OPENSHELL_GATEWAY_ENDPOINT`, and `OPENSHELL_WORKSPACE` values are set;
- sandbox creation with structured identity readback and both installation ownership labels;
- discovery of the generated sandbox name from `sandbox list`;
- sandbox list, status, info, parser editing, MCP synchronization, and task-list scoped runtime paths;
- router provider/route configuration, startup, health, OpenShell configuration, and the sandbox-to-`inference.local` probe;
- individual record-scoped destruction of a second sandbox;
- destruction of a stopped gateway, including restart, deletion of the remaining sandbox, local registry clearing, exact registration removal, and pinned-cache retention.

The test deliberately does **not** link a VM. Consequently it does not run VM link/unlink, persisted task execution, or Lite `task send`/`task view` flows.

## Gateway persistence canary

[`cmd/gateway_persistence_live_test.go`](../cmd/gateway_persistence_live_test.go) is a separate, opt-in canary for the restart behavior that `managed_gateway_e2e.sh` does not cover. It creates a sandbox, stops and restarts its gateway, waits beyond OpenShell's 300-second orphan grace period, and confirms that the same OpenShell object and Docker container remain ready. It also verifies that exactly one process holds the gateway database.

The canary requires `lsof`, a running Docker daemon exposed through an absolute Unix `DOCKER_HOST`, and a pre-pulled `nemocua/agent:latest` image. For example, with Colima:

```bash
export DOCKER_HOST="unix://$HOME/.colima/default/docker.sock"
mkdir -p "$HOME/.cache/nemocua-live-tests"

# The AWS-mode canary expects this local image name. Pull the same GHCR image
# used by normal sandbox creation, then add the expected local alias:
docker pull ghcr.io/nvidia/nemocua:latest
docker tag ghcr.io/nvidia/nemocua:latest nemocua/agent:latest
docker image inspect nemocua/agent:latest

TMPDIR="$HOME/.cache/nemocua-live-tests" \
  NEMOCUA_LIVE_PERSISTENCE_CANARY=1 AWS_ENV=1 \
  go test -tags live ./cmd \
  -run '^TestLiveGatewayRestartPreservesSandbox$' -v -timeout 12m
```

Use the Unix socket for your own Docker daemon if it differs from the Colima example. With Colima, `TMPDIR` must be under a host directory shared into the VM (the home directory is shared by default); macOS's default `/private/var/folders/...` temporary directory is not shared, so Docker would see the OpenShell supervisor executable as an empty directory and fail to start the sandbox. The test creates its temporary `HOME` beneath `TMPDIR`, and its cleanup destroys only the gateway and sandbox created under that isolated home. The canary takes at least five minutes because the grace-period wait is intentional. It is skipped unless `NEMOCUA_LIVE_PERSISTENCE_CANARY=1` is set.

## Safety requirements

The test exits before mutation if it finds any of the following:

- an existing managed gateway manifest;
- a tracked sandbox in `~/.nemocua/sandboxes.yaml`;
- a live NeMoCUA router process.

You must explicitly acknowledge destructive cleanup:

```bash
NEMOCUA_E2E_DESTROY_ALL=YES ./live_tests/managed_gateway_e2e.sh
```

The script creates two sandboxes. It destroys one individually, then stops and destroys the managed gateway. Gateway destroy permanently deletes the remaining sandbox.

## Prerequisites

- Bash
- a running Docker daemon
- Go
- `jq`
- `curl`
- `python3`
- network access to the pinned OpenShell release and sandbox image sources
- credentials/access for the NVLumina sandbox registry token endpoint

Run from anywhere inside the checkout; the script resolves the repository from its own location. Override it only when necessary:

```bash
REPO=/path/to/lumina-cli \
NEMOCUA_E2E_DESTROY_ALL=YES \
./live_tests/managed_gateway_e2e.sh
```

## Options

Skip the repository unit tests and lint phase while retaining all live checks:

```bash
RUN_CODE_TESTS=0 \
NEMOCUA_E2E_DESTROY_ALL=YES \
./live_tests/managed_gateway_e2e.sh
```

Include the interactive managed-log TUI smoke test. This additionally requires `expect`:

```bash
RUN_TUI_LOG_SMOKE=1 \
NEMOCUA_E2E_DESTROY_ALL=YES \
./live_tests/managed_gateway_e2e.sh
```

If `golangci-lint` is not installed, the script reports that lint was skipped. All live checks still run.

## State preservation and cleanup

Before testing, the script backs up these files when present:

- `~/.nemocua/router.yaml`
- `~/.nemocua/router.log`
- `~/.nemocua/mcp/servers.yaml`
- `~/.nemocua/sandboxes.yaml`

An exit trap stops the test router, destroys the gateway and its sandboxes, removes the decoy OpenShell registration, restores the previous active registration when possible, and restores the backed-up files. Installation identity files are removed only when the test created them and no managed gateway remains.

The following caches intentionally remain:

- `~/.nemocua/openshell/v0.0.106/`, because gateway destroy promises to retain the pinned binary cache;
- pulled Docker image layers;
- extracted sandbox package caches.

If automatic cleanup reports a warning, inspect the retained manifest before taking action:

```bash
cat ~/.nemocua/openshell/gateway/manifest.yaml
go run . gateway status 2>/dev/null || true
```

Use a freshly built CLI from the checkout to finish cleanup:

```bash
go run . gateway destroy --yes
```
