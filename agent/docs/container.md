# Agent container build

The same Python package runs locally or in a container, with target services
hosted separately. See [publishing evidence](container-publishing.md) for the
approved base, delivered sources, attribution, and release checks.

## Build

Run these commands from `agent/` in the NeMoCUA repository:

```sh
docker login nvcr.io
docker build -t nemocua-agent:dev .
# To build for an x86-64 deployment from an ARM64 host:
docker build --platform linux/amd64 -t nemocua-agent:dev-amd64 .
docker run --rm nemocua-agent:dev --help
```

The build stage produces the agent wheel from `pyproject.toml` and dependency
wheels from the hashed runtime requirements exported from `uv.lock`.
The runtime installs those wheels without an index connection. It contains Python
3.12 from Ubuntu 24.04, OpenSSH/sshpass command tools, and procps for
process inspection, with Bash as the agent user's login shell. Both `python` and
`python3` resolve to the installed Python 3.12 runtime even when a sandbox terminal
uses only `/usr/bin:/bin` for PATH. These executables are available directly in
container terminals, independently of the terminal tool. Build tools, project tests and local configuration are excluded from the final
runtime. Required third-party sources, notices and compliance build inputs are
retained under `/opt/nemocua/`. `.dockerignore` restricts the build context.
The runtime includes `python3-venv` so task commands can create Python virtual
environments, as they could in the original Python-based image.
The build uses the NVIDIA-managed `24.04` tag. The base tag, APT repositories,
and build-backend ranges can change on later builds; the build does not claim
byte-for-byte reproducibility.
The package capture check rejects changes to reviewed runtime identities.

The entrypoint is `nemocua-agent`, with `--help` as its default argument. There is
no background server, exposed port, Docker socket or bundled target desktop/browser.
Run/resume execute in the foreground and return the normal JSON and exit status.
Use `--init` so orphaned subprocesses are reaped.

Both build and runtime stages derive from the NVIDIA-managed
`nvcr.io/nvidia/base/ubuntu:24.04` image (Ubuntu approval Bug 4960044). The build stage uses a virtual
environment for packaging tools. The runtime installs locked wheels into
`/usr/local/lib/python3.12/dist-packages` with pip's `--break-system-packages`
option; APT-managed Python files stay under `/usr`. Both `python` and `python3`
use Ubuntu's `/usr/bin/python3.12`, including in minimal-PATH terminals.
Aliases under `/usr/local/bin` preserve the absolute Python paths used by
existing relay launchers.

The OpenShell supervisor's documented glibc 2.39 requirement is met by Ubuntu
24.04. Earlier Bookworm builds did not meet that requirement. The outer CLI
adds only its sandbox user/directories and network-isolation utilities to this
installed image. Those OpenShell requirements are not agent orchestration code.

To install the same application artifact locally, export the cached build's wheel:

```sh
docker build --target wheel --output type=local,dest=/tmp/nemocua-wheel .
python -m pip install /tmp/nemocua-wheel/nemocua_agent-*.whl
```

`NEMOCUA_TEST_WHEEL=/tmp/nemocua-wheel/nemocua_agent-0.1.0-py3-none-any.whl`
enables the container test that compares every installed application file to the
exported wheel. Dependency versions are recorded separately; platform-specific
dependency wheels naturally differ between macOS and Linux.

## zlib scan assessment: CVE-2026-85091

This section records the historical Debian-based v0.0.3 image. Its package
versions and findings do not describe images rebuilt from the current Ubuntu
24.04 Dockerfile. New Ubuntu images require their own scan and inventory.

The 2026-10-25 `dt_nspect_container_scan_vulns.csv` report contains two High
findings for one CVE in `ghcr.io/nvidia/nemocua:v0.0.3`:

| Platform | Package | Reported version |
| --- | --- | --- |
| `linux/arm64` | `zlib1g` | `1:1.3.dfsg+really1.3.1-1+b1` |
| `linux/amd64` | `zlib1g` | `1:1.3.dfsg+really1.3.1-1+b1` |

