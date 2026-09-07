---
id: agent-skills
title: Agent Skills
description: Install and remove the local NeMoCUA CLI skill.
---

## Install from the CLI

Choose one command. Use the first command to install for all supported local agents.

```bash
nemocua agent-skill install

# Or install for one target only:
nemocua agent-skill install --agent codex
nemocua agent-skill install --agent claude
nemocua agent-skill install --agent agents
```

Use this path when the CLI is already installed. The default target is `all`, which installs into local Codex, Claude, and generic agent skill directories.

## Install from a source checkout

```bash
git clone https://github.com/NVIDIA/NemoCUA.git
cd NemoCUA
mkdir -p ~/.codex/skills
cp -R agent_skills/nemocua-cli ~/.codex/skills/
```

Use this path as an alternative when the CLI is not installed. Copy the directory to `~/.claude/skills/` or `~/.agents/skills/` for those agent environments.

## Installed paths

```text
~/.codex/skills/nemocua-cli
~/.claude/skills/nemocua-cli
~/.agents/skills/nemocua-cli
```

Install and uninstall only touch the exact `nemocua-cli` skill directory for the selected target.

## Uninstall

```bash
nemocua agent-skill uninstall

# Or uninstall one target:
nemocua agent-skill uninstall --agent codex

# Or remove the exact copied directory:
rm -rf ~/.codex/skills/nemocua-cli
```
