# Demo tasks you can run yourself

These are real tasks NemoCUA has completed, including three from the [task demo videos](../../README.md#task-demos). Each folder has the exact request we gave the agent, a script that prepares the target VM, and the input files or a script that downloads them.

| Demo | What the agent does | Our recorded run | Inputs |
| --- | --- | --- | --- |
| [Copy a photo's colour grade](gimp-color-grade/) | Studies a before-and-after pair of photos and gives a second photo the same look in GIMP. | About 30 model requests | Downloaded |
| [Record a GIF walkthrough of a dashboard](dashboard-gif/) | Installs a screen recorder, records a click-through of a seven-page site and exports a GIF under 1 MiB. | About 80 model requests | Downloaded |
| [Find where a photo was taken](photo-geolocation/) | Reads the clues in one street photo, matches the scene in Google Street View and saves the coordinates. | About 30 minutes | Included |
| [Fix a heart-rate monitor circuit board](kicad-heart-rate/) | In KiCad, adds a missing chip to the schematic, wires it, places it on the board and routes the copper. | About 2.6 hours | Downloaded |
| [Book a train trip for two](train-booking/) | Books a two-leg rail journey on a sold-out route, within the travellers' rules on seats, arrival time and cost. | About 1.7 hours | Downloaded |

The first two are the quickest. The photo demo is the only one that needs no downloads. The last three are the ones in the videos.

## Before you start

1. Build or install the CLI and check the requirements in the [quick start](../../README.md#quick-start). The setup scripts here need [Multipass](https://multipass.run), because they copy files into the VM with the `multipass` command.
2. Set up a model provider and the two routes `nemocua/planning` and `nemocua/general`, then start the gateway and the router. Follow the [model router setup](../../docs/cli/README.md#model-router-clean-start). See [Model settings](#model-settings) for the models we used.
3. Create a VM and a sandbox, and link them:

   ```bash
   nemocua vm create                       # prints the VM name (vm-<number>) and a "View desktop" link
   nemocua sandbox create --name demo
   nemocua sandbox link demo <vm-name>
   ```

   Open the "View desktop" link in a browser to watch the agent work. `nemocua vm list` and `nemocua vm credentials <vm-name>` show the name and link again.

## Run a demo

From the demo's folder:

```bash
./fetch-inputs.sh                         # only for demos whose inputs are downloaded
./setup.sh <vm-name>                      # puts the files on the VM and starts what the demo needs
nemocua task start demo --task-id <any-id> --approve-tools --query "$(cat prompt.txt)"
```

`--approve-tools` lets the agent act without asking you to approve each tool. Leave it out to approve actions yourself.

Follow the run and read the outcome:

```bash
nemocua task status demo --task-id <any-id>
nemocua task events demo --task-id <any-id> --limit 20
nemocua task result demo --task-id <any-id>
```

The agent may stop to ask you a question. `nemocua task feedback list demo --task-id <any-id>` lists open questions, and `nemocua task respond demo --task-id <any-id> --request-id <id> --message "..."` answers one. `nemocua task stop` ends a run early.

To repeat a demo, run `./setup.sh <vm-name>` again and start a task with a new `--task-id`. Each setup script resets what its demo changes. For a fully clean machine, make a new VM.

When you are done:

```bash
nemocua sandbox destroy demo
nemocua vm destroy <vm-name>
```

## Model settings

Our recorded runs used one vision-capable model, Claude Opus 5.5, for every role, reached through an OpenAI-compatible endpoint:

| Role | Reasoning effort | Output limit |
| --- | --- | --- |
| Planner and final check | max | 128,000 tokens |
| Executors (computer, browser, terminal) | high | 65,536 tokens |
| Vision helpers | none | 32,768 tokens |

Responses were streamed, a single model request could run for up to an hour, and a task could run for up to 15 hours.

With the CLI you choose the model for each route with `nemocua router route add`. Use `--timeout 600` or more on both routes, since long planning requests are common in these tasks. The sandbox's packaged agent configuration does not set reasoning effort or output limits, so the provider's defaults apply, and it limits each model request to 180 seconds. The CLI has no option to change these yet, so a run through the CLI will not match the recorded settings exactly. The [agent configuration guide](../../agent/docs/configuration.md) describes every setting if you run the agent on its own.

Any vision-capable model with tool calling can attempt these tasks. Weaker models or lower effort will take different paths and may not finish.

## What to expect

- **Runs differ.** The agent plans each run from scratch. Steps, timing and the final answer will not match the video exactly, and a run can fail where ours succeeded.
- **Some are long and use many model calls.** The two longest recorded runs made about 260 and 290 model requests each, most with screenshots attached. Check your provider's pricing and rate limits first.
- **The VM is not the one in the videos.** We recorded on a cloud machine with Google Chrome on Ubuntu's default desktop. `nemocua vm create` gives you an Xfce desktop, and the agent browses in its own Chromium window, so the screen will look different.
- **The demos use live or third-party material.** The photo demo depends on Google Maps as it is today. The others download files that belong to the [OSWorld-V2](https://github.com/xlang-ai/OSWorld-V2) benchmark; see each README.
- **Nothing here scores the result.** Each README says what a good outcome looks like so you can judge it yourself.
