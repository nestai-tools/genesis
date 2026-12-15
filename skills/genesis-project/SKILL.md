---
name: genesis-project
description: Rebuild a Genesis document index or plan and publish local projections from accepted knowledge without invoking AI.
---

# Rebuild Markdown

For embedded images, use `genesis project media <id> --json` or `project.media` with root and id. This rebuilds `documents/<id>/media/` from the current original, including textless scans. Report images, occurrences and index. No model or prior structure is required. Use genesis-media for optional text associations.

For workspace knowledge, inspect `genesis project knowledge --plan --json`. Use `genesis project knowledge` for an incremental build, or `genesis project knowledge --rebuild` for a fresh render. The action is `project.knowledge` with optional `plan` and `rebuild`. Check `projections/index.md` and its manifest. Preserve user notes and edited pages. For queries use genesis-navigate.

## Single document

Choose the document ID with genesis-list. Read `documents/<id>/index.md` to navigate an existing analysis. To rebuild it from the saved structure, use the host action `project.markdown` or `genesis project markdown <id> --json`, optionally with `--workspace <alias>`. Report the returned index path. Check its links to the sections, full text and structure. If the current revision lacks structure, explain that genesis-structure must finish first. Keep notes separate from generated files and preserve any local edits reported by Genesis. Leave sources and knowledge proposals untouched.
