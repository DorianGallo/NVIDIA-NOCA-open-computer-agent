# nemocua-agent

The agent source lives in `agent/` in the
[NVIDIA/NemoCUA repository](https://github.com/NVIDIA/NemoCUA/tree/main/agent).
Run the commands below from `agent/`. See the
[container publication guide](docs/container-publishing.md) for CI and release scope.

NeMoCUA's standalone agent follows the [native agent architecture](docs/architecture.md).

The package provides CLI/configuration validation and a Pydantic AI step executor
with computer, browser and terminal service tools, plus a local SQLite store.
The default computer profile uses the computer controller with
state-bound actions and accessibility observations. See the [computer controller
guide](../controllers/docs/computer.md) for its request and execution semantics.
`run` connects planning and execution; `list`, `status`, `result` and `events` inspect
persisted tasks, and `replan` queues new context. `respond` records input for
suspended tasks; `resume` continues execution and reconciles interrupted work; `pause` and `stop` acknowledge settled work. See the
[execution and recovery guide](docs/architecture.md) and
[task protocol](../docs/cli-protocol-spec.md).

Prediction limits and readable model/tool events: [budgets and audit traces](docs/budgets-and-audit.md).

MCP registration, local BM25 search and deferred tool loading: [MCP discovery](docs/mcp.md).

Linux saved credential references, runtime delivery, and migration: [credential storage](docs/credential-storage.md).

VM file transfers through the host relay: [host VM transfers](docs/host-vm-transfer.md).

Model-free direct service requests (`lite-start`, `lite-request`, `lite-view`, ...): [Lite mode](docs/lite.md).

Deployment and release validation: [container publishing](docs/container-publishing.md).

Requires Python 3.12 or newer. See the [container build and run instructions](docs/container.md)
for the same package installed in a non-root agent image.

The container uses Ubuntu 24.04 with Ubuntu's Python 3.12 and glibc 2.39.

```sh
uv sync --locked --no-dev
uv run --frozen --no-dev nemocua-agent --help
uv run --frozen --no-dev python -m nemocua_agent --help
uv run --frozen --no-dev nemocua-agent config
```

Use `nemocua-agent config` to inspect configuration and `config --check` to validate
execution settings. The [configuration models](src/nemocua_agent/config.py) define
accepted TOML fields and defaults; see [architecture](docs/architecture.md#configuration-and-development).

Development checks:

```sh
uv sync --locked --extra test
uv run --frozen --extra test python -m unittest discover -s tests -v
```

Use Python 3.12 and uv 0.12.7 to match CI. `uv.lock` pins the runtime and test
dependencies independently of the Go CLI and documentation website. To install
the package without uv, run `python -m pip install .` in a separate virtual
environment; that command resolves the ranges in `pyproject.toml`.

The tests use no model account, target service, Docker daemon or enterprise credentials.
MCP tests start deterministic local fixture servers.
Installed-wheel checks are described in the [container guide](docs/container.md).

When launched inside OpenShell, set `OPENSHELL=true` on the agent process. The
local command guard retains task-specific Landlock write restrictions and delegates
syscall filtering to OpenShell, which forbids installing another seccomp filter.
Only the exact value `true` enables this mode; standalone behavior is unchanged.
This mode delegates descriptor-receive/ioctl restrictions to OpenShell. Linux
commands use a subreaper supervisor to clean up descendants after completion,
timeout, cancellation, or agent exit, including descendants that create a new
session. Use this mode only with the trusted OpenShell launcher; task directories
are not equivalent to separate sandboxes. Set the flag for each run/resume process.

## Licenses and build attestations

NVIDIA-authored agent code uses [Apache-2.0](LICENSE), with the retained
[NOTICE](NOTICE). [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) describes
dependency notices and the supplemental texts included in the wheel.
The [license and attestation audit](docs/license-audit.md) records header coverage, attribution
checks, and the current limits of release signing and attestations.

```sh
python scripts/check-licenses.py
uv build --wheel
python scripts/check-licenses.py --wheel dist/nemocua_agent-0.1.0-py3-none-any.whl
```

## External materials

NOTICE AND DISCLAIMER: This software automatically retrieves, accesses or interacts with external materials.  Those retrieved materials are not distributed with this software and are governed solely by separate terms, conditions and licenses.  You are solely responsible for finding, reviewing and complying with all applicable terms, conditions, and licenses, and for verifying the security, integrity and suitability of any retrieved materials for your specific use case. This software is provided "AS IS", without warranty of any kind. The author makes no representations or warranties regarding any retrieved materials, and assumes no liability for any losses, damages, liabilities or legal consequences from your use or inability to use this software or any retrieved materials. Use this software and the retrieved materials at your own risk.


The image build pulls [NVIDIA-managed Ubuntu 24.04](https://catalog.ngc.nvidia.com/)
from `nvcr.io/nvidia/base/ubuntu:24.04`. Agent tasks access the model providers,
MCP servers, and target services selected in configuration; models and their
weights are not bundled. See [container publishing evidence](docs/container-publishing.md)
for source delivery and [GPL/LGPL usage](compliance/COPYLEFT_USAGE.md) for process
and linking details.
