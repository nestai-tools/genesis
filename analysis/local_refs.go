package analysis

import (
	"strconv"
	"strings"
)

func newLocalRefs() *localRefs {
	return &localRefs{short: map[string]string{}, full: map[string]string{}}
}

// Only structured identifiers are translated. A UUID inside a verbatim
// quote, document name, label or reason must never be rewritten.
type localRefs struct {
	short map[string]string
	full  map[string]string
}

func (r *localRefs) encode(id string) string {
	if r == nil || id == "" {
		return id
	}
	if code, ok := r.short[id]; ok {
		return code
	}
	code := id
	if len(id) > 8 || strings.HasPrefix(id, "#") {
		code = "#" + strconv.Itoa(len(r.short)+1)
	}
	r.short[id], r.full[code] = code, id
	return code
}

func (r *localRefs) decode(code string) string {
	if r == nil {
		return code
	}
	return r.full[code]
}
