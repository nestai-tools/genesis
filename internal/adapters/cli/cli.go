package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/nestai-tools/genesis"
)

const usage = `Usage: genesis <command>

Commands:
  init [directory]   Initialize and register a workspace.
  add <file>         Import a document into the current or selected workspace.
  list               Show list options for documents and registered workspaces.
  workspace          Register or unregister an existing workspace.
  skills             List embedded skills and UI actions.
  ai                 Check login or test Codex and Claude.
  analyze <id>       Build structure, match images to text or propose knowledge.
  knowledge          Review, revise, accept or cross-check workspace knowledge.
  project markdown   Rebuild a document's Markdown without AI.
  project media      Extract embedded images from the current revision.
  project knowledge  Plan or build the workspace projections.
  search <query>     Find accepted artifacts and relevant sections.
  artifact <uuid>    Read an artifact, review decisions and assertions.
  relations <uuid>   Explore links with --depth <n>.
  timeline <uuid>    Read occurrences in document order.
  context <query>    Collect cited Markdown with --budget <tokens>.
  ask <question>     Ask AI about accepted knowledge and cite original passages.
  history <id>       Show committed revisions and analyses for a document.
  show <id>          Read a historical revision without switching branches.
  diff <id>          Compare two committed document revisions.
  help               Show this help.
`

const initUsage = "Usage: genesis init [directory] [--name <name>]"

// Run executes a Genesis command and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "add":
		return runAdd(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "workspace":
		return runWorkspace(args[1:], stdout, stderr)
	case "skills":
		return runSkills(args[1:], stdout, stderr)
	case "ai":
		return runAI(args[1:], stdout, stderr)
	case "ask":
		return runAsk(args[1:], stdout, stderr)
	case "search", "artifact", "relations", "timeline", "context":
		return runNavigation(args[0], args[1:], stdout, stderr)
	case "analyze", "project":
		if args[0] == "project" && len(args) > 1 && args[1] == "knowledge" {
			return runNavigation("project.knowledge", args[2:], stdout, stderr)
		}
		return runAnalysis(args[0], args[1:], stdout, stderr)
	case "knowledge":
		return runKnowledge(args[1:], stdout, stderr)
	case "history", "show", "diff":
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
	directory, err := parseDirectory(flags, args)
	if err != nil {
		return flagExitCode(err)
	}
	registration, err := genesis.Init(directory, *name)
	if err != nil {
		fmt.Fprintf(stderr, "genesis init: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Genesis workspace ready at %s (registered as %s)\n", registration.Path, registration.Name)
	return 0
}
