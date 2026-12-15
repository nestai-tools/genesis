---
name: genesis-workspace
description: Register, rename or unregister a Genesis workspace alias in the current user's registry.
---

# Manage aliases

Check `genesis list --workspaces --all --json` first. To register an existing workspace or change its alias, use `workspace.register` or `genesis workspace register <directory> --name <alias>`. For a new workspace use genesis-init.

For an explicitly requested removal, verify the alias and use `workspace.unregister` or `genesis workspace unregister <alias>`. This removes only the registration. Leave the directory and documents untouched. Verify the resulting list.
