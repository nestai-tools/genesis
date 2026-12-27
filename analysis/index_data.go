package analysis

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func indexBlock(doc string, b int) string { return fmt.Sprintf("block:%s:%d", doc, b) }

func artifactIndexText(label, kind, desc string, aliases []string) string {
	return strings.Join([]string{label, kind, strings.Join(aliases, ", "), desc}, "\n")
}

func sectionIndexText(sec section) string {
	return sec.Title + "\n" + sec.Summary + "\n" + strings.Join(sec.Topics, ", ")
}

// Draft objects use extraction IDs until identity resolution publishes the
// canonical graph. Always attach facts to original blocks, never to an LLM summary.
func indexData(ctx context.Context, dir *os.Root, inv *inventory, v *View) (*indexes.Dataset, error) {
	v = v.refined()
	schema, err := readSchema(dir)
	if err != nil {
		return nil, err
	}
	schemaNodes := map[string]bool{}
	out := &indexes.Dataset{}
	labels := map[string]string{}
	add := func(n indexes.Node) { out.Nodes = append(out.Nodes, n) }
	edge := func(from, to, kind, predicate, evidence string) {
		out.Edges = append(out.Edges, indexes.Edge{From: from, To: to, Kind: kind, Predicate: predicate, Evidence: evidence})
	}
	add(indexes.Node{ID: "workspace", Kind: "workspace", Label: inv.Workspace, Path: "knowledge/index.md"})
	terms := map[string]bool{}
	connect := func(parent, kind, text string, draft bool) {
		key := kind + ":" + indexes.Hash(fmt.Sprint(draft, "/", normalizeQuery(text)))
		if !terms[key] {
			terms[key] = true
			add(indexes.Node{ID: key, Kind: kind, Label: text, Draft: draft})
		}
		edge(parent, key, kind, "", "")
	}
	art := func(id, label, kind, desc string, aliases []string, review string) {
		if _, exists := labels[id]; exists {
			return
		}
		labels[id] = label
		path := v.ByID[id].Card
		draft := review != ""
		if draft {
			path = "knowledge/reviews/" + review + "/artifacts/" + id + ".md"
		}
		text := artifactIndexText(label, kind, desc, aliases)
		add(indexes.Node{ID: id, Kind: "artifact", Label: label, Text: text, Path: path, Draft: draft, Type: kind, Names: aliases, Tokens: projection.Tokens(text)})
		for _, name := range aliases {
			connect(id, "alias", name, draft)
		}
	}
	for _, n := range v.Entities {
		art(n.ID, n.Label, n.Type, n.Description, n.Aliases, "")
	}
	for _, change := range slices.Sorted(maps.Keys(inv.pending)) {
		d := inv.pending[change]
		for _, a := range d.Artifacts {
			art(a.ID, a.Label, a.Type, a.Description, a.Aliases, change)
		}
	}
	cited := map[string]bool{}
	cite := func(c *Citation, draft bool) {
		if cited[c.ID] {
			return
		}
		cited[c.ID] = true
		add(indexes.Node{ID: c.ID, Kind: "evidence", Doc: c.DocumentID, Block: c.Block, Revision: c.Revision, Path: c.Path, Draft: draft})
		edge(c.ID, indexBlock(c.DocumentID, c.Block), "located", "", "")
	}
	fact := func(f Fact, draft bool) {
		c := f.Source
		if c == nil || c.Archived {
			return
		}
		cite(c, draft)
		block := indexBlock(c.DocumentID, c.Block)
		edge(f.Subject, block, f.Kind+"_source", f.Predicate, c.ID)
		if f.Kind == "mention" {
			edge(f.Subject, c.ID, "mention", f.ID, c.ID)
			return
		}
		edge(f.Subject, c.ID, "evidence", f.Predicate, c.ID)
		if f.Target != "" {
			edge(f.Subject, f.Target, f.Kind, f.Predicate, c.ID)
			edge(f.Target, block, "target_source", f.Predicate, c.ID)
		}
		// Assertions are independent search hints. Only their original
		// block can be used as evidence. Inferences stay out of this index.
		var text string
		if f.Kind == "assertion" {
			text = strings.Join([]string{labels[f.Subject], f.Predicate, f.Value}, "\n")
		}
		add(indexes.Node{ID: f.ID, Text: text, Kind: f.Kind, Doc: c.DocumentID, Block: c.Block, Revision: c.Revision, Path: c.Path, Label: f.Predicate, Draft: draft})
		edge(f.Subject, f.ID, "states", "", c.ID)
		edge(f.ID, c.ID, "supported", "", "")
		if f.Target != "" {
			edge(f.ID, f.Target, "target", "", c.ID)
		}
	}
	for _, d := range inv.Documents {
		draft := d.Revision != d.KnowledgeRevision
		doc := "doc:" + d.ID
		revision := fmt.Sprintf("revision:%s:%d", d.ID, d.Revision)
		base := "documents/" + d.ID + "/"
		md := "sources/" + d.ID + "/content.md"
		if d.StructureSHA != "" {
			md = base + "index.md"
		}
		if _, err := dir.Stat(md); os.IsNotExist(err) {
			md = base + "media/index.md"
		}
		add(indexes.Node{ID: doc, Kind: "document", Doc: d.ID, Revision: d.Revision, Label: d.ID, Path: md, Draft: draft})
		add(indexes.Node{ID: revision, Kind: "revision", Doc: d.ID, Revision: d.Revision, Label: d.SHA, Path: md, Draft: draft})
		edge("workspace", doc, "document", "", "")
		edge(doc, revision, "revision", "", "")
		for _, tag := range d.Tags {
			connect(doc, "tag", tag, draft)
		}
		if raw, err := wire.Read(dir, base+"media/manifest.gfb"); err == nil {
			var media workspace.MediaManifest
			if wire.Decode(raw, &media) != nil || media.ID != d.ID || media.Revision != d.Revision || media.SourceSHA != d.SHA {
				return nil, fmt.Errorf("invalid media manifest for %s", d.ID)
			}
			for _, image := range media.Images {
				mid := "media:" + d.ID + ":" + image.SHA256
				add(indexes.Node{ID: mid, Kind: "media", Doc: d.ID, Revision: d.Revision, Label: image.File, Path: base + "media/index.md", Draft: draft})
				edge(revision, mid, "media", "", "")
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		if d.Blocks == 0 || d.StructureSHA == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s, err := openSource(dir.Name(), d.ID)
		if err != nil {
			return nil, err
		}
		st, _, err := s.readStructure()
		s.dir.Close()
		if err != nil {
			return nil, err
		}
		types := schema.blockTypes(st.Run, d.StructureSHA)
		blockPaths := make([]string, len(s.blocks)+1)
		for i, sec := range st.Sections {
			id := fmt.Sprintf("section:%s:%d", d.ID, i+1)
			path := fmt.Sprintf("documents/%s/sections/%04d.md", d.ID, i+1)
			add(indexes.Node{ID: id, Kind: "section", Doc: d.ID, Revision: d.Revision, Block: sec.First, Path: path, Label: sec.Title, Text: sectionIndexText(sec), Names: sec.Topics, Tokens: projection.Tokens(sec.Summary), Draft: draft})
			edge(revision, id, "section", "", "")
			for _, topic := range sec.Topics {
				connect(id, "topic", topic, draft)
			}
			for _, b := range s.blocks[sec.First-1 : sec.Last] {
				key := indexBlock(d.ID, b.ID)
				blockPaths[b.ID] = path
				add(indexes.Node{ID: key, Kind: "block", Doc: d.ID, Block: b.ID, Revision: d.Revision, Path: path, Text: s.text(b), Tokens: projection.Tokens(s.text(b)), Draft: draft})
				edge(id, key, "contains", "", "")
				// Hints only. Never expose a type occurrence as an assertion, a
				// canonical card or a citation.
				for _, name := range types[b.ID] {
					typeID := "schema_type:" + name
					if !schemaNodes[typeID] {
						schemaNodes[typeID] = true
						add(indexes.Node{ID: typeID, Kind: "schema_type", Label: name, Path: "schemas/index.md", Draft: true})
					}
					edge(key, typeID, "type_hint", "", "")
				}
			}
		}
		for _, change := range d.Changes {
			delta := inv.pending[change]
			qs := make(map[string]*Citation, len(delta.Evidence))
			for _, e := range delta.Evidence {
				id := s.evidenceBlock(e)
				if id == 0 {
					return nil, fmt.Errorf("cannot locate draft evidence %s", e.ID)
				}
				qs[e.ID] = &Citation{evidence: e, Block: id, Path: blockPaths[id]}
			}
			for _, m := range delta.Mentions {
				fact(Fact{ID: m.ID, Kind: "mention", Subject: m.Artifact, Value: m.Name, Source: qs[m.Evidence]}, true)
			}
			for _, a := range delta.Assertions {
				fact(Fact{ID: a.ID, Kind: "assertion", Subject: a.Subject, Predicate: a.Predicate, Value: a.Value, Source: qs[a.Evidence]}, true)
			}
			for _, r := range delta.Relations {
				fact(Fact{ID: r.ID, Kind: "relation", Subject: r.Subject, Predicate: r.Predicate, Target: r.Target, Source: qs[r.Evidence]}, true)
			}
		}
	}
	for _, n := range v.Entities {
		for _, f := range v.Rows[n.ID] {
			if f.Subject == n.ID {
				fact(f, false)
			}
		}
		for _, f := range v.Inferred[n.ID] {
			if f.Subject != n.ID {
				continue
			}
			add(indexes.Node{ID: f.ID, Kind: "inferred", Label: f.Predicate})
			edge(f.Subject, f.Target, "inferred", f.Predicate, f.ID)
			for _, c := range f.Sources {
				cite(c, false)
				edge(f.ID, c.ID, "supported", "", "")
				edge(f.ID, indexBlock(c.DocumentID, c.Block), "inferred_source", "", c.ID)
			}
		}
	}
	for _, e := range v.Events {
		c := e.Source
		cite(c, false)
		add(indexes.Node{ID: e.ID, Kind: "event", Label: e.Label, Doc: c.DocumentID, Block: c.Block, Path: c.Path, Revision: c.Revision})
		edge(e.Artifact, e.ID, "event", e.Axis, c.ID)
		edge(e.ID, c.ID, "supported", "", "")
	}
	for _, l := range v.TimeLinks {
		cite(l.Source, false)
		edge(l.From, l.To, "time", l.Kind, l.Source.ID)
	}
	if v.TemporalDiscovery != nil {
		events := v.eventMap()
		for _, f := range v.TemporalDiscovery.Findings {
			if !accepted(f.History) {
				continue
			}
			add(indexes.Node{ID: f.ID, Kind: "temporal_finding", Label: f.String(), Path: "projections/chronology/discovery.md"})
			for i, id := range f.Events {
				edge(f.ID, id, "temporal_evidence", fmt.Sprint(i+1), events[id].Source.ID)
			}
			for _, id := range f.Artifacts {
				edge(id, f.ID, "temporal_finding", f.Kind, "")
			}
		}
	}
	if v.Reconcile != nil {
		for _, c := range v.Reconcile.Cases {
			kind := current(c.History).Decision
			if kind == "unrelated" {
				continue
			}
			add(indexes.Node{ID: c.ID, Kind: "comparison", Label: kind})
			for _, fid := range []string{c.Left, c.Right} {
				edge(c.ID, fid, "compares", kind, v.Compared[fid].Source.ID)
				f := v.Compared[fid]
				edge(c.ID, indexBlock(f.Source.DocumentID, f.Source.Block), "comparison_source", "", f.Source.ID)
			}
		}
	}
	return out, nil
}
