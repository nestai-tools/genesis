package workspace

import (
	"errors"
	"fmt"
	"slices"
)

// Link is a local read grant. A checkout cannot grant itself access via a
// committed file. Bind both identities so a different clone is never selected.
type Link struct {
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id"`
	InstanceID  string `json:"instance_id"`
}

func (r registry) linkOwner(root string) (registryEntry, error) {
	path, err := canonical(root)
	if err != nil {
		return registryEntry{}, err
	}
	name, owner := r.byPath(path)
	if name == "" || owner.InstanceID == "" || owner.WorkspaceID == "" {
		return owner, errors.New("register this workspace before linking")
	}
	return owner, owner.check()
}

// EditLinks returns the saved list even when a target is missing, so that
// an obsolete grant can still be removed without opening its directory.
func EditLinks(root, action, name string) ([]Link, error) {
	path, lock, err := lockRegistry()
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	r, err := readRegistry(path)
	if err != nil {
		return nil, err
	}
	owner, err := r.linkOwner(root)
	if err != nil {
		return nil, err
	}
	if r.Links == nil {
		r.Links = map[string][]Link{}
	}
	links := r.Links[owner.InstanceID]
	switch action {
	case "links":
		return append([]Link{}, links...), nil
	case "link":
		t, ok := r.Workspaces[name]
		if !ok || t.InstanceID == "" || t.WorkspaceID == "" {
			return nil, fmt.Errorf("unknown or unregistered target %q", name)
		}
		if err := t.check(); err != nil {
			return nil, err
		}
		if owner.WorkspaceID == t.WorkspaceID {
			return nil, errors.New("cannot link a workspace to itself or another copy of itself")
		}
		for _, l := range links {
			if l.InstanceID == t.InstanceID && l.WorkspaceID == t.WorkspaceID {
				return links, nil
			}
			if l.Name == name || l.WorkspaceID == t.WorkspaceID {
				return nil, errors.New("unlink the previous dependency first")
			}
		}
		links = append(links, Link{name, t.WorkspaceID, t.InstanceID})
	case "unlink":
		i := slices.IndexFunc(links, func(l Link) bool { return l.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("unknown link %q", name)
		}
		links = slices.Delete(links, i, i+1)
	default:
		return nil, errors.New("expected link, unlink or links")
	}
	r.Links[owner.InstanceID] = links
	return links, writeRecord(path, r)
}

// Linked returns the local registration followed by its direct dependencies.
// No transitive access, name fallback or silent omission of unavailable sources.
func Linked(root string) ([]Registration, error) {
	r, err := loadRegistry()
	if err != nil {
		return nil, err
	}
	owner, err := r.linkOwner(root)
	if err != nil {
		return nil, err
	}
	members := []Registration{owner.Registration}
	seen := map[string]bool{owner.WorkspaceID: true}
	for _, l := range r.Links[owner.InstanceID] {
		t, ok := r.Workspaces[l.Name]
		if !ok || t.InstanceID != l.InstanceID || t.WorkspaceID != l.WorkspaceID || seen[l.WorkspaceID] {
			return nil, fmt.Errorf("linked workspace %q unavailable or identity changed, check workspace links", l.Name)
		}
		if err := t.check(); err != nil {
			return nil, fmt.Errorf("linked workspace %q: %w", l.Name, err)
		}
		seen[t.WorkspaceID] = true
		members = append(members, t.Registration)
	}
	return members, nil
}
