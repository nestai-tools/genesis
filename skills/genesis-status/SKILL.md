---
name: genesis-status
description: Inspect a Genesis workspace, report revision coverage and missing work, or estimate a processing plan before running AI.
---

Use the status or plan action in genesis.skills.json, or run `genesis status --json` and `genesis plan --json`. Add `--workspace NAME` outside the folder. Both work offline.

Use `genesis plan --until structure` to estimate section preparation separately from knowledge extraction and approval. Check `genesis project sqlite --status --json` for Markdown coverage.

Check `reconcile_enabled` for the plan and `reconcile` for an existing report. A default plan can be ready without a comparison. Only for a requested full comparison preview `genesis plan --reconcile` (plan action input `reconcile: true`). The default status and any ongoing or stopped run describe different things.

For a live terminal use `genesis status --watch`. Use the arrow keys to select a document, Enter for details and q to close the watch. The local layout uses no AI. The a key or `--watch --ai` requests one A2UI layout using aggregate metrics and the configured provider. The l key restores the local view. Use `--watch --a2ui` for A2UI 1.0 JSON Lines and `--watch --json` for ordinary status snapshots.

Press b to toggle the per-document map and active worker list. In a scaled map, a tile can summarize several batches. Use the legend and distinguish cached results from newly validated batches. Older supervisors supply aggregate totals only.

When monitoring from an agent, use a bounded observation or repeated status calls. Report the stage and validated batches including reused batches. A stage percentage applies only to that stage. Separate draft sections from published sections. Check the update time for stale progress. Leave an ongoing process running when closing the watch.

List the current source revision and the latest accepted revision separately. Report skipped sources, stale proposals, missing Markdown and pending steps. Catalog counts include history. Show active evidence separately. Candidate UUIDs are hints. Input estimates change after proposals, identity decisions and cache hits. Use genesis-process when asked to execute.