This is a system library from the Debian base image. Python reports zlib runtime
version `1.3.1` on both platforms. The assessment dated 2026-10-26 records image
digests, package versions, library hashes and source comparisons in
[the assessment evidence](../security/cve-2026-85091-assessment.json).
The CSV has no image digests, so these observations identify the tag as resolved
on the assessment date, rather than prove the identity of the original scan artifact.

The source evidence supports a likely affected-version classification error:

- Both installed libraries match the corresponding Debian archive libraries byte
  for byte. The packages were downloaded through authenticated APT indexes.
- The authenticated Debian source has an empty patch series. Its five gzip source
  files match upstream `v1.3.1` byte for byte. `gz_vacate()` is absent from the source.
- Upstream added non-blocking gzip writes and `gz_vacate()` after `v1.3.1`, in
  [commit 81cc0beb](https://github.com/madler/zlib/commit/81cc0bebedd935daeb81b0b6e475d8786b51af3d).
  The older writer treats failed writes as `Z_ERRNO` and rejects subsequent writes
  while that error remains set. It lacks the retry path described in this CVE.

**Both findings remain open.** The
[Debian tracker](https://security-tracker.debian.org/tracker/CVE-2026-85091)
still marks Trixie vulnerable. The affected range is disputed in
[Debian bug 1146895](https://bugs.debian.org/1146895) and the
[upstream discussion](https://github.com/madler/zlib/issues/1310#issuecomment-5979623265).
The listed fixed source version, `1:1.3.dfsg+really1.3.2-4`, is in Debian unstable.
APT checks of Trixie, Trixie updates and Trixie security still return the reported
binary version on both architectures. A normal Trixie package update therefore
does not resolve the scanner finding at this date.

Use the evidence for vendor/scanner affected-range review. Closure requires an
accepted classification correction or a qualified, maintained patched runtime,
with verification for both architectures. This assessment adds no scanner
exception and makes no runtime package change. It does not establish the safety
of all zlib APIs or replace a full exploit-reachability study.

## Pillow scan remediation: 13.0.0

`dt_nspect_container_scan_vulns (1).csv` contains 54 findings for Pillow 12.3.0
in `ghcr.io/nvidia/nemocua:v0.0.3`. Each of its 27 advisories appears once for
ARM64 and once for AMD64. The report rates five advisories Critical and 22 High.

All 27 GitHub-reviewed advisory records include 12.3.0 in their affected range
and list 13.0.0 as fixed. Pillow 13.0.0 is published on PyPI, including Python
3.12 wheels for both Linux platforms. The fixes cover image decoder and encoder
memory errors, memory disclosure, resource exhaustion and Ghostscript argument
injection. Reachability depends on the affected API and input format. The agent
uses Pillow directly in `visual_tools.zoom_screenshot()` to open, crop, resize
and encode image artifacts, so keeping the image library current matters.

`pyproject.toml` now requires `Pillow>=13.0.0,<14`. Its former `<13` bound blocked
the fixed release. Existing screenshot and image APIs need no code changes for
this upgrade. Pillow 13 requires Python 3.11 or newer; the agent uses Python 3.12.

The rebuilt ARM64 and AMD64 images both install Pillow 13.0.0 and pass `pip check`.
PNG, JPEG, GIF, TIFF, WebP and JPEG 2000 encode/decode checks pass on both platforms.
The native ARM64 regression suite ran 644 tests with 43 skips and no failures.
All four screenshot zoom tests also pass under AMD64 emulation. Container checks
pass, with the optional exported-wheel comparison skipped.

[The remediation evidence](../security/pillow-13-assessment.json) lists all 27
advisories, CVE aliases, affected ranges, fixed versions and tested image IDs.
Published release `v0.0.3` still contains Pillow 12.3.0. Publish rebuilt images and
rescan both architectures before closing the 54 findings. This dependency upgrade
does not resolve the separate Debian zlib classification review above.

References: [Pillow 13.0.0 release notes](https://pillow.readthedocs.io/en/stable/releasenotes/13.0.0.html),
[PyPI release](https://pypi.org/project/pillow/13.0.0/), and the individual advisory
links in the evidence file.

## CI builds

The current [GitHub agent workflow](../../.github/workflows/ci-agent.yml) runs
source tests, clean installed-wheel tests, and native AMD64 and ARM64 container
checks. It does not publish images. See the [migration record](repository-migration.md)
for the current release boundary.

## Image publication and signatures

The GitHub agent workflow builds and tests images. Agent image publication,
signing, and signed provenance are separate release steps; no agent publishing
workflow is configured in this repository.

Before distributing an image, qualify both native platforms, preserve the exact
built digest, sign it with the approved key, and verify the signature before
deployment. The trusted public key is retained at `agent/security/cosign.pub`
from the repository root. Docker pull alone does not verify signatures.
Unprefixed version tags belong to CLI releases. A future agent release workflow
must use a distinct agent tag prefix.

## Sandbox terminal

Open Bash directly in a new container or an existing sandbox container:

```sh
docker run --rm -it --entrypoint /bin/bash nemocua-agent:dev
docker exec -it <container-name> /bin/bash --login
```

From that terminal, `python`, `python3`, and Python scripts using
`#!/usr/bin/env python` use the agent's installed interpreter and packages.
`SHELL=/bin/bash` and the `agent` account's login shell select Bash for launchers
that honor those settings. An outer sandbox launcher that creates a different
user or explicitly selects a shell controls that user's default shell; Bash and
Python remain available in this image. Remote target VM terminals use their own
installed software.

## Agent-local tools and task write permissions

`task_command(command, timeout=60)` runs Bash and Python directly in the existing
agent container. It does not create another container or namespace. `local_command`
is retained as an alias with the same restrictions. `local_file` retains its
read/write/list/exists/mkdir interface.

All three resolve relative paths under `/tmp/nemocua-agent-<uid>/<task-key>`.
The executor's trusted task workspace determines the key (including the state
store identity); the model cannot select another task through a tool argument.
`task_command` returns this directory as `cwd`. Files survive subsequent steps
and resume while `/tmp` survives; removing the container's tmpfs removes them.
Existing files in the old state-directory workspace are not automatically moved.

Reads, listing and existence checks may access any path the agent OS user can
read. File creation, writes, truncation, removal and renaming by commands and
subprocesses are limited to the active task directory. `local_file` writes and
mkdir use the same kernel guard in addition to path validation. Symlinks do not
grant write access to their outside targets. Agent state and other tasks remain
readable but cannot be changed by these tools.

Linux AMD64/ARM64 with **Landlock ABI 3+** and `libseccomp.so.2` is required. The
image installs libseccomp. These restrictions need no privileges or relaxed Docker
security options, and never fall back to unrestricted execution. Hosts or outer
sandbox policies that block the required kernel calls cause tool execution to
fail with `task_write_guard_unavailable`; read-only `local_file` operations remain
available. The deployment sandbox still owns network and broader resource policy.

Landlock does not mediate all metadata writes. The command guard therefore denies
chmod/chown, explicit timestamp changes, xattr changes and device ioctls, including
inside the task directory. Run scripts with `bash script.sh` or `python script.py`.
Shell-created files, directories and normal content operations remain supported.
Commands have a timeout (maximum one hour), a 1 MiB output limit per stream, and
process-group cleanup. These are restrictions on the tools' child processes;
ordinary `docker exec` sessions and the orchestrator itself are not restricted by
the tool guard.

CI's installed suite invokes the real tools to verify task-specific writes,
reads outside the task, cross-task write denial, traversal and symlink denial,
Python/subprocess inheritance, metadata denial, timeout and output limits. These
checks run on the CI runner's native architecture without a model or target VM.

## Configuration and persistent state

Prepare a TOML file using the [configuration example](task-2/config.example.toml),
with model and service endpoints reachable from the container. Keep it outside
the checkout. `localhost` inside the container refers to the container itself.
Supply credentials at runtime, never as build arguments or Dockerfile environment
values. The commands below forward already-set credential environment variables.

```sh
docker volume create nemocua-state
docker run --rm --init --read-only --tmpfs /tmp \
  --mount type=bind,src=/absolute/path/agent.toml,dst=/config/agent.toml,readonly \
  --mount type=volume,src=nemocua-state,dst=/var/lib/nemocua \
  -e NEMOCUA_AGENT_MODELS__DEFAULT__API_KEY \
  -e NEMOCUA_AGENT_SERVICES__AUTH_TOKEN \
  nemocua-agent:dev --config /config/agent.toml run \
  --task-id example --query "Your objective and constraints" --mode sequential
```

Repeat the same mounts and environment for subsequent `status`, `respond`,
`resume`, `pause` or `stop` commands. For example, replace the final command with:

```sh
--config /config/agent.toml status --task-id example
--config /config/agent.toml respond --task-id example --request-id REQUEST_ID --decision approve
--config /config/agent.toml resume --task-id example
```

The runtime uses UID/GID **10001** and defaults `NEMOCUA_AGENT_STATE_DIR` to
`/var/lib/nemocua`. A new named volume inherits that directory's ownership. Linux
bind mounts must already be writable by UID 10001; the image does not run a root
ownership-fixing entrypoint. Keep the same mount path across replacements because
saved artifact paths are absolute. Task state, artifacts, workspace files and
SQLite ownership locks persist in this directory. Removing a container preserves
the named volume; deleting the volume deletes its state. One execution owner is
allowed per state directory; concurrent status/respond/control commands use it too.

Mount configured CA certificates read-only at their configured container paths.
VM artifact transfers use the protected host relay. The host owns SSH credentials
and host-key verification; these files stay outside the agent container. See
[host VM transfers](host-vm-transfer.md) for configuration and tool arguments.

## Validation

Build the image first, then run the opt-in container tests from the host:

```sh
NEMOCUA_CONTAINER_IMAGE=nemocua-agent:dev \
  python -m unittest discover -s tests -p test_container.py -v
```

These checks exercise non-root/read-only execution, installed package location,
Bash terminals, Python on the system PATH, configuration redaction/errors, and durable human requests/responses across
removed and replaced containers. They need Docker but no model or target VM.

The installed regression suite can also run inside the image without putting tests
in its layers:

```sh
docker run --rm --init --read-only --tmpfs /tmp \
  -e NEMOCUA_TEST_INSTALLED=1 \
  --mount type=bind,src="$PWD/tests",dst=/verification/tests,readonly \
  --entrypoint python nemocua-agent:dev \
  -I -B -m unittest discover -s /verification/tests -v
```

Legacy comparisons additionally require a read-only legacy checkout mounted at
`/legacy` and `-e NEMOCUA_LEGACY_ROOT=/legacy`. Native tests remain opt-in and require
an explicitly assigned target and model credentials. Build success alone does not
qualify Windows targets, outer-CLI sandbox launches, or crash recovery.

Historical draft validation on 2026-09-15 (Bookworm, before the OpenShell integration;
see Step 08 for the Trixie candidate):

- Both Linux ARM64 and AMD64 images built successfully; AMD64 ran under emulation.
- Each image passed 198 installed regression checks, including enabled NVLumina
  comparisons; 15 checks were skipped (12 native, two host-driven container checks,
  and the separate outer-CLI binary test).
- Both images separately passed the two host-driven container checks above.
- On ARM64, three real-model/Ubuntu-VM tests passed with a new container for every
  command: browser-session approval/continuation, clarification/approval/denial,
  and pause/resume during a terminal command. Independent VM reads confirmed no
  denied writes or duplicate appends. The outer-CLI stop test was not run here.
- Dependency consistency (`pip check`), Python lint and whitespace checks passed.

The first suite exposed missing `ps`; procps is now included and cancellation
checks passed. The installed-package test also now recognizes an already read-only,
root-owned installation instead of attempting to chmod it as the runtime user.
Runtime credentials and CA/configuration were supplied externally. Temporary state
volumes were archived outside the repo and removed after the live tests.
Known service qualification issues remain documented in [Step 05](task-5/README.md);
this draft does not claim to fix them or qualify other target operating systems.
