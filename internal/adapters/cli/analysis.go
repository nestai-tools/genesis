package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/system"
	"github.com/nestai-tools/genesis/skills"
)

const analyzeUsage = `Usage: genesis analyze <id> [--workspace <name>] [--stage structure|knowledge|media]
  [--provider codex|claude|api] [--model <model>] [--effort low|medium|high|xhigh|max]
  [--language <language>] [--json]
  --prepare                       Return the next task as JSON for this agent.
  --submit <file> --ticket <hash> Validate one agent response and return JSON.
  --parallel                      Prepare independent analysis parts or submit
                                  their reviewed JSON array in source order.
  --validate-only                 Check saved structure or a parallel submission
                                  without publishing or calling a provider.
Default: structure, using workspace AI settings. Provider mode sends document batches to the selected provider.`
const projectUsage = `Usage: genesis project markdown <id> [--workspace <name>] [--json]
       genesis project media <id> [--workspace <name>] [--json]
       genesis project knowledge [--plan] [--rebuild] [--workspace <name>] [--json]
       genesis project init <name or directory> [--workspace <name>] [--from recipe.json] [--no-git]
       genesis project publish <directory> [--workspace <name>] [--plan] [--rebuild]
       genesis project list [--workspace <name>] [--json]
       genesis project registry [--workspace <name>] [--json]
       genesis project use <name[@version]> [--migrate] [--plan] [--allow-ai|--disable-ai]
       genesis project import <file> | <name> --from <workspace> [--migrate] [--plan]
       genesis project export <name> [--out <file>]
       genesis project design <name> --prompt <goal> [--profile <profile>] [--version x.y.z] [--base id@x.y.z] [--auto] [--apply]
       genesis project review <name> [--prompt <goal>] [--workers N]
       genesis project enhance <name> --version x.y.z [--prompt <goal>]
       genesis project build <name> [--plan] [--rebuild] [--workers N] [--backend none|neo4j] [--ai] [--workspace <name>] [--json]
       genesis project status <name> [--workspace <name>] [--json]
       genesis project read <name> <file> [--workspace <name>] [--json]
       genesis project read <name> --query <query> [--limit N] [--workspace <name>] [--json]
       genesis project indexes [--backend neo4j] [--status | --disable | --rebuild] [--workspace <name>] [--json]
       genesis project sqlite [--status | --rebuild] [--workspace <name>] [--json]
       genesis project validate [--commit <sha>]... [--indexes] [--query <query>]... [--limit N] [--workspace <name>] [--json]
Use --workspace and --json on each command. Design, review and enhance support --prepare or --submit <file> --ticket <hash> for agent mode. Provider mode sends task data to AI. Use build --ai for semantic outputs.`
const aiUsage = `Usage:
  genesis ai connect --grantoza <directory> [--model <id>] [--json]
  genesis ai efforts --provider codex|claude|api --model <id> [--workspace <name>] [--json]
  genesis ai models [--workspace <name>] [--provider codex|claude|api] [--json]
  genesis ai status [--provider codex|claude|api] [--json]
  genesis ai test --provider codex|claude|api [--model <model>] [--effort <level>] [--json]`

func fail(stderr io.Writer, command string, err error) int {
	fmt.Fprintf(stderr, "genesis %s: %v\n", command, err)
	return 1
}

func runSkills(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("genesis skills", flag.ContinueOnError)
	flags.SetOutput(stderr)
	asJSON := flags.Bool("json", false, "Write JSON output.")
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	if *asJSON {
		return writeResultJSON(stdout, stderr, "skills", skills.Actions())
	}
	listed := make(map[string]bool)
	for _, a := range skills.Actions() {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", a.Skill, a.ID, a.Label)
		listed[a.Skill] = true
	}
	for _, name := range skills.Names() {
		if !listed[name] {
			fmt.Fprintf(stdout, "%s\t-\tAgent instructions only\n", name)
		}
	}
	return 0
}

