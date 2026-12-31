# Genesis

**English** · [Polski](README.pl.md) · **[Download binaries](https://github.com/nestai-tools/genesis/releases)**

**Genesis is an AI-powered Programmable Knowledge Framework for in-depth analysis of large document collections.** It turns a collection of files into a structured workspace where AI agents can follow a topic across thousands of pages, compare sources and trace each finding back to the original passage.

<p align="center">
  <img src="Genesis.png" width="330" alt="Genesis owl logo">
</p>

## How Genesis manages context

A question about thousands of pages may come down to a few paragraphs scattered across several documents. Genesis indexes the sources and saves the connections between them in a **local, versioned workspace**. An agent can pick up a thread in a later session even when the collection is too large to fit in the model’s context window.

1. **Organize the sources.** AI divides documents into sections and identifies people, concepts, events and relationships. Genesis saves the results in Markdown and JSON alongside the originals. Git tracks changes across editions.
2. **Follow connections.** An agent can follow links across documents and open the exact passages behind a claim. Publish an optional Neo4j graph to explore relationships by name, alias or ID.
3. **Select context for each question.** Genesis gathers relevant passages and citations within a token budget you set. The agent can return to the index for more evidence as the investigation develops.

## What makes Genesis programmable?

**Profiles** let you define what the AI should look for in your documents. **Projections** turn the same knowledge into different views. From a series of novels, you can build both a timeline of events and a map of character relationships. From successive editions of a grant call, you can produce a table of requirements and a report on what changed.

You can work in the terminal, connect an application through the local API or build custom projections with the Go SDK.

[Installation](#installation) · [Quick start](#quick-start) · [AI analysis](#ai-analysis) · [Search](#search) · [Indexes](#indexes) · [Projections](#projections) · [Local API](#local-api) · [Build from source](#build-from-source)

## Installation

Open **[GitHub Releases](https://github.com/nestai-tools/genesis/releases)** and expand **Assets** under the version you want. Download one archive and `SHA256SUMS`. If no release is listed, [build from source](#build-from-source).

| System | Intel / AMD x64 | ARM64 | Executable |
| --- | --- | --- | --- |
| Windows | `genesis-windows-amd64.zip` | `genesis-windows-arm64.zip` | `genesis.exe` |
| Linux / WSL | `genesis-linux-amd64.tar.gz` | `genesis-linux-arm64.tar.gz` | `genesis` |
| macOS (v0.2.9+) | `genesis-darwin-amd64.tar.gz` | `genesis-darwin-arm64.tar.gz` | `genesis` |

Install **Git** to create workspaces. The Windows and Linux examples use x64. On ARM, replace `amd64` with `arm64`. Compare the hash of the downloaded archive with its entry in `SHA256SUMS` **before extracting it**. Each archive includes an installer and `INSTALL.md`.

### Windows · PowerShell

```powershell
Get-FileHash .\genesis-windows-amd64.zip -Algorithm SHA256
```

```powershell
Expand-Archive .\genesis-windows-amd64.zip -DestinationPath .\genesis-release
.\genesis-release\install.ps1
genesis version
```

The installer adds `%LOCALAPPDATA%\Programs\Genesis` to your user PATH. If scripts are restricted, run `.\genesis-release\genesis.exe` directly.

### Linux / WSL · Bash

```bash
sha256sum genesis-linux-amd64.tar.gz
```

```bash
mkdir -p genesis-release
tar -xzf genesis-linux-amd64.tar.gz -C genesis-release
./genesis-release/install.sh
export PATH="$HOME/.local/bin:$PATH"
genesis version
```

The installer places `genesis` in `~/.local/bin`. Windows and WSL keep separate settings and workspace registries.

### macOS · Terminal

Use `arm64` for Apple Silicon (M series). On Intel Macs, replace `arm64` with `amd64`.

```bash
shasum -a 256 genesis-darwin-arm64.tar.gz
```

```bash
mkdir -p genesis-release
tar -xzf genesis-darwin-arm64.tar.gz -C genesis-release
./genesis-release/install.sh
export PATH="$HOME/.local/bin:$PATH"
genesis version
```

Releases lack Apple Developer ID signing and notarization. If macOS blocks the download from running, check its source and review [Apple’s guidance](https://support.apple.com/en-us/102445).

## Quick start

**Five PDFs, one collection, one question.** A printer at a library has stopped working. The ticket, manual, parts catalog, inventory and technician assignments are all in separate files. See how Genesis connects them.

**[Download the five sample PDFs (ZIP)](docs/examples/library-en.zip?raw=true)**, extract the archive and open a terminal in the folder containing the PDFs. You’ll need Git and Poppler to import the PDFs. Configure an [AI provider](#ai-analysis) before step 2. Run `genesis doctor` to check your setup. Docker is optional.

### 1. Create a collection and add the documents

```bash
genesis init library
genesis add ticket.pdf --id ticket --workspace library
genesis add manual.pdf --id manual --workspace library
genesis add parts.pdf --id parts --workspace library
genesis add stock.pdf --id stock --workspace library
genesis add team.pdf --id team --workspace library
genesis list --workspace library
```

The last command lists all five documents in the `library` workspace. Run `genesis list --workspaces` to see all your collections.

**You can stop here without using AI.** Each `add` saves the original and writes the source text to `sources/<id>/content.md`. [Choose how far to process the documents](#adding-files-to-an-existing-workspace) when you’re ready.

### 2. Analyze the collection

Both `process` and `ask` send selected passages to your AI provider and can use your account quota. A full `process` run automatically approves knowledge proposals.

```bash
genesis process --workspace library --language en
```

To watch progress, run `genesis status --workspace library --watch` in a second terminal.

**The result is one knowledge index for all five documents.** Open `library/knowledge/index.md`. Genesis divides the documents into sections and connects mentions of the same entities. From the Orion P4 printer card, you can follow links to passages in the ticket, manual and parts catalog.

### 3. Ask a question across all five documents

```bash
genesis ask "For ticket 204, what needs replacing, where is the part and who should handle it?" --workspace library --language en
```

**Expected answer from the sample documents**

> The Orion P4 printer in the reading room reports error E17. Replace the F-08 air filter. Three are in stock on shelf B3 in the storeroom. Assign the ticket to Marta Lis.

Check the citations in the answer. The ticket only gives the location, model and error code. The other four PDFs supply the rest.

## Workspaces and versions

- `--workspace library` selects a registered folder from anywhere. Inside that folder or its subdirectories you can omit the flag. Input file paths are relative to the directory where you run the command.
- `--id` identifies the same document across editions. Give each separate document its own ID. Reimporting unchanged content keeps the revision number.
- `--tag` accepts a comma-separated list or repeated flags. `list` matches all requested tags. Use `--json` for machine-readable output on commands that support it.
- New standalone workspaces commit changes automatically. A workspace initialized in an existing Git repository starts in manual mode. Use `git -C library log --oneline` to inspect commits. Genesis never pushes your workspace. Originals and quotations can remain in Git history, so check it before sharing.

After importing another edition with the same `--id manual`, use `genesis history manual --workspace library` to see its history. The [Git guide](docs/git.md) covers `show` and `diff`.

Run `genesis list --workspaces --all` to inspect the registry. After moving, copying or upgrading a workspace, run `genesis init` inside it. A copy retains the project UUID in `genesis.init.json`, gets its own local identity and can share matching indexes until its data changes. `genesis workspace register .` registers a folder, `genesis workspace unregister <alias>` removes the alias and `genesis gc` reports unused projections.

### Adding files to an existing workspace

When you receive a repair report for the printer, add it with a new ID. Reuse that ID for later editions of the same report.

```bash
genesis add report.pdf --id repair --workspace library
genesis plan --workspace library
```

Both commands run locally. The plan lists pending work across the workspace and estimates input tokens. You can import more files before running any analysis.

| Goal | What to do after import | Result |
| --- | --- | --- |
| Lightweight import without AI | Stop after `add` | Genesis saves the original, metadata, Markdown source text and available images locally. Shared knowledge cards stay unchanged. |
| Search the document’s sections | `genesis process --workspace library --until structure` | AI divides the text into sections. Once published, they are searchable with `retrieve --markdown`. Knowledge integration is still pending. |
| Integrate the document | `genesis process --workspace library` | Genesis completes missing stages, automatically approves current proposals, including those from previous runs, and updates relationships and views. |

**A full run is incremental.** If the five earlier documents already have current structures and approved knowledge, only the report needs structure and extraction. If Genesis confirms that the printer is the same one, its card will also cite the report. Relationship and timeline analysis can involve older sources. Schema extensions can also require updates to selected sections. These shared analyses contribute to AI usage.

The structure-only step is optional. To [inspect proposals](#run-in-stages) before approval, use `--until knowledge`.

### Supported files

| Input | Import details |
| --- | --- |
| MD, TXT, CSV, HTML, JSON, XML | Genesis stores the original and normalizes text for analysis. |
| EPUB, DOCX, ODT, DOC | Legacy DOC files require `wvWare`. |
| XLSX, XLSM, ODS | Includes cell addresses, saved values and formulas. |
| PDF | Install Poppler with `pdftotext` and `pdfimages`. [OCR](docs/ocr.md) for scans also requires `pdftoppm`. |
| PNG, JPG, JPEG | [Optional OCR](docs/ocr.md) extracts text on import or before structure analysis. |
| TeX, PDF + TeX | Pair a PDF with the matching TeX edition to preserve equations. |

```bash
genesis add book.pdf --tex book.tex --id book --workspace library
```

Embedded images go to `documents/<id>/media/`. The optional media analysis matches captions and headings using text. It performs no OCR or image recognition.

## AI analysis

Run `genesis setup` to choose defaults for your user account. `genesis setup --show` prints them. New workspaces inherit the provider and language. For an existing workspace, pass `--provider` and `--language` to the analysis command.

| Mode | Use it for | Example |
| --- | --- | --- |
| Core | Local files and Git. AI commands require an explicit provider or an external agent. | `genesis setup --mode core` |
| AI | Analysis via Codex CLI, Claude Code or a Chat Completions API. | `genesis setup --mode ai --provider codex --language en` |
| Full | AI and settings for optional external services. | `genesis setup --mode full --provider claude --language en` |

To use a Chat Completions server configured in Grantoza, run
`genesis ai connect --grantoza /path/to/grantoza` and `genesis ai test --provider api`.
For a standalone server, set `GENESIS_API_BASE_URL`, `GENESIS_API_KEY` and `GENESIS_API_MODEL`
in the environment. Use `--provider api` for analysis. Connecting preserves your default provider.

For CLI providers, sign in with `codex login` or `claude auth login`. Check your sign-in status, inspect the model choices and preview the work locally. You can override models and reasoning effort per stage in `genesis.models.json`.

```bash
genesis ai status
genesis ai models --workspace library
genesis process --workspace library --dry-run
```

> **Data and account usage.** AI commands can send document excerpts, questions and knowledge records to the selected provider and consume your account quota. A full `process` run **automatically approves proposals**, including pending ones from earlier runs. Use `--until knowledge` to inspect them first.

### Run in stages

Run the first command to build the structure. Open `library/documents/manual/index.md` and follow a link to a source section. Run the second command to generate proposals. Substitute `claude` for `codex` to use Claude Code.

```bash
genesis process --workspace library --until structure --provider codex --language en
genesis process --workspace library --until knowledge --provider codex --language en
```

Open `knowledge/index.md` inside the workspace. Each proposal has a SHA-256 identifier. Use it in `genesis knowledge review <sha> --workspace library` to inspect the proposed matches. `knowledge accept` records a decision, `knowledge review --auto` delegates it to AI, and `knowledge review --override` records a correction with a reason.

To run or resume the **full workflow**, use the following command. Repeat it with the same model and batching options after an interruption. Use `--next` for one planned step.

```bash
genesis process --workspace library --provider codex --language en --workers 4
```

| Stage | What happens | Where to look in the workspace |
| --- | --- | --- |
| 1. Structure | AI groups the text into sections and can propose profile extensions in the same pass. Genesis checks coverage and references. | `documents/<id>/index.md`, `documents/<id>/validation.gfb` |
| 2. Schema | With a profile enabled, Genesis collects proposals, scans any remaining blocks and reviews the evidence and the whole catalog. Small reviews can use a single request. | `schemas/index.md` |
| 3. Extraction | AI proposes artifacts, mentions, claims and relationships linked to quotations. | `knowledge/changes/`, `knowledge/reviews/` |
| 4. Review | Genesis resolves identities and aliases. Each accepted entity gets a card with a UUID. | `knowledge/artifacts/<uuid>.md` |
| 5. Relations and time | Relation Discovery looks for links across documents that share entities. Structural Discovery fills gaps in the hierarchy. Temporal orders events. Inferred relations carry the `inferred` label. | `projections/index.md`, `projections/chronology/index.md` |
| 6. Revisions and views | Genesis compares editions with accepted knowledge and refreshes enabled views as inputs change. | `knowledge/deltas/`, `projections/manifest.gfb` |

Genesis skips stages that have no work to do. To run a specific analysis from the workspace directory, use the commands below. Each can call the AI provider.

| Task | Command |
| --- | --- |
| Analyze a single document | `genesis analyze manual --stage structure` or `genesis analyze manual --stage knowledge` |
| Discover and review schema extensions | `genesis schema discover`, then `genesis schema review` |
| Find relationships across documents | `genesis knowledge discover --workers 4` |
| Build a chronology | `genesis knowledge temporal --workers 4` |
| Compare two editions with accepted knowledge | `genesis knowledge delta manual --from 1 --to 2` |

### Monitor and control a run

```bash
genesis status --workspace library --watch
```

Open the dashboard in another terminal to see progress, elapsed time, ETA, workers, batches and knowledge counts. Watching is passive until you start a step. Pressing `Enter` on **Review** starts automatic approval of the entire displayed series.

| Keys | Action |
| --- | --- |
| `←` `→`, `Enter` | Select and start the next available step in **FLOW**. |
| `↑` `↓`, `Enter`, `b` | Select a document, expand its details or open the batch map. |
| `-` `+` | Adjust the number of concurrent workers. |
| `p`, `r`, `q` | Pause processing, resume it or close the dashboard while processing continues. |

### Profiles and optional checks

- **Profiles** guide extraction. Use `genesis init call --profile grants` for a grant call or `genesis schema use technical --workspace library` for manuals. Other profiles include `auto`, `generic`, `legal`, `literature` and `scientific`. Inspect the result with `genesis schema show --workspace library`.
- **Reconcile** compares claims about the same entity across sources. Add `--reconcile` to `plan` to estimate the work or to `process` to include it. Reconcile is off by default.
- **Temporal Discovery** runs separately after Temporal. Preview with `genesis knowledge temporal-discovery --workspace library --plan`. Remove `--plan` to have AI link event descriptions, narrow dates and identify conflicts or storylines. Read `projections/chronology/discovery.md`.

## Search

[SQLite FTS5](docs/markdown.md) makes a document searchable when its Markdown sections are published. The local database tracks sections, blocks, headings and links. Analysis reads the original blocks and approved records.

```bash
genesis project sqlite --workspace library --status
genesis rg --workspace library --engine rg -- "filter"
genesis rg --workspace library --engine sqlite -- "filter"
genesis outline documents/manual/index.md --workspace library
genesis retrieve "filter" --markdown --workspace library
genesis ask "When should the filter be replaced?" --markdown --workspace library --prepare
genesis ask "Who replaces it and which deadlines apply?" --hybrid --workspace library --prepare
```

`--markdown` includes drafts. `--prepare` returns a task without calling AI. Use `genesis project sqlite` after editing Markdown outside Genesis. [FlatBuffers](docs/flatbuffers.md) carry structured data between Genesis and applications. See [measurements on a four-page PDF and 39 documents](benchmarks/markdown/README.md).

With [`--hybrid`](docs/ask.md), the first task plans searches in the languages of your sources. Genesis combines SQLite FTS5, addresses from the current accepted Neo4j graph when available and original Markdown. The second task answers from verified passages. A configured provider can run both tasks automatically. [Compare 20 questions](benchmarks/hybrid/README.md) before choosing this mode for routine lookups.

After review, search the accepted cards and sections by keyword or topic. These commands work locally, even without Docker.

```bash
genesis search "filter" --workspace library
genesis retrieve "printer spare parts" --workspace library
genesis context "filter" --workspace library --budget 1200
```

`search` finds names, aliases and sections. `retrieve` ranks possible sources by relevance. `context` collects passages and citations within an approximate token budget. Check the linked Markdown passage to verify a claim.

Use a UUID from the results to open a card and explore its links. Run these commands inside the workspace, replacing `<uuid>` with the actual value.

```text
genesis artifact <uuid>
genesis relations <uuid> --depth 2
genesis timeline <uuid> --chronological
```

For an **AI answer with citations**, use `ask`. For a comparison that needs several rounds of searching and a separate check of the claims, use `research`. Both leave accepted knowledge unchanged.

```bash
genesis ask "What does error E17 mean on the Orion P4?" --workspace library --language en
genesis research "Compare the filters for the Orion P4 and P2. How many of each are in stock?" --workspace library --language en --trace
```

## Indexes

[SQLite FTS5 and ripgrep](docs/markdown.md) work locally. For a tree of relationships with citations, publish the workspace to [Neo4j](docs/indexes.md). One local Docker Compose service hosts separate graph generations for your workspaces.

First build the document structure. Then run the following commands with Docker and Compose available. On Windows, use Linux containers in Docker Desktop.

```bash
genesis services start
genesis services status
genesis project indexes --workspace library
genesis project indexes --workspace library --status
```

When the graph is current, replace the name below with a card from `search`.

```bash
genesis graph "Orion P4" --workspace library --depth 2 --quotes
```

- When Neo4j is configured, a full `genesis process` updates the graph after all documents and projections are ready. Adding a source or stopping at a partial stage leaves the previous graph intact. Use `--no-graph` to skip this run, or `project indexes --after-analysis` to retry just the final publication.
- `genesis services stop` stops the shared Neo4j container and preserves its data. `genesis project indexes --workspace library --disable` disconnects the graph for one workspace. Local Markdown search stays available.
- Keep the private `indexes.env` file with the Neo4j password outside Git. Back it up before moving an existing Docker volume.

## Projections

A **projection** is a view built from workspace data for a particular reader or application. For example, a grant application can use the same accepted requirements to display a Markdown checklist and load a JSON table of fields.

The [step-by-step guide in Polish](docs/projections.md) shows how to publish a [timeline with source quotes](docs/examples/projections/case.timeline.json) from reviewed events. You can optionally [extract time expressions with AI](docs/examples/projections/case.clock.json) or ask an assistant to compare the sources on demand.

### Rebuild or publish

To regenerate the standard Markdown from saved inputs, run `genesis project markdown manual --workspace library` for one structured document or `genesis project knowledge --workspace library` for the workspace. `genesis project media manual --workspace library` extracts embedded images from the current revision.

To publish a versioned set for an application, use the built-in `knowledge` target. The runtime validates the catalog and relationships before publishing `catalog.gfb`, `relations.gfb` and `index.md` together. If a build fails, consumers can still read the previous publication.

```bash
genesis project list --workspace library
genesis project build knowledge --workspace library --plan
genesis project build knowledge --workspace library
genesis project status knowledge --workspace library
genesis project read knowledge index.md --workspace library
```

Once the workspace has accepted artifacts, use `genesis project validate --workspace library` to compare a replay of Git history with a clean rebuild. Add `--indexes` to include the local databases.

### Custom definitions and agents

1. Start with a [sample JSON definition](docs/GenesisSchemas/projection-definition/projection.json), write a definition with the [Go SDK](projection/sdk.go), or describe the output to AI using `genesis project design <id> --prompt "…"`.
2. Preview a JSON definition with `genesis project import <file> --plan`. Remove `--plan` to install it, then use `project build` and `project read`. Use `project review` and `project enhance` for AI-assisted review and suggested improvements.
3. Share definitions through `project export` and a parent directory's `.genesis/projections/` library. Inspect available versions with `project registry` and pin one with `project use`. The standard workflow refreshes pinned `auto` targets when their inputs change.

`genesis init` installs workspace skills in `.agents/skills/` and `.claude/skills/`. Run `genesis skills --json` to see actions and parameters. In a session opened in the workspace, ask the agent to use `genesis-structure`, `genesis-knowledge` or `genesis-projection-designer`. Go applications can invoke actions through [`genesis.Invoke`](actions.go).

[Direct workspace links](docs/workspaces.md#połączenia-workspace) let projects reuse approved knowledge. After `genesis workspace link rules --workspace application`, add `--with-links` to `search` or `ask` to include the linked workspace.

### Projection instances

[From a document to a private instance (in Polish)](docs/korzystanie-z-wiedzy.md) explains how to separate shared knowledge from personal data, trace answers to their sources and assess the impact of a new publication.

Use an instance for a grant application, a reader's choices or a student's answers. Each instance keeps its own state and history and stays on the published version it started with. Editing a field runs local checks and reports which other fields the change affects. An optional AI review can check the answers against each other and the published sources.

Use `genesis instance graph` to [extend a publication](docs/instances.md#graf-rozszerzeń-instancji) with private objects, links and annotations. Export the original, the additions or the merged view as JSON or standalone HTML. Keep [projection sources and releases](docs/projection-sdk.md#projekcje-w-repozytorium-workspace) in the workspace repository.

The [instance guide](docs/instances.md#pytania-do-grafu-instancji) covers graph questions with citations, reviewed proposals for private additions and form answers, and impact reports before migration. Saving a generated proposal requires a separate `--apply` step.

Run `genesis instance --help` for commands. The [instance reference](docs/instances.md) covers form rules, history and migrations. The CLI creates a separate Git repository under `instances/<id>/`. Commit and back it up separately. The API only uses `.genesis/instances/`. Its token grants access to the full history and private fields in that store.

### Learning from cited passages

Use `ask --refine` or `research --refine` to queue the addresses of cited blocks. The queue excludes the question and the answer. Inspect it with `genesis refine list`. Run `genesis refine run --mode auto-review --limit 4 --ai` to discover and review improvements using the configured provider. Publication is a separate step. Automatic publication requires a trusted local model rating and is limited to verified navigation links.

[Workflow, permissions and a worked example](docs/refinement.md) · [Decision Model SDK](evolution/guard.go)

## Local API

Start a read-only server for one workspace. It listens on `127.0.0.1` and prints the URL and the path to a temporary token file. Every request needs a Bearer token.

```bash
genesis serve --workspace library --port 7890
```

In a second Bash terminal, replace the path with the one printed by the server.

```bash
TOKEN_FILE="/path/to/serve-123.token"
API="http://127.0.0.1:7890/v1"
auth="Authorization: Bearer $(cat "$TOKEN_FILE")"
curl -fsS -H "$auth" "$API/health"
curl -fsS -H "$auth" "$API/workspaces/library/status"
```

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/workspaces`, `GET /v1/actions` | List accessible projects and operations. |
| `GET /v1/workspaces/{ws}/events` | Stream live workspace status via Server-Sent Events, including CLI runs. |
| `POST /v1/workspaces/{ws}/actions` | Execute an action synchronously. |
| `POST /v1/workspaces/{ws}/runs` | Start a background job. Use its ID with `GET /v1/runs/{id}/events` for progress and `GET /v1/runs/{id}` for results. |

For multiple projects, use `--root ./calls` instead of `--workspace` to limit access to registered projects directly inside an existing directory. `--write` allows changes. AI operations also require `--allow-ai` and `"ai":true` in the request. Keep the token in your application backend. One token grants the same permissions across all selected projects.

## Build from source

Use **Go 1.25** and Git. From the repository root, run `go test ./...` to test the code. A local build reports `dev` when you run `genesis version`.

**Linux / WSL / macOS** · `make build` installs the binary in `~/.local/bin`.

```bash
make build
export PATH="$HOME/.local/bin:$PATH"
genesis version
```

**Windows** · Build and run the executable from PowerShell.

```powershell
go build -o .\genesis.exe .\cmd\genesis
.\genesis.exe version
```

**Release packages** · With Make and Python 3 installed, run `make release` to create six archives and `SHA256SUMS` in `dist/`. Git ignores this directory. Running the [release workflow](.github/workflows/release.yml) manually in GitHub Actions tests the code and builds the packages without publishing them. Pushing a new `vX.Y.Z` tag triggers tests and publication to [GitHub Releases](https://github.com/nestai-tools/genesis/releases).

## Technical reference

Use `genesis help` to list commands and `genesis <command> --help` for flags. The detailed guides and implementation notes below are in Polish.

- [Documentation index](docs/README.md) · [Full CLI reference](docs/cli.md) · [Installation](docs/installation.md) · [Releases](docs/releases.md)
- [Feature guide](docs/features.md) · [Workspace registry](docs/workspaces.md) · [Git history](docs/git.md) · [Images](docs/media.md) · [TeX](docs/tex.md)
- [Workflow and terminal](docs/process.md) · [AI models](docs/models.md) · [Profiles](docs/profiles.md) · [Review decisions](docs/knowledge.md) · [Knowledge Schema v1](docs/GenesisSchemas/README.md)
- [Relation Discovery](docs/GenesisSchemas/discovery/README.md) · [Temporal](docs/GenesisSchemas/temporal/README.md) · [Temporal Discovery](docs/GenesisSchemas/temporal-discovery/README.md)
- [Indexes](docs/indexes.md) · [Graph](docs/graph.md) · [Context](docs/navigation.md) · [Cited answers](docs/ask.md) · [Research](docs/research.md)
- [Agents](docs/agents.md) · [Projection design](docs/projection-designer.md) · [Projection SDK and Runtime](docs/projection-sdk.md) · [Validation](docs/validation.md) · [HTTP and SSE](docs/serve.md)
- [Questions with citations](docs/ask.md) · [Source research](docs/research.md) · [Grant application example](docs/grantoza.md)
- [Roadmap](docs/roadmap.md) · [Open tasks](docs/TODO.md) · [Changelog](CHANGELOG.md)

## License

Genesis, including the CLI and Go SDK, is licensed under the [Apache License 2.0](LICENSE). Third-party dependencies retain their own licenses.
