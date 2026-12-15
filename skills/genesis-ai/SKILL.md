---
name: genesis-ai
description: Check local Codex or Claude authentication for Genesis and test structured responses using a synthetic prompt.
---

# Check AI providers

Use `ai.status` or `genesis ai status --json`. For a specific provider add `--provider codex` or `--provider claude`. Report missing executables or login problems. Leave sign-in to the user. Never read credentials or change providers silently.

On an explicit test request use `ai.test` or `genesis ai test --provider codex --json`. This sends a synthetic prompt and may use account quota. Report the structured response check. Do not send a document for this check.
