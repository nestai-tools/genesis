package analysis

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

const definitionDir = "projections/definitions"

func recipePath(id string) string { return definitionDir + "/" + id + "/projection.gfb" }

type LibraryEntry struct {
	Scope       string   `json:"scope"`
	Ref         string   `json:"ref"`
	Description string   `json:"description"`
	Profiles    []string `json:"profiles,omitempty"`
	Auto        bool     `json:"auto"`
	UsesAI      bool     `json:"uses_ai"`
	Digest      string   `json:"sha256"`
	Selected    bool     `json:"selected"`
	AutoAI      bool     `json:"auto_ai,omitempty"`
}
type library struct {
	entries  []LibraryEntry
	bundles  map[string]projection.Bundle
	selected map[string]projection.Bundle
}
type packageSource struct {
	scope  string
	recipe projection.Recipe
	bundle projection.Bundle
}

func parseSource(raw []byte) (packageSource, error) {
	var s packageSource
	if len(raw) > 2<<20 {
		return s, errors.New("projection definition exceeds 2 MiB")
	}
	var h struct {
		Schema string `json:"schema"`
	}
	if err := wire.Decode(raw, &h); err != nil {
		return s, err
	}
	var err error
	if h.Schema == projection.BundleSchema {
		if err := schemas.Validate("projection-bundle", raw); err != nil {
			return s, err
		}
		s.bundle, err = projection.Unpack(raw)
		if err == nil {
			_, err = s.bundle.Compile("")
		}
		s.recipe = s.bundle.Root()
	} else {
		if err := schemas.Validate("projection-definition", raw); err != nil {
			return s, err
		}
		s.recipe, err = projection.ParseRecipe(raw)
	}
	return s, err
}