func runAI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" || args[0] == "-h" {
		fmt.Fprintln(stdout, aiUsage)
		return 0
	}
	flags := flag.NewFlagSet("genesis ai", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, aiUsage) }
	asJSON := flags.Bool("json", false, "Write JSON output.")
	var workspace, grantoza string
	if args[0] == "connect" {
		flags.StringVar(&grantoza, "grantoza", "", "Grantoza root containing .panel.")
	}
	if args[0] == "models" || args[0] == "efforts" {
		flags.StringVar(&workspace, "workspace", "", "Registered workspace.")
	}
	provider := flags.String("provider", "", "Local provider.")
	model := flags.String("model", "default", "Model ID.")
	effort := flags.String("effort", "", "Reasoning effort.")
	if err := flags.Parse(args[1:]); err != nil {
		return flagExitCode(err)
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	ctx := context.Background()
	switch args[0] {
	case "connect":
		if grantoza == "" || (*provider != "" && *provider != "api") || *effort != "" {
			flags.Usage()
			return 2
		}
		selected, err := ai.ConnectGrantoza(ctx, grantoza, *model)
		if err != nil {
			return fail(stderr, "ai connect", err)
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "ai connect", map[string]string{"provider": "api", "model": selected})
		}
		fmt.Fprintf(stdout, "api connected · model %s\n", selected)
		return 0
	case "efforts":
		if (*provider != "api" && *provider != "codex" && *provider != "claude") || *model == "" || *model == "default" || *effort != "" {
			flags.Usage()
			return 2
		}
		root, err := genesis.Resolve(workspace)
		if err != nil && (workspace != "" || root != "") {
			return fail(stderr, "ai efforts", err)
		}
		profiles, err := ai.LoadEfforts(ctx, root, *provider)
		if err != nil {
			return fail(stderr, "ai efforts", err)
		}
		cap, ok := profiles[*model]
		if !ok {
			cap = ai.EffortSet{Levels: []string{}, Source: "unknown"}
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "ai efforts", cap)
		}
		fmt.Fprintf(stdout, "%s/%s · %s · %s\n", *provider, *model, cap.Source, strings.Join(cap.Levels, ", "))
		if r := cap.Roles; r != nil {
			fmt.Fprintf(stdout, "helper=%s easy=%s normal=%s hard=%s rescue=%s · %s\n", r.Helper, r.Easy, r.Normal, r.Hard, r.Rescue, cap.RolesSource)
		}
		return 0
	case "models":
		if *provider != "" && *provider != "codex" && *provider != "claude" && *provider != "api" || *model != "default" || *effort != "" {
			flags.Usage()
			return 2
		}
		root, err := genesis.Resolve(workspace)
		if err != nil && (workspace != "" || root != "") {
			return fail(stderr, "ai models", err)
		}
		value, err := genesis.Invoke(ctx, "ai.models", genesis.Input{Root: root}, nil)
		if err != nil {
			return fail(stderr, "ai models", err)
		}
		models := value.(ai.Models)
		if *provider != "" {
			for stage, pair := range models {
				if _, ok := pair[*provider]; !ok {
					delete(models, stage)
					continue
				}
				models[stage] = map[string]ai.StageModel{*provider: pair[*provider]}
			}
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "ai models", models)
		}
		w := tabwriter.NewWriter(stdout, 0, 4, 3, ' ', 0)
		fmt.Fprintln(w, "STAGE\tPROVIDER\tMODEL\tEFFORT")
		for _, stage := range slices.Sorted(maps.Keys(models)) {
			for _, name := range []string{"codex", "claude", "api"} {
				if m, ok := models[stage][name]; ok {
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", stage, name, m.Model, m.Effort)
				}
			}
		}
		if err := w.Flush(); err != nil {
			return fail(stderr, "ai models", err)
		}
		return 0
	case "status":
		names := []string{"codex", "claude", "api"}
		if *provider != "" {
			names = []string{*provider}
		}
		statuses := []ai.ProviderStatus{}
		for _, name := range names {
			status, err := ai.Status(ctx, name)
			if err != nil {
				return fail(stderr, "ai status", err)
			}
			statuses = append(statuses, status)
			if !*asJSON {
				fmt.Fprintf(stdout, "%s installed=%t logged_in=%t %s\n", name, status.Installed, status.LoggedIn, status.Auth)
			}
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "ai status", statuses)
		}
	case "test":
		if *provider == "" {
			flags.Usage()
			return 2
		}
		if err := ai.Test(ctx, analysis.Settings{Provider: *provider, Model: *model, Effort: *effort}); err != nil {
			return fail(stderr, "ai test", err)
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "ai test", map[string]string{"provider": *provider, "status": "ok"})
		}
		fmt.Fprintf(stdout, "%s OK\n", *provider)
	default:
		flags.Usage()
		return 2
	}
	return 0
}

func localModel(root, stage string, settings *analysis.Settings, defaults analysis.Settings) (analysis.Generate, error) {
	explicit := settings.Provider != ""
	models, err := ai.LoadModels(root, defaults)
	if err != nil {
		return nil, err
	}
	requested := settings.Effort
	*settings, err = models.Select(stage, *settings, defaults)
	if err != nil {
		return nil, err
	}
	generate, err := configuredModel(*settings, explicit)
	if err != nil {
		return nil, err
	}
	// Select normalizes "default" to medium. Preserve whether that profile
	// came from an automatic selection or an explicit workspace/CLI pin.
	if settings.Provider == "api" && ai.IsNanoModel(settings.Model) &&
		(requested == "default" || requested == "" && models[stage]["api"].Effort == "default") {
		catalog, err := ai.LoadEfforts(context.Background(), root, "api")
		if err != nil {
			return nil, err
		}
		if catalog[settings.Model].RolesSource == "automatic" {
			model := settings.Model
			return func(ctx context.Context, t analysis.Task) (json.RawMessage, error) {
				return generate(analysis.WithTaskPlanning(ctx, model), t)
			}, nil
		}
	}
	return generate, nil
}

