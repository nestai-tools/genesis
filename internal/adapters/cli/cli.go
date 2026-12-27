package cli

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/nestai-tools/genesis"
)

const usage = `Usage: genesis <command>

Machine output: --flatbuffers (size-prefixed GNS1) or --json (text export).

Commands:
  version            Show the release version.
  serve              Start the local HTTP API with progress events.
  doctor             Check local tools, AI logins and index capabilities.
  setup              Configure Core, AI or Full for this user.
  services           Manage the optional local Neo4j service.
  init [directory]   Initialize and register a workspace.
  add <file>         Import a document into the current or selected workspace.
  list               Show list options for documents and registered workspaces.
  status [--watch]   Follow stages, start the next step, pause or resume in the terminal.
  plan               Estimate pending work without calling AI.
  process [--next]   Resume the full workflow or run one planned step.
  knowledge temporal Extract and review dates, periods and event order.
  knowledge structural-discovery Review missing parents and source-backed containers.
  knowledge temporal-discovery Link events, narrow dates and find conflicts and threads after Temporal.
  knowledge reconcile Compare claims and dates across documents.
  knowledge discover Review hierarchy gaps and infer cross-document relations.
  knowledge delta    Compare accepted knowledge across revisions.
  workspace          Register, move, copy or link workspaces for read-only search.
  gc                 Report unused local projections. Use --apply to clean eligible data.
  schema             Manage profiles, discover extensions, review and enrich knowledge.
  skills             List embedded skills and UI actions.
  ai                 List stage models, check login or test Codex and Claude.
  analyze <id>       Build structure, match images to text or propose knowledge.
  knowledge          Review, revise, accept or cross-check workspace knowledge.
  source page <id>   Render one original PDF page locally with --page N.
  project markdown   Rebuild a document's Markdown without AI.
  project media      Extract embedded images from the current revision.
  project indexes    Publish the optional Neo4j graph, check --status or --disable.
  project sqlite     Check or rebuild the local source index without an AI provider.
  rg <literal>       Search Markdown with ripgrep, or use --engine sqlite.
  outline <path>     List Markdown headings and incoming and outgoing links.
  retrieve <query>   Find evidence in the current graph or files, or use --markdown.
  graph <name|uuid>  Trace accepted Neo4j links as a tree with optional source quotes.
  project knowledge  Plan or build the workspace projections.
  project init       Create a workspace projection or a standalone directory.
  project publish    Publish a local recipe from its directory.
  project list       List available projection definitions.
  project registry   Inspect libraries and pinned versions.
  project use        Pin a library definition and dependencies.
  project import     Install a definition from a file or another workspace.
  project export     Export a portable bundle.
  project design     Design a projection from a goal with AI.
  project review     Audit published rows with AI.
  project enhance    Propose a version using review feedback.
  project build      Plan, resume or publish a versioned set of projections.
  project status     Compare a published set with HEAD.
  project read       Read a file or search a published set.
  project validate   Replay Git snapshots and compare with a clean rebuild.
  instance           Manage projection instances, context and consistency checks.
  refine             Discover, review and publish source-backed improvements.
  search <query>     Find accepted artifacts and relevant sections.
  artifact <uuid>    Read an artifact, review decisions and assertions.
  relations <uuid>   Explore links with --depth <n>.
  timeline [uuid]    Read occurrences or use --chronological, --from and --to.
  context <query>    Collect cited Markdown with --budget <tokens>.
  research <question> Investigate accepted sources over multiple rounds and verify claims.
  ask <question>     Ask AI about accepted knowledge and cite original passages.
  history <id>       Show committed revisions and analyses for a document.
  show <id>          Read a historical revision without switching branches.
  diff <id>          Compare two committed document revisions.
  help               Show this help.
`

const initUsage = "Usage: genesis init [directory] [--name <name>] [--profile <names>] [--flatbuffers | --json]"

