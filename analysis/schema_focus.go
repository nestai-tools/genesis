package analysis

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// TypeOccurrence is a navigation hint. It is never a citation or a coverage
// guarantee. Scanned binds the document's block numbers to its exact structure.
type TypeOccurrence struct {
	Type   string `json:"type"`
	Blocks []int  `json:"blocks"`
}

// A late scan can have gaps. Only keep IDs actually supplied, not the whole
// interval between the first and last ID. Bad hints need no model retry.
func scanOccurrences(blocks []InputBlock, hits []TypeOccurrence, candidates []schemaCandidate) []TypeOccurrence {
	allowed := make(map[int]bool, len(blocks))
	for _, b := range blocks {
		allowed[b.ID] = true
	}
	var out []TypeOccurrence
	for _, hit := range hits {
		if !typeIdent.MatchString(hit.Type) {
			continue
		}
		var ids []int
		for _, id := range hit.Blocks {
			if allowed[id] {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			out = append(out, TypeOccurrence{hit.Type, ids})
		}
	}
	for _, c := range candidates {
		out = append(out, TypeOccurrence{c.Definition.Name, []int{c.Block}})
	}
	return mergeOccurrences(out)
}

func mergeOccurrences(hits []TypeOccurrence) []TypeOccurrence {
	byType := map[string][]int{}
	for _, hit := range hits {
		byType[hit.Type] = append(byType[hit.Type], hit.Blocks...)
	}
	var result []TypeOccurrence
	for _, name := range slices.Sorted(maps.Keys(byType)) {
		ids := byType[name]
		slices.Sort(ids)
		result = append(result, TypeOccurrence{name, slices.Compact(ids)})
	}
	return result
}

// Resolve aliases after review. Reuse scoped proposal addresses also for
// workspaces created before occurrences were collected. Only active types
// can influence the prompt, never a rejected definition or its free text.
func (s SchemaState) blockTypes(r run, structureSHA string) map[int][]string {
	if s.Scanned[r.DocumentID] != structureSHA || structureSHA == "" {
		return nil
	}
	hits := slices.Clone(s.Occurrences[r.DocumentID])
	for _, p := range s.Proposals {
		for _, proof := range p.Proofs {
			if proof.Document == r.DocumentID && proof.Revision == r.Revision && proof.SHA == r.SourceSHA && proof.Structure == structureSHA {
				hits = append(hits, TypeOccurrence{p.Definition.Name, []int{proof.Block}})
			}
		}
	}
	result := map[int][]string{}
	for _, hit := range hits {
		name := s.Active.canonical(hit.Type)
		if _, ok := s.Active.Types[name]; !ok {
			continue
		}
		for _, id := range hit.Blocks {
			result[id] = append(result[id], name)
		}
	}
	for id, names := range result {
		slices.Sort(names)
		result[id] = slices.Compact(names)
	}
	return result
}

// Prompt-only representation. Omit empty attributes, especially the
// empty enum vocabulary repeated on every non-enum field. Publication
// and validation always use the full, versioned SchemaBundle.
type promptCatalog struct {
	SchemaBundle
	Types map[string]promptType    `json:"types"`
	Other map[string]typeSignature `json:"other_types,omitempty"`
	Hints []TypeOccurrence         `json:"block_hints,omitempty"`
}

type promptType struct {
	Name        string        `json:"name"`
	Extends     string        `json:"extends,omitempty"`
	Profile     string        `json:"profile"`
	Description string        `json:"description"`
	Fields      []promptField `json:"fields,omitempty"`
	Relations   []string      `json:"relations,omitempty"`
	Terms       []string      `json:"terms,omitempty"`
}

type promptField struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Description string   `json:"description"`
	Values      []string `json:"values,omitempty"`
}

// Keep canonical predicates and their value constraints discoverable even
// when a type was missed in the map.
type typeSignature struct {
	Extends   string              `json:"extends,omitempty"`
	Fields    map[string]string   `json:"fields,omitempty"`
	Enums     map[string][]string `json:"enum_values,omitempty"`
	Relations []string            `json:"relations,omitempty"`
}

func (b SchemaBundle) forPrompt(selected map[string]bool) promptCatalog {
	view := promptCatalog{SchemaBundle: b, Types: map[string]promptType{}, Other: map[string]typeSignature{}}
	for name, d := range b.Types {
		if selected == nil || selected[name] {
			t := promptType{Name: name, Extends: d.Extends, Profile: d.Profile, Description: d.Description, Relations: d.Relations}
			// Discovery needs search terms. During extraction they have
			// already served their purpose in the local lookup.
			if selected == nil {
				t.Terms = d.Terms
			}
			for _, f := range d.Fields {
				t.Fields = append(t.Fields, promptField(f))
			}
			view.Types[name] = t
			continue
		}
		sig := typeSignature{Extends: d.Extends, Fields: map[string]string{}, Enums: map[string][]string{}, Relations: d.Relations}
		for _, f := range d.Fields {
			sig.Fields[f.Name] = f.Kind
			if len(f.Values) > 0 {
				sig.Enums[f.Name] = f.Values
			}
		}
		view.Other[name] = sig
	}
	return view
}

func (s *session) knowledgeInstructions(in input, sections []section) string {
	if s.vocabulary == "" {
		return s.instructions
	}
	b := s.domain
	full := map[string]bool{}
	var include func(string)
	include = func(name string) {
		name = b.canonical(name)
		d, ok := b.Types[name]
		if !ok || full[name] {
			return
		}
		full[name] = true
		include(d.Extends)
		if rule, ok := b.parentRule(name); ok {
			for _, parent := range rule.Parents {
				include(parent)
			}
		}
	}
	var text strings.Builder
	var hints []TypeOccurrence
	for _, block := range in.Blocks {
		for _, name := range s.blockHints[block.ID] {
			hints = append(hints, TypeOccurrence{name, []int{block.ID}})
			include(name)
		}
		text.WriteString(block.Text)
		text.WriteByte(' ')
	}
	for _, sec := range sections {
		text.WriteString(sec.Title + " " + strings.Join(sec.Topics, " ") + " ")
		if b.Profiles["grants"] != "" {
			for _, item := range sec.Layout {
				switch item.Kind {
				case "field":
					include("ApplicationField")
				case "group":
					include("FieldGroup")
				case "repeating_group":
					include("RepeatingGroup")
				}
			}
		}
	}
	lower := normalizeQuery(text.String())
	for name, d := range b.Types {
		for _, term := range d.Terms {
			if t := normalizeQuery(term); len(t) >= 4 && strings.Contains(lower, t) {
				include(name)
				break
			}
		}
	}
	for _, a := range in.Known {
		include(a.Type)
	}
	if len(full) == 0 {
		return s.instructions
	}
	for _, name := range strings.Fields(domainSeeds["generic"].types) {
		include(name)
	}
	view := b.forPrompt(full)
	view.Hints = mergeOccurrences(hints)
	raw, _ := json.Marshal(view)
	focused := vocabularyInstructions + string(raw) + "\nUse other_types too (fields map names to value kinds). Treat block_hints as incomplete navigation only. Extract all supported facts and types from every block, including unlisted ones.\n" + b.hierarchyInstructions()
	if len(focused) >= len(s.vocabulary) {
		return s.instructions
	}
	return strings.Replace(s.instructions, s.vocabulary, focused, 1)
}
