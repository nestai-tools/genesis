package indexes

import (
	"context"
	"errors"
	"net"
	"os"
	"time"

	"github.com/nestai-tools/genesis/internal/platform"
)

var ErrUnavailable = errors.New("local indexes unavailable, run genesis doctor and genesis services start")

// Reachable checks the local Bolt endpoint without opening a session.
func Reachable(ctx context.Context, backend string) bool {
	if backend != Backend {
		return false
	}
	path, err := platform.EnvFile()
	if err != nil {
		return false
	}
	if _, err = os.Stat(path); err != nil {
		return false
	}
	scope, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(scope, "tcp", "127.0.0.1:17687")
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func Check(ctx context.Context, backend string) bool {
	r, err := Open(ctx, backend)
	if err != nil {
		return false
	}
	r.Close()
	return true
}