func configuredModel(settings analysis.Settings, explicit bool) (analysis.Generate, error) {
	return configuredEffortModel(settings, explicit, nil)
}
func configuredEffortModel(settings analysis.Settings, explicit bool, catalog ai.EffortCatalog) (analysis.Generate, error) {
	cfg, err := system.Load()
	if err != nil {
		return nil, err
	}
	if cfg.Mode == "core" && !explicit {
		// Local steps, including deterministic SDK builds, can finish without inference.
		return func(context.Context, analysis.Task) (json.RawMessage, error) {
			return nil, fmt.Errorf("Core mode: select --provider codex, --provider claude or --provider api, or run genesis setup --mode ai")
		}, nil
	}
	return catalog.Local(settings)
}

func processProviders(root string, flags, defaults analysis.Settings) (map[string]analysis.StageProvider, error) {
	return processProvidersWithFallback(root, flags, defaults, "")
}

func processProvidersWithFallback(root string, flags, defaults analysis.Settings, backup string) (map[string]analysis.StageProvider, error) {
	if strings.HasPrefix(backup, "-") || strings.ContainsAny(backup, " \t\r\n") || backup == "default" {
		return nil, fmt.Errorf("invalid fallback model")
	}
	models, err := ai.LoadModels(root, defaults)
	if err != nil {
		return nil, err
	}
	choices := map[string]analysis.StageProvider{}
	for stage := range models {
		selection := flags
		if stage == "knowledge.verify.system-one" {
			provider := flags.Provider
			if provider == "" {
				provider = defaults.Provider
			}
			if _, ok := models[stage][provider]; !ok {
				continue
			}
			// An extraction override must not replace the decision model.
			selection.Model, selection.Effort = "", ""
		}
		settings, err := models.Select(stage, selection, defaults)
		if err != nil {
			return nil, err
		}
		generate, err := configuredModel(settings, flags.Provider != "")
		if err != nil {
			return nil, err
		}
		choices[stage] = analysis.StageProvider{Settings: settings, Generate: generate}
	}
	// Model IDs are opaque. Use the provider's designated high-tier review
	// and recovery profiles, never sort names or silently switch providers.
	for _, stage := range []string{"schema.discover", "schema.review", "analyze.knowledge"} {
		primary := choices[stage].Settings
		key := stage + ".fallback"
		delete(choices, key)
		if backup == "off" {
			continue
		}
		profiles := []string{"analyze.knowledge.fallback", "knowledge.verify", "schema.review"}
		if stage == "schema.discover" || stage == "schema.review" {
			profiles = []string{"schema.review", "analyze.knowledge.fallback", "knowledge.verify"}
		}
		var strongest analysis.Settings

		for _, profile := range profiles {
			fb, e := models.Select(profile, analysis.Settings{Provider: primary.Provider, Language: primary.Language, Model: backup}, defaults)
			if e != nil {
				return nil, e
			}
			if fb.Model == "default" || fb.Model == primary.Model {
				if backup != "" {
					break
				}
				continue
			}
			if fb.Provider == "api" && backup == "" && models[profile]["api"] == models[stage]["api"] && flags.Model != "" {
				continue
			}
			if fb.Effort == "" {
				fb.Effort = primary.Effort
			}
			if strongest.Model == "" || ai.EffortRank(fb.Effort) > ai.EffortRank(strongest.Effort) {
				strongest = fb
			}
		}
		if strongest.Model != "" {
			gen, e := configuredModel(strongest, flags.Provider != "")
			if e != nil {
				return nil, e
			}
			choices[key] = analysis.StageProvider{Settings: strongest, Generate: gen}
		}
	}
	if prior, ok := models.PriorKnowledge(choices["analyze.knowledge"].Settings); ok {
		choices["analyze.knowledge.reuse"] = analysis.StageProvider{Settings: prior}
	}
	return choices, nil
}

