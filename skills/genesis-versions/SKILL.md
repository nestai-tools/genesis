---
name: genesis-versions
description: Use native Git for a Genesis workspace's commit history, tags, branches, merges and restores. For document revision numbers, use genesis-history.
---

# Workspace Git

Use Git directly in the workspace root. For a registered alias, find its path with `genesis list --workspaces --json` and use `git -C "<path>"`. Check the repository root, current branch and working tree before changing anything.

Use `git log --oneline` for workspace history. A Git tag identifies a commit. Document tags live in the document metadata. A document revision can span several commits.

Preserve unrelated changes and keep `.genesis/` local. For a restore, inspect the target tree and limit changes to the requested paths. Report conflicts without silently discarding edits. Merging files does not approve proposed knowledge.
