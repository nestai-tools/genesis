---
name: genesis-list
description: Find Genesis documents by ID or tags and list registered workspaces, including unavailable folders.
---

# Look up resources

Use host action `list.documents` or `genesis list --documents --json`. Filter with `--tag "printer,service"` (all tags) and optionally `--workspace <alias>`. Report IDs, latest revisions and tags.

Use `list.workspaces` or `genesis list --workspaces --all --json` for registered paths and availability. Omit `--all` for available workspaces only. Leave unavailable registrations intact.