// Read only fixed-depth, regular definition files, never a sibling call or
// a symlink. A missing directory denotes an empty library.
func scanLibrary(root, base, scope string) ([]packageSource, error) {
	dir, err := os.OpenRoot(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var entries []packageSource
	var prefix string
	for _, part := range strings.Split(base, "/") {
		prefix = filepath.Join(prefix, part)
		st, err := dir.Lstat(prefix)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			return nil, fmt.Errorf("unsafe library directory %s", prefix)
		}
	}
	var walk func(string, int, string, string) error
	walk = func(path string, depth int, id, version string) error {
		children, err := fs.ReadDir(dir.FS(), path)
		if err != nil {
			return err
		}
		for _, e := range children {
			name := e.Name()
			file := path + "/" + name
			switch {
			case depth == 0 && projection.ValidName(name) && e.IsDir():
				if err := walk(file, 1, name, ""); err != nil {
					return err
				}
			case scope != "local" && depth == 1 && projection.ValidVersion(name) && e.IsDir():
				if err := walk(file, 2, id, name); err != nil {
					return err
				}
			case depth > 0 && (name == "projection.gfb" || name == "projection.json"):
				info, err := e.Info()
				if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
					return fmt.Errorf("unsafe projection file %s", file)
				}
				raw, err := wire.Read(dir, file)
				if err != nil {
					return err
				}
				s, err := parseSource(raw)
				if err != nil {
					return fmt.Errorf("%s: %w", file, err)
				}
				if s.recipe.ID != id || version != "" && s.recipe.Version != version {
					return fmt.Errorf("%s: id or version does not match path", file)
				}
				s.scope = scope
				entries = append(entries, s)
			}
		}
		return nil
	}
	err = walk(base, 0, "", "")
	return entries, err
}
func librarySources(root string, localOnly bool) ([]packageSource, error) {
	var sources []packageSource
	if root != "" {
		entries, err := scanLibrary(root, definitionDir, "local")
		if err != nil {
			return nil, err
		}
		sources = append(sources, entries...)
		if localOnly {
			return sources, nil
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		for parent := filepath.Dir(abs); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if _, err := os.Lstat(filepath.Join(parent, ".genesis/projections")); errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return nil, err
			}
			entries, err = scanLibrary(parent, ".genesis/projections", "project")
			if err != nil {
				return nil, err
			}
			sources = append(sources, entries...)
			break
		}
	}
	if !localOnly {
		home, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		entries, err := scanLibrary(home, "genesis/projections", "system")
		if err != nil {
			return nil, err
		}
		sources = append(sources, entries...)
	}
	return sources, nil
}
func usesAI(defs []projection.Definition) bool {
	for _, d := range defs {
		if d.Model != "" {
			return true
		}
	}
	return false
}
func hasAIGrant(root string, b projection.Bundle) bool {
	return workspace.ProjectionAIAllowed(root, b.Root().ID, b.SHA)
}
func loadLibrary(root string, localOnly bool) (library, error) {
	l := library{entries: []LibraryEntry{}, bundles: map[string]projection.Bundle{}, selected: map[string]projection.Bundle{}}
	sources, err := librarySources(root, localOnly)
	if err != nil {
		return l, err
	}
	slices.SortStableFunc(sources, func(a, b packageSource) int {
		if a.scope != b.scope {
			return strings.Compare(a.scope, b.scope)
		}
		if a.recipe.ID != b.recipe.ID {
			return strings.Compare(a.recipe.ID, b.recipe.ID)
		}
		return projection.CompareVersions(b.recipe.Version, a.recipe.Version)
	})
	catalog := map[string]projection.Recipe{}
	for _, s := range sources {
		if _, ok := catalog[s.recipe.Ref()]; !ok {
			catalog[s.recipe.Ref()] = s.recipe
		}
	}
	for _, s := range sources {
		for _, d := range s.bundle.Definitions {
			if _, ok := catalog[d.Ref()]; !ok {
				catalog[d.Ref()] = d
			}
		}
	}
	seen := map[string]bool{}
	for _, s := range sources {
		r := s.recipe
		ref := r.Ref()
		if seen[s.scope+":"+ref] {
			return l, fmt.Errorf("duplicate %s projection %s", s.scope, ref)
		}
		seen[s.scope+":"+ref] = true
		b := s.bundle
		if b.Schema == "" {
			b, err = projection.Pack(r, func(k string) (projection.Recipe, error) {
				if s.scope == "local" {
					return projection.Recipe{}, fmt.Errorf("install %s via project import to pin dependencies", ref)
				}
				return catalog[k], nil
			})
			if err != nil {
				return l, err
			}
		}
		defs, err := b.Compile("")
		if err != nil {
			return l, fmt.Errorf("%s: %w", ref, err)
		}
		_, selected := l.selected[r.ID]
		if !selected {
			l.selected[r.ID] = b
		}
		if _, ok := l.bundles[ref]; !ok {
			l.bundles[ref] = b
		}
		ai := usesAI(defs)
		l.entries = append(l.entries, LibraryEntry{s.scope, ref, r.Description, r.Profiles, r.Auto, ai, b.SHA, !selected, ai && s.scope == "local" && hasAIGrant(root, b)})
	}
	return l, nil
}
func (l library) resolve(name string) (projection.Bundle, error) {
	if b, ok := l.selected[name]; ok {
		return b, nil
	}
	if b, ok := l.bundles[name]; ok {
		return b, nil
	}
	return projection.Bundle{}, fmt.Errorf("unknown projection %q", name)
}
func (l library) pack(r projection.Recipe) (projection.Bundle, error) {
	pinned := map[string]projection.Recipe{}
	return projection.Pack(r, func(k string) (projection.Recipe, error) {
		if dep, ok := pinned[k]; ok {
			return dep, nil
		}
		b, err := l.resolve(k)
		if err != nil {
			return projection.Recipe{}, err
		}
		for _, dep := range b.Definitions {
			if prior, ok := pinned[dep.Ref()]; ok {
				a, _ := wire.Marshal(prior)
				d, _ := wire.Marshal(dep)
				if string(a) != string(d) {
					return projection.Recipe{}, fmt.Errorf("conflicting locked dependency %s", dep.Ref())
				}
			}
			pinned[dep.Ref()] = dep
		}
		return b.Root(), nil
	})
}
func ProjectionRegistry(root string) ([]LibraryEntry, error) {
	l, err := loadLibrary(root, false)
	return l.entries, err
}
func ListProjections(root string) ([]projection.Descriptor, error) {
	list, err := (projection.Runtime{Definitions: BuiltinProjections()}).Describe()
	if err != nil {
		return nil, err
	}
	l, err := loadLibrary(root, false)
	if err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(l.selected)) {
		defs, err := l.selected[name].Compile("")
		if err != nil {
			return nil, err
		}
		list = append(list, defs[len(defs)-1].Descriptor)
	}
	return listEmbedded(root, list)
}
func ExportProjection(root, name string) (projection.Bundle, error) {
	l, err := loadLibrary(root, true)
	if err != nil {
		return projection.Bundle{}, err
	}
	if b, err := l.resolve(name); err == nil {
		return b, nil
	}
	l, err = loadLibrary(root, false)
	if err != nil {
		return projection.Bundle{}, err
	}
	return l.resolve(name)
}

type Installation struct {
	Status   string   `json:"status"`
	Target   string   `json:"target"`
	Previous string   `json:"previous,omitempty"`
	SHA      string   `json:"sha256"`
	Path     string   `json:"path"`
	Changes  []string `json:"changes,omitempty"`
}
type InstallOptions struct {
	Plan, Migrate, AllowAI, DisableAI bool
}

