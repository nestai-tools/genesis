---
name: genesis-init
description: Initialize a Genesis workspace or refresh its local Codex and Claude skills. Use for init, setup or missing workspace skills.
---

# Prepare a workspace

Use `genesis init <directory> [--name <alias>]` or the host action `init`. Default to the current directory when requested. An existing alias for another path needs a distinct name. Rerunning init preserves configuration and locally edited skills.

Check `genesis.skills.json`, `.agents/skills` and `.claude/skills`. New standalone workspaces commit Genesis changes locally. A new workspace in a pre-existing Git repository defaults to manual commits. Init can migrate legacy editions to separate local commits. Inspect committed changes with `git -C "<directory>" log --oneline`. Report the registered name and path. If your client cached the old skill list, open a new session in that directory.
