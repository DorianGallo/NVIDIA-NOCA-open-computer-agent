# Demo tasks you can run yourself

These are real tasks NOCA has completed, including three from the [task demo videos](../../README.md#example-experiments). Each folder has the exact request we gave the agent, a script that prepares the target VM, and the input files or a script that downloads them.

| Demo | What the agent does | Our recorded run | Inputs |
| --- | --- | --- | --- |
| [Copy a photo's colour grade](gimp-color-grade/) | Studies a before-and-after pair of photos and gives a second photo the same look in GIMP. | About 30 model requests | Downloaded |
| [Record a GIF walkthrough of a dashboard](dashboard-gif/) | Installs a screen recorder, records a click-through of a seven-page site and exports a GIF under 1 MiB. | About 80 model requests | Downloaded |
| [Find where a photo was taken](photo-geolocation/) | Reads the clues in one street photo, matches the scene in Google Street View and saves the coordinates. | About 30 minutes | Included |
| [Fix a heart-rate monitor circuit board](kicad-heart-rate/) | In KiCad, adds a missing chip to the schematic, wires it, places it on the board and routes the copper. | About 2.6 hours | Downloaded |
| [Book a train trip for two](train-booking/) | Books a two-leg rail journey on a sold-out route, within the travellers' rules on seats, arrival time and cost. | About 1.7 hours | Downloaded |

The first two are the quickest. The photo demo is the only one that needs no downloads. The last three are the ones in the videos.

## Before you start

**Already set up?** Go straight to [Check that everything is ready](#check-that-everything-is-ready), then do only the steps whose check fails. The sandbox must be linked to the VM you will run `setup.sh` against.

**New here?** This is the whole one-time setup, in order. You do not need to follow the quick start or the router guide as well.

1. **Install the tools.** You need Docker and [Multipass](https://multipass.run). Multipass is required here even though the CLI also supports other targets, because the setup scripts copy files into the VM with the `multipass` command.

   Then get the `noca` CLI and put it on your `PATH`, since every command below calls it as `noca`. Either download an archive from [GitHub Releases](https://github.com/NVIDIA/NOCA/releases), or build it with Go:

   ```bash
   git clone https://github.com/NVIDIA/NOCA.git
   cd NOCA
   go build -o noca .
   export PATH="$PWD:$PATH"
   ```

   The `export` lasts for the current shell. Add it to your shell profile, or copy `noca` into a folder already on your `PATH`, to keep it.

2. **Start the gateway.**

   ```bash
   noca gateway start
   ```

3. **Add a model provider and the two routes.** Use the endpoint, key and model ID for your own account; the model must accept images and tool calls, including forced tool calls (a `tool_choice` that requires a tool), which the planner uses. The example is for an NVIDIA endpoint; `--type` also takes `openai`, `anthropic` and `local`. See [Model settings](#model-settings) for what we used.

   ```bash
   export NVIDIA_API_KEY="<your-api-key>"
   noca router provider create --name my-provider --type nvidia --base-url <provider-base-url> --from-existing
   noca router route add --alias noca/planning --provider my-provider --model '<model-id>' --timeout 600
   noca router route add --alias noca/general  --provider my-provider --model '<model-id>' --timeout 600
   ```

4. **Start the router.** Run it in the same shell as the key.

   ```bash
   noca router start
   ```

5. **Create the VM.** This prints the VM name (`vm-<number>`) and a "View desktop" link. Open the link in a browser to watch the agent work.

   ```bash
   noca vm create
   ```

6. **Create the sandbox and link it to the VM.**

   ```bash
   noca sandbox create --name demo
   noca sandbox link demo <vm-name>
   ```

   `sandbox create` pulls the agent image `ghcr.io/nvidia/noca:latest` and verifies its signature. To use a specific release instead, add `--base-tag <tag>`.

### Check that everything is ready

Run these before the first demo. Each one should match the middle column; if it does not, redo the step in the last column before going on.

| Command | What you should see | If not |
| --- | --- | --- |
| `noca gateway status` | `Status: connected` | Step 2 |
| `noca router status` | `Status: running`, then a table listing both `noca/planning` and `noca/general` | Steps 3 and 4 |
| `noca vm list` | A row for your VM with `STATUS` `ready` and `demo` under `LINKED_SANDBOX` | Steps 5 and 6 |
| `multipass exec <vm-name> -- ls /opt/noca/services` | A folder named for the services version of the CLI release you are using, for example `0.0.1` | [Refresh the VM base](#refresh-the-vm-base) |
| `noca sandbox status demo` | The sandbox running and linked to your VM | Step 6 |
| `noca router probe demo` | Success. This checks that the sandbox can reach the router. | Steps 4 and 6 |

For example, a working gateway and router print:

```console
$ noca gateway status
Gateway: noca-bc7ed570421d
Server: https://127.0.0.1:8081
Status: connected
...

$ noca router status
Status:  running (PID 12345)

ALIAS             PROVIDER     MODEL       CAPABILITY  TIMEOUT
noca/general   my-provider  <model-id>  chat        600
noca/planning  my-provider  <model-id>  chat        600
```

#### Refresh the VM base

`noca vm create` builds a base VM named `noca-vm-base` the first time, and makes every later VM by cloning it. A new VM therefore gets the services that were installed when the base was built, even after you update the CLI or pass `--service-tag`, and it still reports `ready`. If the services version above is older than you expect, remove the base and create the VM again so that the base is rebuilt:

```bash
multipass delete --purge noca-vm-base
noca vm create
```

`noca vm credentials <vm-name>` shows the "View desktop" link again.

## Run a demo

Each demo's README has its own steps and expected run time. They all follow this pattern, starting from the repository root:

```bash
cd examples/demos/<demo-folder>
./fetch-inputs.sh                         # only for demos whose inputs are downloaded
./setup.sh <vm-name>                      # puts the files on the VM and starts what the demo needs
noca task start demo --task-id <any-id> --approve-tools --query "$(cat prompt.txt)"
```

`--approve-tools` lets the agent act without asking you to approve each tool. Leave it out to approve actions yourself.

### Follow the run

A run does not tell you when it finishes. Check on it and read the outcome with:

```bash
noca task status demo --task-id <any-id>
noca task events demo --task-id <any-id> --limit 20
noca task result demo --task-id <any-id>
```

### When a run is waiting for you

A run does not notify you when it pauses. Check `task status` now and then: `awaiting_input` means it is waiting for you, and nothing will happen until you answer and resume. There are two reasons it pauses, even with `--approve-tools`:

- **A file transfer that would overwrite an existing file.** This always asks for approval.
- **A question from the agent.**

List what is open, answer it, then resume the same task:

```bash
noca task feedback list demo --task-id <any-id>
noca task respond demo --task-id <any-id> --request-id <id> --decision approve   # approval; or --decision deny
noca task respond demo --task-id <any-id> --request-id <id> --message "..."      # answer to a question
noca task start demo --task-id <any-id>                                          # resume
```

Resume with the same `--task-id` and without `--query` or `--approve-tools`; the task keeps the approval choice it started with. On resume the agent first takes a new screenshot of the VM. If that fails, the resume exits with `target_revalidation_failed` and the task stays in `awaiting_input`; check that the VM desktop is reachable, then resume again.

`noca task stop demo --task-id <any-id>` ends a run early.

To repeat a demo, run `./setup.sh <vm-name>` again and start a task with a new `--task-id`. Each setup script resets what its demo changes. For a fully clean machine, make a new VM.

When you are done:

```bash
noca sandbox destroy demo
noca vm destroy <vm-name>
```

## Model settings

Our recorded runs used one vision-capable model, Claude Opus 5.5, for every role, reached through an OpenAI-compatible endpoint:

| Role | Reasoning effort | Output limit |
| --- | --- | --- |
| Planner and final check | max | 128,000 tokens |
| Executors (computer, browser, terminal) | high | 65,536 tokens |
| Vision helpers | none | 32,768 tokens |

Responses were streamed, a single model request could run for up to an hour, and a task could run for up to 15 hours.

With the CLI you choose the model for each route with `noca router route add`. Use `--timeout 600` or more on both routes, since long planning requests are common in these tasks. The sandbox's packaged agent configuration does not set reasoning effort or output limits, so the provider's defaults apply, and it limits each model request to 180 seconds. The CLI has no option to change these yet, so a run through the CLI will not match the recorded settings exactly. The [agent configuration guide](../../agent/docs/configuration.md) describes every setting if you run the agent on its own.

Any vision-capable model with tool calling can attempt these tasks. Weaker models or lower effort will take different paths and may not finish.

## What to expect

- **Runs differ.** The agent plans each run from scratch. Steps, timing and the final answer will not match the video exactly, and a run can fail where ours succeeded.
- **Some are long and use many model calls.** The two longest recorded runs made about 260 and 290 model requests each, most with screenshots attached. Check your provider's pricing and rate limits first.
- **The VM is not the one in the videos.** We recorded on a cloud machine with Google Chrome on Ubuntu's default desktop. `noca vm create` gives you an Xfce desktop, and the agent browses in its own Chromium window, so the screen will look different.
- **The demos use live or third-party material.** The photo demo depends on Google Maps as it is today. The others download files that belong to the [OSWorld-V2](https://github.com/xlang-ai/OSWorld-V2) benchmark; see each README.
- **Nothing here scores the result.** Each README says what a good outcome looks like so you can judge it yourself.
