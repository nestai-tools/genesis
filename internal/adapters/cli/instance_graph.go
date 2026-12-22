package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/instance"
)

const graphUsage = `Usage: genesis instance graph <command> <instance> [options]

  add-node  --type TYPE --label LABEL [--description TEXT] [--id ID]
  add-edge  --from ID --to ID --predicate TEXT [--id ID]
  annotate  --target ID --key KEY --value TEXT [--id ID]
  remove    --id ID
  read      [--view base|extension|merged]
  export    [--view base|extension|merged] [--format json|html] [--out FILE]
  sync      Update the private Neo4j graph from this revision.

Edits require --revision N. Use --actor NAME for attribution, --neo4j to
sync after an edit, and --workspace NAME to choose a registered project.
Reads default to merged. Export writes to stdout unless --out is provided.`

func instanceGraphFlags(f *flag.FlagSet, cmd string, in *genesis.Input, destination *string) {
	id := func(p *string) { f.StringVar(p, "id", "", "Graph element ID. Generated on addition if omitted.") }
	props := func(p *map[string]string) {
		f.Func("property", "Extra key=value (repeatable).", func(s string) error {
			k, v, ok := strings.Cut(s, "=")
			if !ok || k == "" {
				return errors.New("expected key=value")
			}
			if *p == nil {
				*p = map[string]string{}
			}
			(*p)[k] = v
			return nil
		})
	}
	switch cmd {
	case "graph.read", "graph.export":
		f.StringVar(&in.View, "view", "merged", "base, extension or merged.")
		if cmd == "graph.export" {
			f.StringVar(&in.Format, "format", "json", "json or html.")
			f.StringVar(destination, "out", "", "New local file. Defaults to stdout.")
		}
		return
	case "graph.sync":
		return
	case "graph.add-node":
		n := &instance.Node{}
		in.Node = n
		id(&n.ID)
		f.StringVar(&n.Type, "type", "", "Node type.")
		f.StringVar(&n.Label, "label", "", "Display name.")
		f.StringVar(&n.Description, "description", "", "Additional description.")
		props(&n.Properties)
	case "graph.add-edge":
		e := &instance.Edge{}
		in.Edge = e
		id(&e.ID)
		f.StringVar(&e.From, "from", "", "Source node ID.")
		f.StringVar(&e.To, "to", "", "Destination node ID.")
		f.StringVar(&e.Predicate, "predicate", "", "Directed relationship label.")
		props(&e.Properties)
	case "graph.annotate":
		a := &instance.Annotation{}
		in.Annotation = a
		id(&a.ID)
		f.StringVar(&a.Target, "target", "", "Node ID.")
		f.StringVar(&a.Key, "key", "", "Annotation key.")
		f.StringVar(&a.Value, "value", "", "Annotation text.")
	case "graph.remove":
		id(&in.ElementID)
	}
	f.BoolVar(&in.Neo4j, "neo4j", false, "Also synchronize the private graph to local Neo4j.")
}

func writeGraph(out io.Writer, dest string, r instance.Result) error {
	var file *os.File
	if dest != "" {
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		file, out = f, f
	}
	var err error
	if r.HTML != "" {
		_, err = io.WriteString(out, r.HTML)
	} else {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		err = enc.Encode(r)
	}
	if file != nil {
		err = errors.Join(err, file.Close())
		if err != nil {
			_ = os.Remove(dest)
		}
	}
	return err
}
