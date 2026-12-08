# NVIDIA Open Computer Agent (NOCA)

## When to use NOCA

NOCA is an experimental toolkit for researchers studying the behavior and security of AI agents operating desktop applications, browsers, and terminals. Use it to run a task on an isolated target machine, configure the models used for planning and execution, and inspect the recorded actions and outcome.

NOCA provides the agent and tools to configure, run, and inspect experiments. [NVIDIA OpenShell](https://github.com/NVIDIA/OpenShell) provides the sandbox the agent runs in, with runtime controls for filesystem and network access. The target machine is separate from the agent sandbox; its controllers act through the target user's session.

Start with the [single-task quickstart](hosted_docs/docs/quickstart/index.mdx) to capture and describe a desktop, then inspect the result and saved execution events. The guide includes the task prompt, starting environment, model configuration, and success checks. For an application task, see the [photo colour-grading example](#repeat-a-photo-colour-grading-task).

The project is named **NVIDIA Open Computer Agent (NOCA)**. During the rename, the repository remains `NVIDIA/NemoCUA`, the CLI command is `nemocua`, and package and image names may still use `nemocua`.

[![License](https://img.shields.io/badge/License-Apache_2.0-blue)](LICENSE)
[![Security Policy](https://img.shields.io/badge/Security-Report%20a%20Vulnerability-red)](SECURITY.md)

## Research focus

- **Planning and execution:** investigate how agents turn natural-language goals into actions across graphical applications, browsers, and shells.
- **Model configurations:** compare planning and execution models while recording the configuration and starting conditions for each run. Planning and final assessment currently share the planner model configuration.
- **Task analysis:** inspect recorded actions, intermediate state, and outcomes to study agent behavior and failure cases.
- **Safety and security research:** inspect tool approvals and execution records, and study the boundary between the sandboxed agent and the target it controls. A completed task or a saved trace alone does not establish that security boundaries held.

The code, setup guides, and example runs support experimentation and evaluation. See the [architecture overview](docs/architecture.md) for the execution model and [agent architecture](agent/docs/architecture.md) for approvals and evidence-backed assessment.

## What is in this repository

| Component | What it does | Start here |
| --- | --- | --- |
| **CLI** (Go) | Creates and manages VMs and agent sandboxes, routes model requests, and starts and monitors tasks. | [CLI documentation](docs/cli/README.md) |
| **Agent** (Python) | Experimental planning, tool execution and result assessment with computer, browser and terminal tools. Runs inside an [OpenShell](https://github.com/NVIDIA/OpenShell) sandbox. | [`agent/`](agent/) and [agent documentation](agent/docs/README.md) |
| **VM services** | HTTPS services on the target machine that let the agent control its screen, browser and terminal. Published as GitHub release archives and installed by the CLI. | [VM usage](docs/cli/README.md#vm-usage) |
| **Documentation site** | Setup guides, architecture notes and CLI reference, built with Fern from `hosted_docs/`. | [`hosted_docs/`](hosted_docs/README.md) |

## How it works

![NOCA architecture: the operator drives the CLI, which creates an OpenShell sandbox running the agent, which controls the target VM through HTTPS tool services](docs/architecture.svg)

1. You or your automation run CLI commands. The CLI provisions a target VM (Multipass, or your own machine over SSH) and starts the computer, browser and terminal services on it.
2. The CLI creates an OpenShell sandbox from the agent image and links it to the VM.
3. The agent in the sandbox calls the VM's services over HTTPS and asks the model endpoint you configured what to do next. The CLI's router keeps provider credentials out of the sandbox.
4. Task state and execution events are saved for inspection. You can read logs, respond to input requests, review tool approvals and control task execution through the CLI.

See the [architecture overview](docs/architecture.md) and the [agent architecture](agent/docs/architecture.md) for details.

## Run an experiment

Follow the [single-task quickstart](hosted_docs/docs/quickstart/index.mdx) for the complete sequence: install the CLI, start the gateway, configure model endpoints, create and link an Ubuntu target, run one task, inspect its result and events, and clean up.

Configure inference **before** starting the task. The quickstart uses NVIDIA Endpoints with a planning model and a vision-capable general model; it explains which model IDs and credentials you need. For other endpoints, see [model router setup](docs/cli/README.md#model-router-clean-start).

The first task asks the agent to take a screenshot and describe the desktop without changing applications or files. A successful run reports `state: completed` (native `status: succeeded`), returns a desktop description, and saves a screenshot observation or artifact reference. Inspect the result alongside the recorded events, rather than relying on task status alone.

See [Verify the saved result](hosted_docs/docs/quickstart/index.mdx#6-verify-the-saved-result) for the inspection commands. Keep the target environment, prompt, model configuration, and task evidence with any results you share.

### Repeat a photo colour-grading task

The [GIMP colour-grading demo](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/gimp-color-grade/README.md) supplies an existing task you can run and inspect. The agent uses an original/edited reference pair to apply the same style to another photo and saves `IMG_7318_edited.jpg` in `~/Pictures`.

The runnable demos are currently proposed in [PR #42](https://github.com/NVIDIA/NemoCUA/pull/42). The links below point to that revision; its files are not yet on `main`. Follow its [shared setup](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/README.md#before-you-start) and model requirements before the demo's run commands.

| Experiment detail | Existing material |
| --- | --- |
| Task prompt | The exact request is in [`prompt.txt`](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/gimp-color-grade/prompt.txt). |
| Starting environment | A Multipass target with GIMP, Darktable, and three input photos. [`setup.sh`](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/gimp-color-grade/setup.sh) prepares the VM; the [demo prerequisites](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/gimp-color-grade/README.md#before-you-run) cover access to the gated OSWorld-V2 inputs. |
| Model configuration | The [shared model settings](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/README.md#model-settings) describe the recorded Opus 5.5 configuration and differences from CLI defaults. Use an endpoint available to your account and record the actual model IDs and settings. |
| Run and reset | Follow [Run it](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/gimp-color-grade/README.md#run-it). To repeat, use the shared guide's [reset instructions](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/README.md#when-a-run-is-waiting-for-you) and a new task ID. |
| Success checks | [What you should see](https://github.com/NVIDIA/NemoCUA/blob/80034a6a5331ad31cf63062fb286019ddcca2973/examples/demos/gimp-color-grade/README.md#what-you-should-see) names the output file and reference image. Inspect the saved photo and compare its warmth, contrast, and saturation with the reference. The runnable demo has no automated grader. |

For a model-comparison experiment, repeat the same task from the same prepared starting state with two planning models, keeping the execution model, prompt, inputs, and approval settings fixed. Planning and final assessment currently share a model configuration, so changing the planner changes the assessor too. Compare the saved photos against the same reference as well as inspecting each agent's assessment and recorded actions. See [model configuration](agent/docs/configuration.md#models) and [router configuration](hosted_docs/docs/docs/inference.mdx#routes-and-api-support) for the existing controls. Record any other differences between runs; identical inputs do not guarantee identical model behavior.

### Inspect a recorded run

A real OSWorld 2.1 run of the same colour-grading task is available in the [NOCA traces dataset](https://huggingface.co/datasets/ssam12345/OSWorld-NOCA-Traces). Task `061` in run `weekly-2.1-full-20261119T234636Z-c15bb5c` used agent revision `c15bb5c`. This is a recorded benchmark run, not output from the quickstart or a run of the current release. Dataset access is currently restricted.

At prediction 7, the [trajectory](https://huggingface.co/datasets/ssam12345/OSWorld-NOCA-Traces/blob/main/osworld-v2/weekly-2.1-full-20261119T234636Z-c15bb5c/runs-a1/061-a1/20261120T090812549453Z/tasks/061/runs/20261120T090812801659Z/tasks/061/traj.jsonl) records a terminal action that saves the edited photo and checks the file. Selected output from that action, which returned code `0`:

```text
-rw-r--r-- 1 user user 8640099 Nov 20 17:14 IMG_7318_edited.jpg
JPEG (6048, 8064) RGB 596
```

Selected fields from the same run's [summary](https://huggingface.co/datasets/ssam12345/OSWorld-NOCA-Traces/blob/main/osworld-v2/weekly-2.1-full-20261119T234636Z-c15bb5c/runs-a1/061-a1/20261120T090812549453Z/tasks/061/runs/20261120T090812801659Z/tasks/061/summary.json):

```json
{
  "score": 1.0,
  "predictions": 25,
  "agent_status": "succeeded",
  "terminal_commands": 7,
  "used_requests": 27
}
```

The trace connects the saved file to an executed action, while the summary records the agent status, request counts, and benchmark score. The file check alone does not establish that the colour grade is correct. The benchmark score is separate from the agent's own assessment and is not a security evaluation. This run used terminal operations as well as desktop interactions; it was not a GUI-only run. For current runs, inspect [task events](agent/docs/guides/budgets-and-audit.md#audit-traces) alongside the result and saved artifacts.

## The agent

The agent is a Python package in [`agent/`](agent/), built on [Pydantic AI](https://ai.pydantic.dev). It is published as the container image `ghcr.io/nvidia/nemocua`, which the CLI pulls and verifies when it creates a sandbox.

- **Agent roles:** a planner proposes steps, executors act through computer, browser or terminal tools, and an assessor evaluates results against task requirements.
- **Approvals and feedback:** configurable tool approvals and input requests let a researcher inspect actions and provide feedback during a run.
- **Model configuration:** planning and execution roles can use different OpenAI-compatible endpoints. The assessor uses the planner model configuration. No model weights are bundled.
- **Tool access:** connect tools from [MCP servers](agent/docs/guides/mcp.md), or send direct controller requests without a model in [Lite mode](agent/docs/guides/lite.md).

To run the agent on its own, follow the [agent README](agent/README.md).

## Example experiments

Start with the [single-task quickstart](hosted_docs/docs/quickstart/index.mdx) for a runnable prompt, setup, and success checks. The recordings below illustrate more complex tasks; they are individual demonstrations, not benchmark results.

Each recording shows an individual NOCA run, sped up to about three minutes with the steps captioned on screen. Results depend on the configured model, task and target environment.

### Find where a photo was taken

From a single street photo, the agent reads the signs, matches the scene in Google Street View and returns the coordinates.

https://github.com/user-attachments/assets/8cd154a8-71b7-4f92-9f50-07876b8655f0

### Book a train trip for two

It plans a multi-leg rail journey on a booking site while following the traveler's constraints on dates, transfers and cost.

https://github.com/user-attachments/assets/da739ef7-cf95-408b-bf85-b91bb732b55d

### Rebuild a 3D part from a video

It watches a reference video of a CAD session, then reproduces the part in SolveSpace and saves it.

https://github.com/user-attachments/assets/bb4b1d4b-ee4a-4f1d-8ef5-3a388094662e

### Resolve co-author comments in Overleaf

It works through review comments in a shared LaTeX project while other authors are editing.

https://github.com/user-attachments/assets/39b2c3c6-46de-4866-8d55-f90cdb7512fe

### Fix a heart-rate monitor circuit board

In KiCad, it adds the missing analog front-end chip, wires it into the schematic and routes the copper on the board.

https://github.com/user-attachments/assets/2b87ab4d-2849-4391-a2aa-ca0aa6e4cf0b

### Run tasks in parallel

After running and inspecting a single task, use the [CLI documentation](docs/cli/README.md) to manage additional target machines and sandboxes. This recording shows eight VMs, eight sandboxes, and eight tasks running in parallel, scripted from one terminal.

https://github.com/user-attachments/assets/d6643463-1858-4f4f-a8e6-17afe879b778

## Documentation

| Topic | Where |
| --- | --- |
| CLI commands, configuration, sandboxes and VMs | [CLI documentation](docs/cli/README.md) |
| Agent install, configuration and architecture | [Agent documentation](agent/docs/README.md) |
| CLI architecture and task protocol | [Architecture](docs/architecture.md), [CLI protocol](docs/cli-protocol-spec.md) |
| MCP servers in sandboxes | [MCP support](docs/mcp-support.md) |
| Signed agent images | [Signed agent](docs/signed-agent.md) |
| Credential storage, SSH and file transfer | [Credential storage](docs/credential-storage.md), [SSH transport](docs/ssh-transport.md), [VM transfer](docs/vm-transfer.md) |
| Dev container and local CI | [Dev container](docs/dev-container.md), [Local GitHub Actions](docs/local-github-actions.md) |

## Community

- **Bugs and feature requests:** [GitHub Issues](https://github.com/NVIDIA/NemoCUA/issues). See [SUPPORT.md](SUPPORT.md) for what we can help with.
- **Security vulnerabilities:** follow [SECURITY.md](SECURITY.md). Do not open a public issue.
- **Contributing, conduct and governance:** [CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md), [GOVERNANCE.md](GOVERNANCE.md) and [MAINTAINERS.md](MAINTAINERS.md).

## License

Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.

NVIDIA-authored project code is licensed under the Apache License 2.0; see [LICENSE](LICENSE). Third-party components retain their own license terms.

| Source or collection | Component | License terms | License and notice files |
| --- | --- | --- | --- |
| [`agent/`](agent/) | NOCA Python agent source | Apache-2.0 for NVIDIA-authored code; dependencies retain their own terms | [`agent/LICENSE`](agent/LICENSE), [`agent/NOTICE`](agent/NOTICE), and [agent dependency scope](THIRD_PARTY_NOTICES.md#agent-source) |
| [`internal/vmdashboard/assets/vendor/novnc/`](internal/vmdashboard/assets/vendor/novnc/) | noVNC 1.6.0 and incorporated DES code | MPL-2.0, BSD-2-Clause, and BSD-3-Clause | [`LICENSE.txt`](internal/vmdashboard/assets/vendor/novnc/LICENSE.txt), [`LICENSE.MPL-2.0`](internal/vmdashboard/assets/vendor/novnc/docs/LICENSE.MPL-2.0), [`LICENSE.BSD-2-Clause`](internal/vmdashboard/assets/vendor/novnc/docs/LICENSE.BSD-2-Clause), [`LICENSE.BSD-3-Clause`](internal/vmdashboard/assets/vendor/novnc/docs/LICENSE.BSD-3-Clause), and retained copies under [`third_party/licenses/vendor/noVNC/`](third_party/licenses/vendor/noVNC/) |
| [`internal/vmdashboard/assets/vendor/novnc/lib/vendor/pako/`](internal/vmdashboard/assets/vendor/novnc/lib/vendor/pako/) | pako | MIT | [`internal/vmdashboard/assets/vendor/novnc/lib/vendor/pako/LICENSE`](internal/vmdashboard/assets/vendor/novnc/lib/vendor/pako/LICENSE) and retained copy [`third_party/licenses/vendor/noVNC/LICENSE.pako-MIT`](third_party/licenses/vendor/noVNC/LICENSE.pako-MIT) |
| Generated noVNC bundle | Babel helpers | MIT | [`internal/vmdashboard/assets/vendor/novnc/licenses/babel/LICENSE`](internal/vmdashboard/assets/vendor/novnc/licenses/babel/LICENSE) and retained copy [`third_party/licenses/vendor/babel/LICENSE`](third_party/licenses/vendor/babel/LICENSE) |
| Generated noVNC bundle | regenerator-runtime | MIT | [`internal/vmdashboard/assets/vendor/novnc/licenses/regenerator-runtime/LICENSE`](internal/vmdashboard/assets/vendor/novnc/licenses/regenerator-runtime/LICENSE) and retained copy [`third_party/licenses/vendor/regenerator-runtime/LICENSE`](third_party/licenses/vendor/regenerator-runtime/LICENSE) |
| [`third_party/licenses/go-stdlib/go1.26.11/`](third_party/licenses/go-stdlib/go1.26.11/) | Go 1.26.11 runtime and standard library | BSD-3-Clause and additional permissive notices | [`LICENSE`](third_party/licenses/go-stdlib/go1.26.11/LICENSE), [`PATENTS`](third_party/licenses/go-stdlib/go1.26.11/PATENTS), and [`THIRD_PARTY_NOTICES`](third_party/licenses/go-stdlib/go1.26.11/THIRD_PARTY_NOTICES) |
| [`third_party/licenses/go/`](third_party/licenses/go/) | Versioned Go modules listed in [`THIRD_PARTY_DEPENDENCIES.csv`](THIRD_PARTY_DEPENDENCIES.csv) | Per component: MIT, BSD-2-Clause, BSD-3-Clause, or Apache-2.0 | Retained `LICENSE`, `LICENSE.txt`, `NOTICE`, `PATENTS`, and license-declaration `README.md` files in the versioned module directories |
| [`third_party/licenses/npm/`](third_party/licenses/npm/) | `eval`, `format`, `khroma`, `require-like`, minimatch, and its matcher and brace-expansion dependencies | MIT and BlueOak-1.0.0, per component | Retained upstream license files or README declarations in each versioned package directory |
| [Shared package licenses](third_party/licenses/README.md) | Python, Rust, native, and Ubuntu package notices used by the controllers and agent image | Per-component terms, including GPL/LGPL, runtime exceptions, and Microsoft runtime terms | [Combined summary](third_party/licenses/SUMMARY.csv), retained notices grouped by package/version, and source provenance |
| [Artifact inventories](third_party/inventories/README.md) | Inspected controller archives and Ubuntu 24.04 agent image additions | Component and platform scope is recorded for each artifact | Archive/image identities, original source and member paths, source-delivery records, and open review items |

See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for attribution and distribution scope, [third_party/licenses/README.md](third_party/licenses/README.md) for the retained-license index, and [THIRD_PARTY_NPM_DEPENDENCIES.csv](THIRD_PARTY_NPM_DEPENDENCIES.csv) for the complete documentation dependency inventory. Public-release preparation is tracked in [OPEN_SOURCE_CHECKLIST.md](OPEN_SOURCE_CHECKLIST.md).

## External materials

NOTICE AND DISCLAIMER: This software automatically retrieves, accesses or interacts with external materials.  Those retrieved materials are not distributed with this software and are governed solely by separate terms, conditions and licenses.  You are solely responsible for finding, reviewing and complying with all applicable terms, conditions, and licenses, and for verifying the security, integrity and suitability of any retrieved materials for your specific use case. This software is provided "AS IS", without warranty of any kind. The author makes no representations or warranties regarding any retrieved materials, and assumes no liability for any losses, damages, liabilities or legal consequences from your use or inability to use this software or any retrieved materials. Use this software and the retrieved materials at your own risk.

Automatic NVIDIA retrievals include [OpenShell releases](https://github.com/NVIDIA/OpenShell/releases),
[NOCA agent images](https://github.com/NVIDIA/NemoCUA/pkgs/container/nemocua),
and [NOCA services release archives](https://github.com/NVIDIA/NemoCUA/releases).
The agent image build uses `nvcr.io/nvidia/base/ubuntu:24.04` from NVIDIA's registry.
Configured model providers, MCP servers, and remote services retain their own
terms. See [agent container publishing evidence](agent/docs/container-publishing.md)
for the image's base, source delivery, and attribution locations.
