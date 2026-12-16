---
name: genesis-workspace
description: Register a folder, recognize moved or copied projects and inspect local projection cleanup.
---

# Local workspaces

Check `genesis list --workspaces --all --json` first. Use `workspace.register` or `genesis workspace register <directory> [--name <alias>]` to register a folder or rename an alias. For a new workspace use genesis-init.

Preserve the project UUID in genesis.init.json. A local copy receives its own instance ID automatically. A simple rename retains the previous instance when the original path is gone and the directory identity matches. If resolution is ambiguous, establish intent before passing exactly one of `--move` or `--copy` (action fields `move`, `copy`). Never edit the registry manually. Identical copies can share one immutable index generation.

For an explicitly requested removal, verify the alias and use `workspace.unregister` or `genesis workspace unregister <alias>`. This detaches the alias. Leave files and indexes intact and verify the resulting list.

Use `genesis gc --json` or action `gc` to report unused projections. A report records observation times. Use `--apply` or `apply: true` only for requested cleanup after checking eligibility. Unknown spaces and active copies are protected. Never remove originals, Git history, local cache or credentials.
