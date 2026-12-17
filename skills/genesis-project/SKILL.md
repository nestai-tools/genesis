---
name: genesis-project
description: Rebuild a Genesis document index or plan and publish local knowledge, graph and vector projections.
---

# Rebuild Markdown

For embedded images, use `genesis project media <id> --json` or `project.media` with root and id. This rebuilds `documents/<id>/media/` from the current original, including textless scans. Report images, occurrences and index. No model or prior structure is required. Use genesis-media for optional text associations.

For workspace knowledge, inspect `genesis project knowledge --plan --json`. Use `genesis project knowledge` for an incremental build, or `genesis project knowledge --rebuild` for a fresh render. The action is `project.knowledge` with optional `plan` and `rebuild`. Check `projections/index.md` and its manifest. Preserve user notes and edited pages. For queries use genesis-navigate.

## Local database indexes

Treat workspace Markdown as the source for reading cards and passages. Neo4j stores structure, addresses and links. Only compact artifact descriptions and section summaries with their names and topics enter pgvector. Use `search_entries` for the number of these records and `nodes` for graph size. A new generation reuses unchanged vectors.

When configured, inspect `genesis project indexes --status --json`. Use `genesis project indexes` to enable or refresh the local graph and vector projections. The `project.indexes` action takes root, optional backend (both, pgvector or neo4j), index_status, rebuild or disable. The default uses both services. Source, draft and accepted are separate stages. Indexing uses a local embedding model and can take time. In an enabled workspace, process refreshes the indexes after structure, extraction and knowledge updates. Enabling indexes leaves cross-check off. If indexing fails after saving a change, refresh it without repeating completed model work. Disabling detaches the receipt and leaves the databases intact. Keep database credentials out of prompts and Git. Local copies can share a generation until their indexed content changes. The workspace_id field in the index receipt is the database key. Use list.workspaces to distinguish the project UUID, local instance and database key. See genesis-workspace for safe cleanup.

## Validate projection reproducibility

Use `genesis project validate --json` or `project.validate` with root, optional commits, indexes, queries and limit. Use committed snapshots with accepted knowledge. The default replays checkpoints through HEAD. Provide ordered commit hashes or use `--commit HEAD` for a single snapshot. Repeat `--query` to test representative terms. Include `--indexes` only when local Neo4j, pgvector and Qwen3 are provisioned and database work is intended. This creates disposable generations and computes embeddings independently of the active indexes. No AI provider is called.

Report differences, removed IDs, reused pages and the unchanged repeat. Check `published_views` separately because old snapshots may lack tracked views. A successful comparison establishes reproducibility. Review relevance and accuracy separately. Keep the original workspace unchanged.

## Single document

Choose the document ID with genesis-list. Read `documents/<id>/index.md` to navigate an existing analysis. To rebuild it from the saved structure, use the host action `project.markdown` or `genesis project markdown <id> --json`, optionally with `--workspace <alias>`. Report the returned index path. Check its links to the sections, full text and structure. If the current revision lacks structure, explain that genesis-structure must finish first. Keep notes separate from generated files and preserve any local edits reported by Genesis. Leave sources and knowledge proposals untouched.