func runAnalysis(command string, args []string, stdout, stderr io.Writer) int {
	usage := analyzeUsage
	media := false
	if command == "project" {
		usage = projectUsage
		if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		media = args[0] == "media"
		if args[0] != "markdown" && !media {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		args = args[1:]
	}
	flags := flag.NewFlagSet("genesis "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, usage) }
	selected := flags.String("workspace", "", "Registered workspace.")
	asJSON := flags.Bool("json", false, "Write JSON output.")
	var opt analysis.Options
	var prepare bool
	var submit string
	if command == "analyze" {
		flags.StringVar(&opt.Stage, "stage", "structure", "Analysis stage.")
		flags.StringVar(&opt.Provider, "provider", "", "Local provider.")
		flags.StringVar(&opt.Model, "model", "", "Model ID.")
		flags.StringVar(&opt.Effort, "effort", "", "Reasoning effort.")
		flags.StringVar(&opt.Language, "language", "", "Output language.")
		flags.BoolVar(&prepare, "prepare", false, "Prepare next task.")
		flags.BoolVar(&opt.Parallel, "parallel", false, "Exchange all analysis parts with the coordinating agent.")
		flags.BoolVar(&opt.ValidateOnly, "validate-only", false, "Check saved structure or a parallel submission.")
		flags.StringVar(&submit, "submit", "", "GNS1 or JSON response file.")
		flags.StringVar(&opt.Ticket, "ticket", "", "Task ticket.")
	}
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	opt.ID = flags.Arg(0)
	if err := flags.Parse(flags.Args()[1:]); err != nil {
		return flagExitCode(err)
	}
	agent := prepare || submit != "" || opt.ValidateOnly
	if (opt.Parallel && !agent) ||
		(opt.ValidateOnly && ((!opt.Parallel && opt.Stage != "structure") || prepare || opt.Parallel != (submit != ""))) {
		flags.Usage()
		return 2
	}
	if flags.NArg() != 0 || prepare && submit != "" || (submit == "") != (opt.Ticket == "") || agent && (opt.Provider != "" || opt.Effort != "") {
		flags.Usage()
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, command, err)
	}
	if media {
		result, err := genesis.ProjectMedia(root, opt.ID)
		if err != nil {
			return fail(stderr, "project media", err)
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "project media", result)
		}
		fmt.Fprintf(stdout, "%s r%d · %d images · %d occurrences\n", result.ID, result.Revision, result.Images, result.Occurrences)
		if result.Index != "" {
			fmt.Fprintln(stdout, result.Index)
		}
		return 0
	}
	var result analysis.Result
	if command == "project" {
		result, err = analysis.Project(root, opt.ID)
	} else {
		defaults, errConfig := analysis.Defaults(root)
		if errConfig != nil {
			return fail(stderr, command, errConfig)
		}
		if opt.Language == "" {
			opt.Language = defaults.Language
		}
		var generate analysis.Generate
		if agent {
			if submit != "" {
				opt.Answer, err = os.ReadFile(submit)
				if err != nil {
					return fail(stderr, command, err)
				}
			}
		} else {
			generate, err = localModel(root, "analyze."+opt.Stage, &opt.Settings, defaults)
			if err != nil {
				return fail(stderr, command, err)
			}
		}
		result, err = analysis.Analyze(context.Background(), root, opt, generate)
	}
	if err != nil {
		return fail(stderr, command, err)
	}
	if *asJSON || agent {
		return writeResultJSON(stdout, stderr, command, result)
	}
	fmt.Fprintf(stdout, "%s r%d %s (%s)\n", result.ID, result.Revision, result.Stage, result.Status)
	if result.Path != "" {
		fmt.Fprintln(stdout, result.Path)
	}
	if result.Index != "" {
		fmt.Fprintln(stdout, result.Index)
	}
	return 0
}

func runSourcePage(args []string, stdout, stderr io.Writer) int {
	const cmd = "source page"
	flags := flag.NewFlagSet("genesis "+cmd, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, "Usage: genesis source page <id> --page N [--workspace NAME] [--json]") }
	if len(args) == 0 || args[0] != "page" {
		flags.Usage()
		if len(args) > 0 && args[0] == "--help" {
			return 0
		}
		return 2
	}
	selected := flags.String("workspace", "", "Registered workspace.")
	page := flags.Int("page", 0, "Physical page, starting at 1.")
	asJSON := flags.Bool("json", false, "Print the verified page metadata.")
	if err := flags.Parse(args[1:]); err != nil {
		return flagExitCode(err)
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	id := flags.Arg(0)
	if err := flags.Parse(flags.Args()[1:]); err != nil {
		return flagExitCode(err)
	}
	if flags.NArg() != 0 || *page < 1 {
		flags.Usage()
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, cmd, err)
	}
	img, err := analysis.SourcePage(context.Background(), root, id, *page)
	if err != nil {
		return fail(stderr, cmd, err)
	}
	img.PNG = nil
	img.Path = filepath.Join(root, img.Path)
	if *asJSON {
		return writeResultJSON(stdout, stderr, cmd, img)
	}
	fmt.Fprintln(stdout, img.Path)
	return 0
}
