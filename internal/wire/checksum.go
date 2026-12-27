package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var buffers = sync.Pool{New: func() any { return new([128 << 10]byte) }}

// MatchesDigest is for records that have already been validated when
// publishing an index. Verify the exact bytes without retaining a multi-MB
// file just to compare a stored digest. Like Read, an existing native name
// always wins, and a mislabeled .gfb must fail closed.
func MatchesDigest(dir *os.Root, name, want string) bool {
	info, err := Stat(dir, name)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := dir.Open(filepath.Join(filepath.Dir(name), info.Name()))
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	buf := buffers.Get().(*[128 << 10]byte)
	defer func() { clear(buf[:]); buffers.Put(buf) }()
	var total int64
	if strings.HasSuffix(info.Name(), Extension) {
		head := buf[:16]
		if _, err := io.ReadFull(f, head); err != nil || string(head[8:12]) != Identifier ||
			int64(binary.LittleEndian.Uint32(head))+4 != info.Size() {
			return false
		}
		h.Write(head)
		total = int64(len(head))
	}
	// Avoid os.File.WriteTo allocating its own buffer for a non-file sink.
	n, err := io.CopyBuffer(h, struct{ io.Reader }{f}, buf[:])
	return err == nil && total+n == info.Size() && hex.EncodeToString(h.Sum(nil)) == want
}

// Digest hashes the native representation directly from its builder.
// It does not allocate a detached frame just to calculate a cache key.
func Digest(v any) (string, error) {
	h := sha256.New()
	if err := Write(h, v); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
