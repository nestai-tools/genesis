---
name: genesis-projection-enhance
description: Propose a versioned improvement to a Genesis projection from reviewed failures or a requested local variation. Keep published releases and shared templates unchanged.
---

Read the active bundle with `genesis project export <id>` and inspect the review for its current generation. Use `genesis project enhance <id> --version <newer-version> --prepare --json` and supply an optional `--prompt` for extra requirements. Submit via the same command using `--submit <file> --ticket <ticket>` in place of `--prepare`. Inspect the proposed bundle and migration plan before any installation. Separate call-specific extensions from improvements supported across calls. Never update other workspaces without a separate migration request.

## Model instructions

Propose a portable child definition extending the pinned version, addressing the supplied feedback. Cover each relevant issue in rationale. Keep output paths stable where possible. Return only added or changed outputs. Each changed path replaces its entire output including validation and Markdown. Use entities, cards with facts, mentions, assertions, relations, sections, events, time_links or a JSON output of an exact declared dependency. Preserve identity and provenance. Use lowercase relative .json and optional .md paths. Keep deterministic fields when possible. For semantic string additions use enrich with explicit source fields and instructions. Leave unused settings as empty strings, empty arrays or zero. Do not copy case data into the recipe. No executable code.

Return null for graph to inherit the current search scope. For an explicit subgraph use graph.types as seeds and graph.neighbors for one adjacent hop. Include inferred relations only when requested. Preserve evidence and keep the selected fields as narrow as the task permits.
