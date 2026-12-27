package workspace

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis/internal/wire"
)

// LatestSource reads the imported extraction, never a path supplied by a model.
func LatestSource(dir *os.Root, id string) (DocumentRevision, []SourceFragment, string, error) {
	if !documentID.MatchString(id) {
		return DocumentRevision{}, nil, "", fmt.Errorf("invalid document ID %q", id)
	}
	base := filepath.Join("sources", id)
	data, err := wire.Read(dir, filepath.Join(base, documentMetadata))
	if err != nil {
		return DocumentRevision{}, nil, "", err
	}
	doc, err := decodeDocument(data, id)
	if err != nil {
		return DocumentRevision{}, nil, "", err
	}
	if len(doc.Revisions) > 0 {
		return DocumentRevision{}, nil, "", fmt.Errorf("run genesis init to migrate %s", id)
	}
	rev := doc.Revision
	if rev.TeX != "" {
		tex, err := wire.Read(dir, rev.TeX)
		if err != nil {
			return rev, nil, "", err
		}
		if fmt.Sprintf("%x", sha256.Sum256(tex)) != rev.TeXSHA {
			return rev, nil, "", fmt.Errorf("TeX source checksum mismatch for %s", id)
		}
	}
	data, err = wire.Read(dir, rev.Extraction)
	if err != nil {
		return rev, nil, "", err
	}
	var extraction documentExtraction
	if err := wire.Decode(data, &extraction); err != nil {
		return rev, nil, "", err
	}
	if extraction.Fragments == nil {
		return rev, nil, "", fmt.Errorf("%s has no extraction fragments", id)
	}
	return rev, extraction.Fragments, fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// RevisionLock keeps the current source, branch and analysis in sync during
// publication. No lock is held while a model is generating a response.
type RevisionLock struct {
	*os.File
	repo     repository
	id       string
	revision int
}

func LockRevision(dir *os.Root, id string, expected DocumentRevision, extractionSHA string) (*RevisionLock, error) {
	r, err := openRepository(dir.Name())
	if err != nil {
		return nil, err
	}
	lock, err := r.lock()
	if err != nil {
		return nil, err
	}
	rev, _, hash, err := LatestSource(dir, id)
	if err != nil {
		lock.Close()
		return nil, err
	}
	if rev != expected || hash != extractionSHA {
		lock.Close()
		return nil, fmt.Errorf("%s changed during analysis, run again", id)
	}
	if r.auto {
		paths := []string{"sources/" + id + "/" + documentMetadata, "sources/" + id + "/metadata.json", rev.Original, rev.Extraction}
		if rev.TeX != "" {
			paths = append(paths, rev.TeX)
		}
		if rev.Markdown != "" {
			paths = append(paths, rev.Markdown)
		}
		if err := r.clean(paths...); err != nil {
			lock.Close()
			return nil, err
		}
	}
	return &RevisionLock{lock, r, id, rev.Number}, nil
}
