package indexes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/nestai-tools/genesis/internal/platform"
)

var ErrUnavailable = errors.New("local indexes unavailable, run genesis doctor and genesis services start")

// EncoderReady checks model compatibility without sending any source content.
func EncoderReady(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:18091/health", nil)
	if err != nil {
		return false
	}
	res, err := localHTTP.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var health struct {
		Model      string
		Dimensions int
	}
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&health) == nil && health.Model == Model && health.Dimensions == Dimensions
}

// Reachable is a cheap local probe. A real build still checks authentication,
// adapter integrity and the workspace snapshot before publishing anything.
func Reachable(ctx context.Context, backend string) bool {
	path, err := platform.EnvFile()
	if err != nil {
		return false
	}
	if _, err = os.Stat(path); err != nil {
		return false
	}
	scope, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	port := func(addr string) bool {
		c, err := (&net.Dialer{}).DialContext(scope, "tcp", "127.0.0.1:"+addr)
		if err != nil {
			return false
		}
		c.Close()
		return true
	}
	return (backend == "neo4j" || port("15432") && EncoderReady(scope)) && (backend == "pgvector" || port("17687"))
}

// Check authenticates a read-only connection and checks extension availability.
// It never installs an extension or writes a row.
func Check(ctx context.Context, backend string) bool {
	if backend == "pg_search" {
		r, err := Open(ctx, "pgvector")
		if err != nil {
			return false
		}
		defer r.Close()
		var ok bool
		return r.vectors.db.QueryRow(ctx, "SELECT "+paradeAvailable).Scan(&ok) == nil && ok
	}
	r, err := Open(ctx, backend)
	if err != nil {
		return false
	}
	defer r.Close()
	if r.vectors != nil {
		var ok bool
		err = r.vectors.db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_available_extensions WHERE name = 'vector')").Scan(&ok)
		return err == nil && ok
	}
	return true
}
