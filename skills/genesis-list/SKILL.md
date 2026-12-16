---
name: genesis-list
description: Find Genesis documents by ID or tags and list registered workspaces, including unavailable folders.
---

# Look up resources

Use host action `list.documents` or `genesis list --documents --json`. Filter with `--tag "printer,service"` (all tags) and optionally `--workspace <alias>`. Report IDs, latest revisions and tags.

Use `list.workspaces` or `genesis list --workspaces --all --json` for registered paths and availability. Omit `--all` for available workspaces only. Show the local status, graph nodes, search entries, last observation and alias when relevant. workspace_id identifies the project and instance_id identifies its local folder. Copies can share the same index_space and generation. Leave unavailable registrations intact.
