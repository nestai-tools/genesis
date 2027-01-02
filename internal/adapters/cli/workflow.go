package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/watchui"
)

func progressContext(ctx context.Context, stderr io.Writer) context.Context {
	var last string
	return analysis.WithProgress(ctx, func(p analysis.Progress) {
		if line := progressLine(&p); line != last {
			fmt.Fprintln(stderr, line)
			last = line
		}
	})
}

func runWorkflow(action string, args []string, stdout, stderr io.Writer) int {
	var in genesis.Input
	var prepare, dry, watch, retryBlocked bool
	var view watchOptions
	var submit, ocrConfig, ocrApproval string
	command := strings.ReplaceAll(action, ".", " ")
	flags := flag.NewFlagSet("genesis "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	delta := action == "knowledge.delta"
	reviewable := action == "knowledge.discover" || action == "knowledge.temporal" || action == "knowledge.structural-discovery" || action == "knowledge.temporal-discovery" || action == "knowledge.reconcile"
	if action == "knowledge.structural-discovery" || action == "knowledge.temporal-discovery" || action == "knowledge.discover" {
		flags.BoolVar(&in.Plan, "plan", false, "Preview candidate groups locally without calling AI.")
	}
	if action == "knowledge.temporal-discovery" {
		flags.BoolVar(&retryBlocked, "retry-blocked", false, "Retry the last blocked Temporal Discovery with its original model and validated cache. Add --plan to check locally.")
		flags.StringVar(&in.RetryRun, "expect-run", "", "With --retry-blocked, require this specific blocked run ID.")
	}
	execute := delta || reviewable || action == "process" || strings.HasPrefix(action, "schema.")
	if reviewable {
		flags.StringVar(&in.Reason, "reason", "", "Reason for correcting the verdict.")
		in.Override = map[string]string{}
		choices := []string{"accept", "reject", "ambiguous"}
		if action == "knowledge.reconcile" {
			choices = []string{"conflict", "changed", "compatible", "equivalent", "ambiguous", "unrelated"}
		}
		flags.Func("override", "Correct a decision with UUID="+strings.Join(choices, "|")+". Repeat for more decisions.", func(value string) error {
			id, d, ok := strings.Cut(value, "=")
			if !ok || id == "" || in.Override[id] != "" || !slices.Contains(choices, d) {
				return fmt.Errorf("expected a unique UUID=%s", strings.Join(choices, "|"))
			}
			in.Override[id] = d
			return nil
		})
	}
	selected := flags.String("workspace", "", "Registered workspace.")
	asJSON := flags.Bool("json", false, "Write JSON.")
	if action == "status" {
		flags.IntVar(&view.workers, "workers", 1, "Initial AI worker limit for a step started in watch (1..32). Use -/+ to change a live run.")
		flags.BoolVar(&watch, "watch", false, "Open the terminal dashboard (arrows and Enter for next step, p pause, r resume, q quit). With --json, stream workspace snapshots as JSON Lines.")
		flags.BoolVar(&view.ai, "ai", false, "With --watch, ask AI once to compose the dashboard from aggregate metrics.")
		flags.StringVar(&view.provider, "provider", "", "Layout provider for --watch --ai (codex, claude or api).")
		flags.BoolVar(&view.a2ui, "a2ui", false, "With --watch, stream A2UI 1.0 messages as JSON Lines.")
	}
	if delta {
		flags.IntVar(&in.From, "from", 0, "Earlier accepted revision (default previous).")
		flags.IntVar(&in.To, "to", 0, "Later accepted revision (default current).")
	}
	if action == "plan" || action == "process" {
		flags.StringVar(&ocrConfig, "ocr-config", os.Getenv("GENESIS_OCR_CONFIG"), "Absolute path to OCR settings, or off.")
		if action == "process" {
			flags.StringVar(&ocrApproval, "approve-ocr", "", "Approve the external OCR scope printed by --dry-run.")
		}
		flags.Func("until", "Stop after publishing searchable sections (structure) or drafting proposals (knowledge), before approval.", func(value string) error {
			if value != "structure" && value != "knowledge" {
				return fmt.Errorf("expected structure or knowledge")
			}
			in.Until = value
			return nil
		})
		flags.BoolVar(&in.Reconcile, "reconcile", false, "Include full comparison of claims about shared subjects across documents after Temporal.")
	}
	if action == "process" {
		policy := analysis.DefaultRecovery()
		in.Recovery = &policy
		flags.IntVar(&policy.Attempts, "auto-resume", policy.Attempts, "Automatic resumes after blocked batches without fresh results (0 disables).")
		flags.DurationVar(&policy.Delay, "resume-delay", policy.Delay, "Wait after blocked batches, e.g. 15m.")
		flags.BoolVar(&policy.AdaptiveWorkers, "adaptive-workers", policy.AdaptiveWorkers, "Reduce concurrency on provider timeouts and restore it gradually after validated results.")
		flags.IntVar(&policy.WorkerStart, "worker-start", 0, "Initial adaptive concurrency, up to --workers (0 starts at the ceiling).")
		flags.IntVar(&policy.WorkerSuccesses, "worker-successes", policy.WorkerSuccesses, "Consecutive fresh validated replies required to raise concurrency by up to two (0 disables increases).")
		flags.DurationVar(&policy.WorkerCooldown, "worker-cooldown", policy.WorkerCooldown, "Minimum time after a timeout or limit change before raising concurrency.")
		flags.StringVar(&in.FallbackModel, "fallback-model", "", "Same-provider backup for exhausted schema and knowledge batches (off disables).")
		flags.BoolVar(&in.NextOnly, "next", false, "Run only the next planned step, grouping independent documents for structure and extraction.")
		flags.BoolVar(&in.NoGraph, "no-graph", false, "Skip final Neo4j publication for this run.")
		flags.BoolVar(&in.ReviewSeries, "review-series", false, "With --next, auto-review and approve the current series in order. Update the Markdown projection after each approval. Stop before the next stage.")
		flags.StringVar(&in.ExpectedStep, "expect-step", "", "With --next, require this plan token from the dashboard.")
		flags.StringVar(&in.Reverify, "reverify", "", "Verify one pending change SHA again using its saved extraction, then stop.")
		flags.BoolVar(&in.PreferLow, "prefer-low", true, "Prefer easy extraction for text and check draft coverage when a helper and verification are available.")
		flags.BoolVar(&in.AdaptiveEffort, "adaptive-effort", true, "Plan effort and response budgets for supported AI tasks using model-specific capabilities.")
		flags.BoolVar(&in.SkipVerifyLow, "skip-verify-low", false, "Skip the automatic low-effort verification pass when System One is absent.")
		flags.BoolVar(&in.SkipVerification, "skip-verification", false, "Use legacy inline literal validation instead of the provider knowledge.verify phase.")
		flags.BoolVar(&in.SmartGrouping, "smart-grouping", false, "Plan knowledge groups from a compact outline (default maximum 16 sections).")
		flags.IntVar(&in.BatchSections, "batch-sections", 0, "Group 1..16 neighboring sections per extraction call (default 4).")
		flags.IntVar(&in.BatchBytes, "batch-bytes", 0, "Target source bytes per extraction batch (1..64000, default 16000, never cuts a block).")
		flags.BoolVar(&in.AdaptiveBatching, "adaptive-batching", false, "Adapt revision comparison batches. Extraction and identity review already use batching by default.")
		flags.BoolVar(&dry, "dry-run", false, "Preview the plan offline.")
		flags.BoolVar(&in.Parallel, "parallel", false, "Prepare independent analysis assignments for an agent.")
	}
	if action == "process" || action == "knowledge.discover" {
		flags.BoolVar(&in.DiscoveryFallback, "discovery-fallback", false, "Retry exhausted discovery groups once with the knowledge.verify model from the same provider.")
	}
	if execute {
		flags.IntVar(&in.Workers, "workers", 1, "Concurrent provider calls (1..32).")
		flags.StringVar(&in.Provider, "provider", "", "Local provider (codex, claude or api).")
		flags.StringVar(&in.Model, "model", "", "Model ID.")
		flags.StringVar(&in.Language, "language", "", "Output language.")
		flags.StringVar(&in.Effort, "effort", "", "Reasoning effort.")
		flags.BoolVar(&prepare, "prepare", false, "Advance to the next agent task and return JSON.")
		flags.StringVar(&submit, "submit", "", "Submit an agent response file and continue.")
		flags.StringVar(&in.Ticket, "ticket", "", "Ticket returned for this response.")
	}
	flags.Usage = func() {
		id := ""
		if delta {
			id = " <id>"
		}
		fmt.Fprintf(stderr, "Usage: genesis %s%s [options]\n", command, id)
		if action == "status" {
			fmt.Fprintln(stderr, "Press - or + to adjust WORKERS. LIVE changes this run. NEXT sets the limit for the next launch from watch.")
			fmt.Fprintln(stderr, "In watch, select a step with left/right. Enter may send inputs to the workspace provider. Review approves the displayed series and updates its Markdown pages.")
			fmt.Fprintln(stderr, "For blocked Temporal Discovery press r, then Enter to retry. During a pause, r resumes the current run.")
		}
		if action == "process" {
			fmt.Fprintln(stderr, "By default, processes all pending documents and automatically approves proposals. Use --until structure for structure and Markdown only, --until knowledge for proposals before review, --dry-run to preview.")
		}
		if execute {
			fmt.Fprintln(stderr, "Default mode sends inputs to the configured AI provider. Agent mode uses --prepare or --submit FILE --ticket TOKEN.")
		}
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if delta {
		if flags.NArg() == 0 {
			flags.Usage()
			return 2
		}
		in.ID = flags.Arg(0)
		if err := flags.Parse(flags.Args()[1:]); err != nil {
			return flagExitCode(err)
		}
	}
	agent := prepare || submit != ""
	if in.Reverify != "" && (agent || dry || in.NextOnly || in.SkipVerification || in.Until != "" || ocrConfig != "") {
		fmt.Fprintln(stderr, "--reverify requires provider mode without --dry-run, --next, --until, OCR or --skip-verification")
		return 2
	}
	if retryBlocked && (agent || len(in.Override) > 0 || in.Settings != (analysis.Settings{})) || in.RetryRun != "" && !retryBlocked {
		fmt.Fprintln(stderr, "Use --retry-blocked with the original settings, without provider, model, agent or override options.")
		return 2
	}
	if in.NextOnly && (agent || dry || in.Until != "") || (in.ExpectedStep != "" || in.ReviewSeries) && !in.NextOnly {
		flags.Usage()
		return 2
	}
	if in.Plan && (agent || in.Provider != "" || len(in.Override) > 0) {
		fmt.Fprintln(stderr, "Use --plan without a provider, agent ticket or override.")
		return 2
	}
	invalidSize, watchWorkers, explicitEffort := false, false, false
	flags.Visit(func(f *flag.Flag) {
		if (f.Name == "prefer-low" || f.Name == "adaptive-effort") && f.Value.String() == "true" {
			explicitEffort = true
		}
		if action == "status" && f.Name == "workers" {
			watchWorkers = true
		}
		if (f.Name == "batch-sections" || f.Name == "batch-bytes") && f.Value.String() == "0" {
			invalidSize = true
		}
	})
	if watchWorkers && (!watch || view.workers < 1 || view.workers > 32 || view.a2ui || *asJSON) {
		fmt.Fprintln(stderr, "Use --workers 1..32 with interactive status --watch.")
		return 2
	}
	if in.DiscoveryFallback && (agent || dry || len(in.Override) > 0) {
		flags.Usage()
		return 2
	}
	// Agents supply their own answers. Only provider runs have effort defaults.
	// Grantoza always passes the selected level, including the default.
	// Keep knowledge routing active on standard Nano runs. FAST and EXTREME
	// are explicit fixed runs unless adaptive routing is requested.
	pinned := in.Provider == "api" && ai.IsNanoModel(in.Model) && (in.Effort == "fast" || in.Effort == "extreme" || in.Effort == "max")
	if (agent || pinned) && !explicitEffort {
		in.AdaptiveEffort = false
	}
	in.PreferLow = in.AdaptiveEffort && in.PreferLow
	if invalidSize || agent && (in.SmartGrouping || in.AdaptiveEffort || in.AdaptiveBatching || in.BatchSections != 0 || in.BatchBytes != 0) || in.BatchSections < 0 || in.BatchSections > 16 || in.BatchBytes < 0 || in.BatchBytes > 64000 {
		fmt.Fprintln(stderr, "Batching requires a provider, --batch-sections 1..16 and --batch-bytes 1..64000.")
		return 2
	}
	badAgent := prepare && submit != "" || (submit == "") != (in.Ticket == "") ||
		agent && (dry || in.Provider != "" || in.Effort != "") || in.Parallel && !agent
	if in.Recovery != nil {
		if err := in.Recovery.ValidateForWorkers(in.Workers); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	badSize := execute && (in.Workers < 1 || in.Workers > 32)
	override := len(in.Override) > 0
	if override && (agent || in.Provider != "" || strings.TrimSpace(in.Reason) == "") || !override && in.Reason != "" {
		fmt.Fprintln(stderr, "Use --override with --reason and without a provider or agent ticket.")
		return 2
	}
	if flags.NArg() != 0 || badAgent || badSize || in.From < 0 || in.To < 0 {
		flags.Usage()
		return 2
	}
	if (view.ai || view.a2ui) && (!watch || *asJSON) || view.provider != "" && !view.ai {
		fmt.Fprintln(stderr, "Use --ai or --a2ui with status --watch and without --json. A layout --provider requires --ai.")
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, command, err)
	}
	in.Root = root
	if retryBlocked {
		p, err := analysis.ReadProgress(root)
		if err != nil {
			return fail(stderr, command, err)
		}
		if !p.CanRetryTimeDiscovery() || in.RetryRun != "" && p.RunID != in.RetryRun {
			fmt.Fprintln(stderr, "No matching blocked Temporal Discovery run. Refresh status.")
			return 1
		}
		in.RetryRun = p.RunID
		in.Settings = *p.Model
		if in.Effort == "" {
			in.Effort = "default"
		}
	}
	if watch {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		view.json = *asJSON
		if err := watchStatus(ctx, root, stdout, stderr, view, time.Second); err != nil && ctx.Err() == nil {
			return fail(stderr, command, err)
		}
		return 0
	}
	var generate analysis.Generate
	if dry || action == "plan" {
		in.Plan = true
		action = "plan"
	} else if execute && !agent && !override && !in.Plan {
		generate, err = prepareProvider(action, &in)
		if err != nil {
			return fail(stderr, command, err)
		}
	} else if submit != "" {
		in.Answer, err = os.ReadFile(submit)
		if err != nil {
			return fail(stderr, command, err)
		}
	}
	ctx := context.Background()
	if generate != nil {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		ctx = analysis.WithWorkerControl(ctx)
	}
	if (action == "process" || reviewable || strings.HasPrefix(action, "schema.")) && generate != nil && !*asJSON {
		ctx = progressContext(ctx, stderr)
	}
	if ocrConfig != "" {
		ctx, err = analysis.WithOCR(ctx, ocrConfig, ocrApproval)
		if err != nil {
			return fail(stderr, command, err)
		}
	}
	result, err := genesis.Invoke(ctx, action, in, generate)
	if err != nil {
		return fail(stderr, command, err)
	}
	if agent || *asJSON {
		return writeResultJSON(stdout, stderr, command, result)
	}
	switch r := result.(type) {
	case analysis.SchemaResult:
		printSchema(stdout, r)
	case analysis.WorkspaceStatus:
		showStatus(stdout, r)
	case analysis.WorkPlan:
		showStatus(stdout, r.WorkspaceStatus)
		if p := r.OCR; p != nil {
			fmt.Fprintf(stdout, "OCR · %s · %d pages\n", p.Engine, p.Pages)
			for _, d := range r.Documents {
				if pages := p.Documents[d.ID]; len(pages) > 0 {
					fmt.Fprintf(stdout, "  %s · %v\n", d.ID, pages)
				}
			}
			if p.Approval != "" {
				fmt.Fprintf(stdout, "External OCR · %s · --approve-ocr %s\n", p.Endpoint, p.Approval)
			}
		}
		fmt.Fprintf(stdout, "\nEstimated input ~%d tokens", r.Tokens)
		fmt.Fprintln(stdout)
		for i, s := range r.Steps {
			fmt.Fprintf(stdout, "%2d. %s %s", i+1, s.Action, s.ID)
			if s.Change != "" {
				fmt.Fprintf(stdout, " %s", s.Change)
			}
			if s.To > 0 {
				fmt.Fprintf(stdout, " r%d → r%d", s.From, s.To)
			}
			if s.Local {
				fmt.Fprint(stdout, " (local · reuse structure scans)")
			}
			if s.Tokens > 0 {
				fmt.Fprintf(stdout, " (~%d tokens)", s.Tokens)
			}
			fmt.Fprintln(stdout)
		}
		for _, d := range r.Documents {
			if ids := r.Candidates[d.ID]; len(ids) > 0 {
				names := []string{}
				for _, id := range ids[:min(len(ids), 5)] {
					names = append(names, strings.Join(strings.Fields(r.Labels[id]), " "))
				}
				if len(ids) > 5 {
					names = append(names, "…")
				}
				fmt.Fprintf(stdout, "Candidates for %s (%d) · %s\n", d.ID, len(ids), strings.Join(names, ", "))
			}
		}
	case analysis.ProcessResult:
		for _, s := range r.Completed {
			fmt.Fprintf(stdout, "✓ %s %s %s\n", s.Action, s.ID, s.Index)
		}
		showStatus(stdout, r.State)
		if r.Graph != nil {
			fmt.Fprintf(stdout, "Neo4j · %s\n", r.Graph.Status)
		}
	case analysis.SynthesisResult:
		if action == "knowledge.structural-discovery" && r.Status == "planned" {
			if r.Counts["global"] > 0 && r.Index != "" {
				fmt.Fprintf(stdout, "Global structural review · %d items · %d existing decisions · %d pages available on demand · 0 local batches to repeat\n%s\n", r.Counts["items"], r.Counts["subjects"], r.Counts["pages"], r.Index)
				break
			}
			if r.Counts["global"] > 0 {
				fmt.Fprintln(stdout, "Includes global structural review and verification of proposed changes.")
			}
			fmt.Fprintf(stdout, "Structural discovery · %d subjects · %d documents · %d groups + %d reviews\n", r.Counts["subjects"], r.Counts["documents"], r.Counts["groups"], r.Counts["groups"])
			if r.Index != "" {
				fmt.Fprintln(stdout, r.Index)
			}
			break
		}
		if r.Status == "planned" {
			if r.Counts["blocked"] > 0 {
				fmt.Fprintf(stdout, "Temporal discovery · %d/%d validated · %d blocked · %d findings to review (%d below high confidence)\n", r.Counts["validated"], r.Counts["batches"], r.Counts["blocked"], r.Counts["findings"], r.Counts["restricted"])
				break
			}
			if r.Index != "" {
				fmt.Fprintf(stdout, "Temporal discovery · current report · 0 new groups\n%s\n", r.Index)
				break
			}
			fmt.Fprintf(stdout, "Temporal discovery · %s · %d/%d events · %d groups (%d across documents) · at most %d review groups\n", strings.Join(r.Profiles, ", "), r.Counts["covered"], r.Counts["events"], r.Counts["groups"], r.Counts["cross_document_groups"], r.Counts["groups"])
			break
		}
		if r.Status == "no_candidates" {
			fmt.Fprintln(stdout, "No eligible source data for this stage.")
			break
		}
		if r.Structural != nil {
			if r.Structural.Global != nil {
				fmt.Fprintf(stdout, "Global structural review · %d changes accepted · %d ambiguous · %d rejected\n", r.Counts["global_accept"], r.Counts["global_ambiguous"], r.Counts["global_reject"])
			}
			fmt.Fprintf(stdout, "Structural discovery · %d accepted · %d containers · %d links · %d ambiguous · %d rejected\n", r.Counts["accept"], r.Counts["containers"], r.Counts["links"], r.Counts["ambiguous"], r.Counts["reject"])
		} else if r.TemporalDiscovery != nil {
			fmt.Fprintf(stdout, "Temporal discovery · %d accepted · %d threads · %d conflicts · %d ambiguous · %d rejected\n", r.Counts["accept"], r.Counts["thread"], r.Counts["conflict"], r.Counts["ambiguous"], r.Counts["reject"])
		} else if r.Temporal != nil {
			fmt.Fprintf(stdout, "Temporal · %d events · %d links · %d ambiguous · %d rejected\n", r.Counts["events"], r.Counts["links"], r.Counts["ambiguous"], r.Counts["reject"])
		} else {
			fmt.Fprintf(stdout, "Reconcile · %d comparisons · %d conflicts · %d changes · %d ambiguous\n", len(r.Reconcile.Cases), r.Counts["conflict"], r.Counts["changed"], r.Counts["ambiguous"])
		}
		fmt.Fprintln(stdout, r.Index)
	case analysis.DiscoveryResult:
		if r.Status == "planned" {
			fmt.Fprintf(stdout, "Relation discovery · %d comparisons · %d pending groups\n", r.Comparisons, r.PendingGroups)
		}
		if h := r.Hierarchy; h != nil {
			fmt.Fprintf(stdout, "Hierarchy audit · %d checked · %d direct · %d inferred · %d missing · %d without candidates · see knowledge structural-discovery --plan\n", h.Checked, h.Direct, h.Inferred, h.Missing, h.NoCandidate)
		}
		if r.Status == "planned" {
			break
		}
		if r.Status == "no_candidates" {
			fmt.Fprintln(stdout, "No eligible relations.")
			break
		}
		fmt.Fprintf(stdout, "Relation discovery · %d proposals · %d inferred · %d ambiguous\n%s\n", len(r.Report.Proposals), r.Inferred, r.Ambiguous, r.Index)
	case analysis.DeltaResult:
		if r.Status == "no_previous_revision" {
			fmt.Fprintf(stdout, "%s r%d · no previous accepted revision to compare\n", r.ID, r.To)
			break
		}
		fmt.Fprintf(stdout, "%s r%d → r%d · %d changes\n", r.ID, r.From, r.To, len(r.Operations))
		for _, op := range r.Operations {
			fmt.Fprintf(stdout, "%s", op.Kind)
			for _, f := range []*analysis.DeltaClaim{op.Before, op.After} {
				if f != nil {
					fmt.Fprintf(stdout, " · %s %s %s", f.Label, f.Predicate, f.Value+f.TargetLabel)
				}
			}
			if len(op.Support) > 0 {
				fmt.Fprintf(stdout, " (other support: %d)", len(op.Support))
			}
			fmt.Fprintln(stdout)
		}
		fmt.Fprintln(stdout, r.Index)
	}
	return 0
}

func showStatus(out io.Writer, r analysis.WorkspaceStatus) {
	if r.Until != "" {
		fmt.Fprintf(out, "Scope · through %s only\n", r.Until)
	}
	if r.Progress != nil {
		showProgress(out, r.Progress)
		fmt.Fprint(out, "\nWorkspace · ")
	}
	fmt.Fprintf(out, "%s · %s · %d documents · %d pending steps · %d skipped\n", printable(r.Workspace), r.Status, len(r.Documents), r.Pending, r.Skipped)
	if r.SchemaVersion > 0 {
		fmt.Fprintf(out, "Schema v%d · %d types · %d pending proposals · schemas/index.md\n", r.SchemaVersion, r.SchemaTypes, r.SchemaPending)
		printSchemaSizeWarning(out, r.SchemaSizeWarning)
		if r.SchemaGlobalPending {
			fmt.Fprintln(out, "Global schema review pending")
		}
	}
	for _, row := range watchui.KnowledgeRows(r, 80, false) {
		fmt.Fprintln(out, row)
	}
	w := tabwriter.NewWriter(out, 0, 4, 3, ' ', 0)
	fmt.Fprintln(w, "DOCUMENT\tSOURCE\tSECTIONS\tMARKDOWN\tKNOWLEDGE\tSTATUS")
	for _, d := range r.Documents {
		k := "–"
		if d.KnowledgeRevision > 0 {
			k = fmt.Sprintf("r%d", d.KnowledgeRevision)
		}
		fmt.Fprintf(w, "%s\tr%d\t%d\t%t\t%s\t%s\n", d.ID, d.Revision, d.Sections, d.Markdown, k, d.Status)
	}
	w.Flush()
	for _, d := range r.Documents {
		if d.Delta != "" {
			fmt.Fprintf(out, "Delta %s · %s\n", d.ID, d.Delta)
		}
	}
	if r.IndexPhase != "" {
		fmt.Fprintf(out, "Graph · %s · %s\n", r.IndexBackend, r.IndexPhase)
		if r.IndexPhase == "deferred" || r.IndexPhase == "offline" {
			fmt.Fprintln(out, "Using Markdown · run genesis services start to restore Neo4j.")
		}
	}
	reconcile := "off"
	if r.ReconcileEnabled {
		reconcile = "on"
	}
	fmt.Fprintf(out, "Process reconcile · %s\n", reconcile)
	if r.Temporal != "" {
		fmt.Fprintf(out, "Temporal · %s\n", r.Temporal)
	}
	if r.StructuralDiscovery != "" {
		fmt.Fprintf(out, "Structural discovery · %s\n", r.StructuralDiscovery)
	}
	if r.TemporalDiscovery != "" {
		fmt.Fprintf(out, "Temporal discovery · %s\n", r.TemporalDiscovery)
	}
	if r.Reconcile != "" {
		fmt.Fprintf(out, "Saved reconcile · %s\n", r.Reconcile)
	}
	if r.Discovery != "" {
		fmt.Fprintf(out, "Discovery · %s\n", r.Discovery)
	}
	if len(r.Stale) > 0 {
		fmt.Fprintf(out, "Skipped stale proposals · %d\n", len(r.Stale))
	}
	if r.Projections != nil {
		fmt.Fprintf(out, "Projections · %d pages · %d to update · %d to remove\n", r.Projections.Pages, len(r.Projections.Changed), len(r.Projections.Removed))
	}
	if r.Next != nil && (r.Progress == nil || r.Progress.Phase != "running") {
		options := ""
		if r.Until != "" {
			options += " --until " + r.Until
		}
		if r.ReconcileEnabled {
			options += " --reconcile"
		}
		fmt.Fprintf(out, "Next · %s · genesis plan%s or genesis process%s\n", strings.TrimSpace(r.Next.Action+" "+r.Next.ID), options, options)
	}
}

// Both HTTP and CLI runs honor the same per-stage models and worker limits.
func prepareProvider(action string, in *genesis.Input) (analysis.Generate, error) {
	root := in.Root
	var generate analysis.Generate
	defaults, err := analysis.Defaults(root)
	if err != nil {
		return nil, err
	}
	if in.Language == "" {
		in.Language = defaults.Language
	}
	selection := in.Settings
	if action == "process" {
		if in.Recovery == nil {
			policy := analysis.DefaultRecovery()
			in.Recovery = &policy
		}
		in.Providers, err = processProvidersWithFallback(root, in.Settings, defaults, in.FallbackModel)
		if err == nil {
			err = configureKnowledgeEfforts(in, selection.Provider != "")
		}
		// Process uses a non-nil callback to distinguish provider and agent mode.
		primary := in.Providers["analyze.structure"]
		in.Settings, generate = primary.Settings, primary.Generate
	} else if action == "refine.run" {
		generate, err = localModel(root, "refine.discover", &in.Settings, defaults)
		if err == nil && in.Mode != "" && in.Mode != "propose-only" && in.Mode != "off" {
			reviewer := analysis.Settings{Provider: selection.Provider, Language: in.Language}
			var review analysis.Generate
			review, err = localModel(root, "refine.review", &reviewer, defaults)
			in.Providers = map[string]analysis.StageProvider{"refine.review": {Settings: reviewer, Generate: review}}
		}
	} else {
		generate, err = localModel(root, action, &in.Settings, defaults)
	}
	if err == nil && in.DiscoveryFallback {
		selection.Model = ""
		var fallback analysis.Generate
		fallback, err = localModel(root, "knowledge.verify", &selection, defaults)
		if in.Providers == nil {
			in.Providers = map[string]analysis.StageProvider{}
		}
		in.Providers["knowledge.discover.fallback"] = analysis.StageProvider{Settings: selection, Generate: fallback}
	}
	return generate, err
}
