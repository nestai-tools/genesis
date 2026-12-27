package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/wire"
)

// MarkdownDB is disposable and local to this checkout. The registry only
// notes file presence. A full freshness check belongs to project sqlite.
const MarkdownDB = ".genesis/markdown.sqlite"

func hasMarkdownDB(root string) bool {
	d, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer d.Close()
	base, err := d.Lstat(".genesis")
	if err != nil || !base.IsDir() {
		return false
	}
	f, err := d.Lstat(MarkdownDB)
	return err == nil && f.Mode().IsRegular() && f.Size() > 0
}

// Only the fields needed for local diagnostics and generation retention.
// workspace_id in legacy receipts is the physical database namespace.
type receiptInfo struct {
	Space      string `json:"workspace_id"`
	Generation string `json:"generation"`
	Head       string `json:"git_trees_sha256"`
	Nodes      int    `json:"nodes"`
	Backend    string `json:"backend"`
}

func readReceipt(root string) (receiptInfo, error) {
	var v receiptInfo
	d, err := os.OpenRoot(root)
	if err != nil {
		return v, err
	}
	defer d.Close()
	raw, err := wire.Read(d, ".genesis/indexes.gfb")
	if err != nil {
		return v, err
	}
	if wire.Decode(raw, &v) != nil || v.Space == "" || !validUUID(v.Generation) {
		return v, errors.New("invalid index receipt")
	}
	return v, nil
}

func processing(root string, now time.Time) bool {
	d, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer d.Close()
	var p struct {
		Phase   string
		Updated time.Time `json:"updated_at"`
	}
	if LoadProgress(d, &p) != nil {
		return false
	}
	if p.Phase == "paused" || p.Phase == "running" {
		if f, err := d.Open(".genesis/run.lock"); err == nil {
			defer f.Close()
			if platform.Lock(f, false, true) == platform.Busy {
				return true
			}
		}
	}
	return (p.Phase == "running" || p.Phase == "checking") && now.Sub(p.Updated) < 12*time.Minute
}

func (e *registryEntry) observe(now time.Time, checkHead bool) {
	e.SQLite = false
	e.Available = false
	if err := e.check(); err != nil {
		e.Status = "CONFLICT"
		if os.IsNotExist(err) {
			e.Status = "MISSING"
			if e.MissingSince.IsZero() {
				e.MissingSince = now
			}
		}
		return
	}
	e.Available = true
	e.LastSeen = now
	e.MissingSince = time.Time{}
	e.Status = "UNINDEXED"
	e.SQLite = hasMarkdownDB(e.Path)
	if e.SQLite {
		e.Status = "LOCAL"
	}
	e.Generation, e.Nodes = "", 0
	v, err := readReceipt(e.Path)
	if err == nil && v.Backend == "neo4j" && (v.Space == e.Space || e.InstanceID == "" && v.Space == legacySpace(e.Path)) {
		e.Generation, e.Nodes = v.Generation, v.Nodes
		e.Status = "READY"
		if checkHead && (v.Head == "" || ProjectionHead(e.Path) != v.Head) {
			e.Status = "STALE"
		}
	} else if err != nil && !os.IsNotExist(err) {
		e.Status = "CONFLICT"
	}
	if processing(e.Path, now) && e.Status != "CONFLICT" {
		e.Status = "PROCESSING"
	}
}

// Writers hold a shared operation lock before snapshotting. GC takes an
// exclusive nonblocking lock before inspecting receipts or deleting anything.
func ProjectionGuard(exclusive bool) (*os.File, error) {
	path, err := registryPath()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "projections.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := platform.Lock(f, exclusive, exclusive); err != nil {
		f.Close()
		return nil, fmt.Errorf("active projection operation: %w", err)
	}
	return f, nil
}

// Recheck every registered and detached copy while excluding new bindings.
// Unknown or unavailable copies retain their last known generation.
func RecordPublication(root, space, previous string, drop func() error) error {
	path, lock, err := lockRegistry()
	if err != nil {
		return err
	}
	defer lock.Close()
	entries, err := readRegistry(path)
	if err != nil {
		return err
	}
	root, err = canonical(root)
	if err != nil {
		return err
	}
	_, e := entries.byPath(root)
	if e.Space != space || e.InstanceID == "" {
		return errors.New("workspace binding changed during publication")
	}
	e.observe(time.Now().UTC(), false)
	if !e.Available || e.Status == "CONFLICT" {
		return errors.New("cannot verify published workspace")
	}
	entries.put(e)
	if err := writeRecord(path, entries); err != nil {
		return err
	}
	if previous == "" || drop == nil {
		return nil
	}
	for _, copy := range entries.records() {
		if copy.Space != space {
			continue
		}
		if err := copy.check(); err != nil {
			return nil
		}
		if pinned, err := releasePinned(copy.Path, space, previous); err != nil || pinned {
			return nil
		}
		v, err := readReceipt(copy.Path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || v.Space != space || v.Generation == previous {
			return nil
		}
	}
	return drop()
}

// Git clones do not include .genesis/. Reuse a local copy's receipt only
// when both checkouts have identical, clean projection input trees.
func (r registry) attachMatching(e registryEntry) error {
	if _, err := readReceipt(e.Path); !os.IsNotExist(err) {
		return nil
	}
	for _, other := range r.records() {
		if other.Path == e.Path || other.Space != e.Space || other.WorkspaceID != e.WorkspaceID || other.check() != nil {
			continue
		}
		source, err := os.OpenRoot(other.Path)
		if err != nil {
			continue
		}
		data, err := wire.Read(source, ".genesis/indexes.gfb")
		source.Close()
		var receipt receiptInfo
		if err != nil || wire.Decode(data, &receipt) != nil || receipt.Space != e.Space || !validUUID(receipt.Generation) || receipt.Head == "" {
			continue
		}
		if ProjectionHead(e.Path) != receipt.Head || ProjectionHead(other.Path) != receipt.Head {
			continue
		}
		target, err := os.OpenRoot(e.Path)
		if err != nil {
			return err
		}
		defer target.Close()
		data, err = wire.Frame(data)
		if err == nil {
			err = Publish(target, ".genesis/indexes.gfb", data, true)
		}
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	return nil
}