func ImportProjection(root string, raw []byte, opt InstallOptions) (Installation, error) {
	s, err := parseSource(raw)
	if err != nil {
		return Installation{}, err
	}
	b := s.bundle
	if b.Schema == "" {
		l, err := loadLibrary(root, false)
		if err != nil {
			return Installation{}, err
		}
		b, err = l.pack(s.recipe)
		if err != nil {
			return Installation{}, err
		}
	}
	return installProjection(root, b, opt)
}
func UseProjection(root, name string, opt InstallOptions) (Installation, error) {
	b, err := ExportProjection(root, name)
	if err != nil {
		return Installation{}, err
	}
	return installProjection(root, b, opt)
}
func installProjection(root string, b projection.Bundle, opt InstallOptions) (Installation, error) {
	id := b.Root().ID
	info := Installation{Status: "plan", Target: b.Target, SHA: b.SHA, Path: recipePath(id)}
	defs, err := b.Compile("")
	if err != nil {
		return info, err
	}
	if opt.AllowAI && (!b.Root().Auto || !usesAI(defs) || opt.DisableAI) {
		return info, errors.New("--allow-ai requires a semantic auto definition and no --disable-ai")
	}
	data, err := wire.Marshal(b)
	if err != nil {
		return info, err
	}
	if err := schemas.Validate("projection-bundle", data); err != nil {
		return info, err
	}
	if len(data) > 2<<20 {
		return info, errors.New("projection bundle exceeds 2 MiB")
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return info, err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return info, err
	}
	defer dir.Close()
	if localProjectName(id) {
		path := filepath.Join("projections", id)
		if st, err := dir.Lstat(path); err == nil && st.IsDir() {
			return info, fmt.Errorf("workspace projection %q already exists at %s", id, path)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return info, err
		}
	}
	before := map[string][]byte{}
	old, err := wire.Read(dir, info.Path)
	if err == nil {
		before[wire.PriorName(info.Path, old)] = old
		s, err := parseSource(old)
		if err != nil {
			return info, err
		}
		existing := s.bundle
		if existing.Schema == "" {
			existing, err = projection.Pack(s.recipe, nil)
			if err != nil {
				return info, err
			}
		}
		info.Previous = existing.Target
		if existing.SHA == b.SHA {
			info.Status = "current"
			info.Path = wire.PriorName(info.Path, old)
		} else {
			if existing.Target == b.Target {
				return info, errors.New("definition or dependencies changed without version bump")
			}
			if existing.Root().Auto != b.Root().Auto {
				info.Changes = append(info.Changes, fmt.Sprintf("auto %t → %t", existing.Root().Auto, b.Root().Auto))
			}
			if !slices.Equal(existing.Root().Profiles, b.Root().Profiles) {
				info.Changes = append(info.Changes, fmt.Sprintf("profiles %v → %v", existing.Root().Profiles, b.Root().Profiles))
			}
			for _, o := range b.Root().Outputs {
				detail := o.Path + " ← " + o.Source
				if len(o.Fields) > 0 {
					detail += " · fields " + strings.Join(o.Fields, ", ")
				}
				if len(o.Enrich) > 0 {
					detail += " · AI " + strings.Join(o.Enrich, ", ")
				}
				info.Changes = append(info.Changes, detail)
			}
			if !opt.Migrate && !opt.Plan {
				return info, fmt.Errorf("%s already pinned, inspect --plan and use --migrate", existing.Target)
			}
			oldDefs, err := existing.Compile("")
			if err != nil {
				return info, err
			}
			prev := map[string]projection.Descriptor{}
			for _, d := range oldDefs {
				prev[d.ID] = d.Descriptor
			}
			for _, d := range defs {
				if prev[d.ID].Config != d.Config {
					info.Changes = append(info.Changes, d.ID+"@"+d.Version+" → "+strings.Join(d.Outputs, ", "))
				}
				delete(prev, d.ID)
			}
			for _, k := range slices.Sorted(maps.Keys(prev)) {
				info.Changes = append(info.Changes, "removed "+k)
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return info, err
	}
	if opt.Plan {
		return info, nil
	}
	if info.Status != "current" {
		err = lock.PublishKnowledge("projection: pin "+b.Target, nil, nil, workspace.ProjectionFiles{Next: map[string][]byte{info.Path: data}, Previous: before})
		if err != nil {
			return info, err
		}
		info.Status = "installed"
	}
	if opt.AllowAI || opt.DisableAI {
		value := ""
		if opt.AllowAI {
			value = b.SHA
		}
		if err := workspace.AllowProjectionAI(root, id, value); err != nil {
			return info, err
		}
	}
	return info, nil
}

// Match at setup only. Re-running init never upgrades a pinned definition.
func InstallProfileProjections(root string, profiles []string) error {
	if len(profiles) == 0 {
		return nil
	}
	l, err := loadLibrary(root, false)
	if err != nil {
		return err
	}
	for _, e := range l.entries {
		if !e.Selected || e.Scope == "local" || !e.Auto {
			continue
		}
		for _, p := range profiles {
			if slices.Contains(e.Profiles, p) {
				if _, err := installProjection(root, l.bundles[e.Ref], InstallOptions{}); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

func checkDefinition(dir *os.Root, expected *projection.Bundle) error {
	if expected == nil {
		return nil
	}
	raw, err := wire.Read(dir, recipePath(expected.Root().ID))
	if err != nil {
		return err
	}
	s, err := parseSource(raw)
	if err != nil {
		return err
	}
	if s.bundle.Schema == "" {
		s.bundle, err = projection.Pack(s.recipe, nil)
		if err != nil {
			return err
		}
	}
	if s.bundle.SHA != expected.SHA {
		return errors.New("projection definition changed during build")
	}
	return nil
}
