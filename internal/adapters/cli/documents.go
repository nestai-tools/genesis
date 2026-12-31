package cli

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"github.com/nestai-tools/genesis/analysis"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/nestai-tools/genesis"
)

const addUsage = `Usage: genesis add <file> --id <id> [--workspace <name>] [--tag <tags>]... [--tex <source.tex>] [--ocr-config <path>] [--json]
       genesis add <file> --attachment --json [--ocr-config <path>] [--approve-ocr <approval>]
--attachment returns Markdown pages without adding the file to any workspace or running knowledge analysis.
Imports locally without AI unless OCR is explicitly configured. Use genesis process --until structure for searchable sections.
Use genesis process to integrate the workspace and approve pending proposals.
Formats: PDF, JPG, PNG, TeX, DOC, DOCX, ODT, XLSX, XLSM, ODS, EPUB, TXT, MD, CSV, HTML, JSON, XML.
With a PDF, --tex uses the supplied TeX for analysis while retaining the PDF and images.
PDF, EPUB and Office packages save embedded raster images locally in documents/<id>/media/.`
const listUsage = `Usage:
  genesis list [--documents] [--workspace <name>] [--tag <tags>]... [--json]
  genesis list --workspaces [--all] [--flatbuffers | --json]
  genesis list workspaces [--all] [--flatbuffers | --json]

Options:
  --documents         List documents in the current or selected workspace.
  --workspace <name>  Select a registered workspace.
  --tag <tags>        Require all given tags (comma-separated, repeatable).
  --workspaces        List available registered workspaces.
  --all               Include unavailable entries with --workspaces.
  --flatbuffers       Write a binary GNS1 frame.
  --json              Write JSON output.
  -h, --help          Show this help.

Examples:
  genesis list --documents
  genesis list --workspace <name> --tag printer-x,service
  genesis list --workspaces --all
`

func runAdd(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("genesis add", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, addUsage) }
	id := flags.String("id", "", "Document identifier.")
	attachment := flags.Bool("attachment", false, "Read a standalone attachment as Markdown.")
	config := flags.String("ocr-config", os.Getenv("GENESIS_OCR_CONFIG"), "OCR settings file for this import, or off.")
	approval := flags.String("approve-ocr", "", "Approve a specific external OCR plan.")
	tex := flags.String("tex", "", "TeX source for this PDF.")
	selected := flags.String("workspace", "", "Registered workspace to import into.")
	var tags []string
	flags.Func("tag", "Tags to add (comma-separated, repeatable).", func(value string) error {
		return appendTags(&tags, value)
	})
	asJSON := flags.Bool("json", false, "Write JSON output.")
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if flags.NArg() == 0 {
		fmt.Fprintln(stderr, addUsage)
		return 2
	}
	path := flags.Arg(0)
	// Accept options before and after the document path.
	if err := flags.Parse(flags.Args()[1:]); err != nil {
		return flagExitCode(err)
	}
	if *attachment {
		if flags.NArg() != 0 || !*asJSON || *selected != "" || *tex != "" || *id != "" || len(tags) != 0 {
			fmt.Fprintln(stderr, addUsage)
			return 2
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		out, err := analysis.ReadAttachment(ctx, path, *config, *approval)
		if err != nil {
			return fail(stderr, "add", err)
		}
		return writeResultJSON(stdout, stderr, "add", out)
	}
	if flags.NArg() != 0 || *id == "" {
		fmt.Fprintln(stderr, addUsage)
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		fmt.Fprintf(stderr, "genesis add: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, err = analysis.WithOCR(ctx, *config, *approval)
	if err != nil {
		return fail(stderr, "add", err)
	}
	result, err := genesis.AddWithTeX(root, path, *id, tags, *tex)
	if err != nil {
		fmt.Fprintf(stderr, "genesis add: %v\n", err)
		return 1
	}
	if *config != "" && *config != "off" {
		if err = analysis.OCRDocument(ctx, root, result.ID, result.Revision); err != nil {
			return fail(stderr, "add", err)
		}
	}
	if *asJSON {
		return writeResultJSON(stdout, stderr, "add", result)
	}
	if result.IndexWarning != "" {
		fmt.Fprintln(stderr, result.IndexWarning)
	}
	fmt.Fprintf(stdout, "%s revision %d (%s)%s\n", result.ID, result.Revision, result.Status, tagLabel(result.Tags))
	if result.TeX != "" {
		fmt.Fprintln(stdout, "TeX ·", result.TeX)
	}
	if result.Images > 0 {
		fmt.Fprintf(stdout, "%d images · %s\n", result.Images, result.MediaIndex)
	}
	return 0
}

func runList(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "workspaces" {
		args = append([]string{"--workspaces"}, args[1:]...)
	}
	flags := flag.NewFlagSet("genesis list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, listUsage) }
	var showHelp bool
	flags.BoolVar(&showHelp, "help", false, "Show help.")
	flags.BoolVar(&showHelp, "h", false, "Show help.")
	documents := flags.Bool("documents", false, "List documents.")
	selected := flags.String("workspace", "", "Registered workspace to list documents from.")
	workspaces := flags.Bool("workspaces", false, "List registered workspaces.")
	all := flags.Bool("all", false, "Include unavailable workspaces.")
	var tags []string
	flags.Func("tag", "Filter by all given tags (comma-separated, repeatable).", func(value string) error {
		return appendTags(&tags, value)
	})
	asJSON := flags.Bool("json", false, "Write JSON output.")
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if len(args) == 0 || showHelp {
		fmt.Fprint(stdout, listUsage)
		return 0
	}
	if flags.NArg() != 0 || (*workspaces && (*documents || *selected != "" || len(tags) > 0)) || (*all && !*workspaces) {
		flags.Usage()
		return 2
	}
	if *workspaces {
		return runListWorkspaces(stdout, stderr, *all, *asJSON)
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		fmt.Fprintf(stderr, "genesis list: %v\n", err)
		return 1
	}
	result, err := genesis.List(root, tags)
	if err != nil {
		fmt.Fprintf(stderr, "genesis list: %v\n", err)
		return 1
	}
	if *asJSON {
		return writeResultJSON(stdout, stderr, "list", result)
	}
	for _, document := range result {
		fmt.Fprintf(stdout, "%s revision %d%s\n", document.ID, document.LatestRevision, tagLabel(document.Tags))
	}
	return 0
}

func appendTags(tags *[]string, value string) error {
	if !strings.Contains(value, ",") {
		*tags = append(*tags, value)
		return nil
	}
	reader := csv.NewReader(strings.NewReader(value))
	reader.TrimLeadingSpace = true
	fields, err := reader.Read()
	if err != nil {
		return err
	}
	if _, err := reader.Read(); err != io.EOF {
		return errors.New("expected a single comma-separated list of tags")
	}
	*tags = append(*tags, fields...)
	return nil
}

func flagExitCode(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

func writeResultJSON(stdout, stderr io.Writer, command string, value any) int {
	if err := writeValue(stdout, value, false); err != nil {
		fmt.Fprintf(stderr, "genesis %s: write result: %v\n", command, err)
		return 1
	}
	return 0
}

func tagLabel(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	return " [" + strings.Join(tags, ", ") + "]"
}