// Run executes a Genesis command and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	var formatErr error
	args, stdout, formatErr = outputFormat(args, stdout)
	if formatErr != nil {
		fmt.Fprintln(stderr, formatErr)
		return 2
	}
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "source":
		return runSourcePage(args[1:], stdout, stderr)
	case "serve":
		return runServe(args[1:], stdout, stderr)
	case "version", "--version":
		if len(args) == 2 && args[1] == "--json" {
			return writeResultJSON(stdout, stderr, "version", map[string]string{"version": Version})
		}
		fmt.Fprintln(stdout, "genesis", Version)
		return 0
	case "doctor", "setup", "services":
		return runSystem(args[0], args[1:], stdout, stderr)
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "add":
		return runAdd(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "status", "plan", "process":
		return runWorkflow(args[0], args[1:], stdout, stderr)
	case "gc":
		return runGC(args[1:], stdout, stderr)
	case "workspace":
		return runWorkspace(args[1:], stdout, stderr)
	case "schema":
		return runSchema(args[1:], stdout, stderr)
	case "skills":
		return runSkills(args[1:], stdout, stderr)
	case "ai":
		return runAI(args[1:], stdout, stderr)
	case "research":
		return runResearch(args[1:], stdout, stderr)
	case "ask":
		return runAsk(args[1:], stdout, stderr)
	case "search", "artifact", "relations", "timeline", "context":
		return runNavigation(args[0], args[1:], stdout, stderr)
	case "retrieve", "rg", "outline":
		return runIndexes(args[0], args[1:], stdout, stderr)
	case "graph":
		return runIndexes("graph", args[1:], stdout, stderr)
	case "instance":
		return runInstance(args[1:], stdout, stderr)
	case "refine":
		return runRefine(args[1:], stdout, stderr)
	case "analyze", "project":
		if args[0] == "project" && len(args) > 1 {
			switch args[1] {
			case "init", "publish":
				return runStandalone(args[1], args[2:], stdout, stderr)
			case "list", "build", "status", "read", "registry", "use", "import", "export", "design", "review", "enhance":
				return runProjections(args[1], args[2:], stdout, stderr)
			}
		}
		if args[0] == "project" && len(args) > 1 && args[1] == "validate" {
			return runValidation(args[2:], stdout, stderr)
		}
		if args[0] == "project" && len(args) > 1 && (args[1] == "indexes" || args[1] == "sqlite") {
			return runIndexes("project."+args[1], args[2:], stdout, stderr)
		}
		if args[0] == "project" && len(args) > 1 && args[1] == "knowledge" {
			return runNavigation("project.knowledge", args[2:], stdout, stderr)
		}
		return runAnalysis(args[0], args[1:], stdout, stderr)
	case "knowledge":
		if len(args) > 1 && (args[1] == "delta" || args[1] == "discover" || args[1] == "temporal" || args[1] == "structural-discovery" || args[1] == "temporal-discovery" || args[1] == "reconcile") {
			return runWorkflow("knowledge."+args[1], args[2:], stdout, stderr)
		}
		return runKnowledge(args[1:], stdout, stderr)
	case "history", "show", "diff":
		if args[0] == "diff" {
			for i, arg := range args[1:] {
				if arg == "--knowledge" {
					return runWorkflow("knowledge.delta", append(append([]string{}, args[1:i+1]...), args[i+2:]...), stdout, stderr)
				}
			}
		}
		return runHistory(args[0], args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "genesis: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func runInit(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("genesis init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, initUsage) }
	name := flags.String("name", "", "Name in the workspace registry.")
	asJSON := flags.Bool("json", false, "Print the registration.")
	var profiles []string
	flags.Func("profile", "Comma-separated schema profiles.", func(s string) error { profiles = append(profiles, profileNames(s)...); return nil })
	directory, err := parseDirectory(flags, args)
	if err != nil {
		return flagExitCode(err)
	}
	result, err := genesis.Invoke(context.Background(), "init", genesis.Input{Directory: directory, Name: *name, Profiles: profiles}, nil)
	if err != nil {
		fmt.Fprintf(stderr, "genesis init: %v\n", err)
		return 1
	}
	registration := result.(genesis.Registration)
	if *asJSON {
		return writeResultJSON(stdout, stderr, "init", registration)
	}
	fmt.Fprintf(stdout, "Genesis workspace ready at %s (registered as %s)\n", registration.Path, registration.Name)
	return 0
}
