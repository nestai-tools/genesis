// Package localconfig reads small local settings files without sourcing shell code.
package localconfig

import (
	"bytes"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
)

func File(root *os.Root, name string) ([]byte, error) {
	const limit = 1 << 20
	fail := errors.New("cannot read local settings file " + name)
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fail
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, fail
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return nil, fail
	}
	return bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), nil
}

func Key(data []byte, name string) string {
	// Same assignment and quoting rules as Grantoza. Never execute a dotenv file.
	assignment := regexp.MustCompile(`^\s*(?:export\s+)?` + regexp.QuoteMeta(name) + `\s*=\s*(.*)`)
	var key string
	for line := range bytes.Lines(data) {
		m := assignment.FindSubmatch(line)
		if m == nil {
			continue
		}
		key = strings.TrimSpace(string(m[1]))
		if len(key) >= 2 && (key[0] == '\'' || key[0] == '"') && key[0] == key[len(key)-1] {
			key = strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(key[1 : len(key)-1])
		} else if i := strings.IndexAny(key, " \t"); i >= 0 && strings.HasPrefix(strings.TrimSpace(key[i:]), "#") {
			key = key[:i]
		}
	}
	return key
}
