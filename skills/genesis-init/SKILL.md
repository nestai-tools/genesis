---
name: genesis-init
description: Initialize a Genesis workspace or refresh its local Codex and Claude skills. Use for init, setup or missing workspace skills.
---

# Prepare a workspace

Use `genesis init <directory> [--name <alias>]` or the host action `init`. Default to the current directory when requested. Init assigns a permanent workspace.id to new and legacy configurations. Keep it across moves and copies. Rerunning init preserves the existing ID, custom settings and locally edited skills. If a copy of the same project has the original directory name, registration suggests its own alias automatically. Use genesis-workspace for ambiguous moves or copies.

If the user selected domain profiles, pass `--profile grants,legal` or the requested names via `profiles` on the init action. For an existing workspace use `genesis schema use` and follow genesis-schema. Without a selection keep the current profile settings.

Check `genesis.skills.json`, `.agents/skills` and `.claude/skills`. New standalone workspaces commit Genesis changes locally. A new workspace in a pre-existing Git repository defaults to manual commits. Init can migrate legacy editions to separate local commits. Inspect committed changes with `git -C "<directory>" log --oneline`. Report the registered name and path. If your client cached the old skill list, open a new session in that directory.
