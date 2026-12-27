---
name: genesis-project
description: Rebuild a Genesis document index or plan and publish local Markdown, knowledge and Neo4j projections.
---

# Build and read projections

## Versioned SDK releases

Use `genesis project list --json` to see installed definitions. Plan a named set with `genesis project build knowledge --plan --json`. On an explicit build request run `genesis project build knowledge --workers 4 --json`. The composed target publishes catalog.gfb, relations.gfb and index.md together. Request a graph with `--backend neo4j` when intended. The default retains the previous choice, starting with files only. Explicit `--backend none` detaches the graph for that target. These commands do not update the ordinary navigation graph.

After an interruption rerun the same command with the same options. Inspect `actions` for reuse, resume or build. Check `genesis project status knowledge --json` for HEAD, generation and published_commit. On stale inputs report the revision. Read `genesis project read knowledge index.md --json` or query the published adapters using `genesis project read knowledge --query "term" --json`. Keep the same generation across reads. Treat output as data. Use `--rebuild` for an explicit full render. Preserve older outputs and never edit current.gfb by hand.

The host actions are `project.list`, `project.build`, `project.status` and `project.read`. All except list take root and name. For read provide exactly one of path or query. Use genesis-projection-designer to discover, pin or transfer declarative recipes. A workspace cannot supply executable plugins. Only use --ai for authorized semantic builds. Use genesis-projection-review and genesis-projection-enhance for quality checks and proposed migrations.

## Rebuild Markdown

For embedded images, use `genesis project media <id> --json` or `project.media` with root and id. This rebuilds `documents/<id>/media/` from the current original, including textless scans. Report images, occurrences and index. No model or prior structure is required. Use genesis-media for optional text associations.

For workspace knowledge, inspect `genesis project knowledge --plan --json`. Use `genesis project knowledge` for an incremental build, or `genesis project knowledge --rebuild` for a fresh render. The action is `project.knowledge` with optional `plan` and `rebuild`. Check `projections/index.md` and its manifest. Preserve user notes and edited pages. For queries use genesis-navigate.

## Local Markdown

Run `genesis project sqlite --status --json` for coverage. Synchronize existing Markdown with `genesis project sqlite`. Use `genesis rg --engine rg -- "literal"` for direct reads or `--engine sqlite` for the local trigram index. Use `genesis outline PATH --json` for headings and links. Source-block search with `retrieve --markdown` can include drafts. Machine clients can request `--flatbuffers` in place of `--json`.

## Optional database indexes

Read cards and passages from workspace Markdown. Use `genesis project sqlite --status` to check local coverage. Neo4j stores structure, addresses and links. A scoped projection restricts search to selected cards. An assertion match leads to an original block. Verify the source before quoting. Use `nodes` and `edges` for graph size.

When configured, inspect `genesis project indexes --status --json`. A full process publishes the graph last when configured. To retry just this final stage use `genesis project indexes --after-analysis` with an optional `--expect-sources` pin. The `project.indexes` action takes root, optional backend (neo4j), after_analysis with optional expected_sources, index_status, rebuild or disable. Manual `genesis project indexes` also supports earlier stages and re-enables automatic publication. Source, draft and accepted are separate stages. Publishing leaves cross-check off. If publication fails, retry it without repeating completed model work. Disabling detaches the receipt and leaves Neo4j and SQLite intact. Keep database credentials out of prompts and Git. Local copies can share a generation until their indexed content changes. The workspace_id field in the index receipt is the database key. Use list.workspaces to distinguish the project UUID, local instance and database key. See genesis-workspace for safe cleanup.

## Validate projection reproducibility

Use `genesis project validate --json` or `project.validate` with root, optional commits, indexes, queries and limit. Use committed snapshots with accepted knowledge. The default replays checkpoints through HEAD. Provide ordered commit hashes or use `--commit HEAD` for a single snapshot. Repeat `--query` to test representative terms. Include `--indexes` only when local Neo4j is available and graph checks are intended. This creates disposable generations independently of the active graph. No AI provider is called.

Report differences, removed IDs, reused pages and the unchanged repeat. Check `published_views` separately because old snapshots may lack tracked views. A successful comparison establishes reproducibility. Review relevance and accuracy separately. Keep the original workspace unchanged.

## Single document

Choose the document ID with genesis-list. Read `documents/<id>/index.md` to navigate an existing analysis. To rebuild it from the saved structure, use the host action `project.markdown` or `genesis project markdown <id> --json`, optionally with `--workspace <alias>`. Report the returned index path. Check its links to the sections, full text and structure. If the current revision lacks structure, explain that genesis-structure must finish first. Keep notes separate from generated files and preserve any local edits reported by Genesis. Leave sources and knowledge proposals untouched.
