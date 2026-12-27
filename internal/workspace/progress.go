package workspace

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/nestai-tools/genesis/internal/wire"
)

const ProgressPath = ".genesis/progress.gfb"

// Only a missing new record permits fallback. A broken frame may never
// resurrect an older run or make a stale run ID eligible for control.
func LoadProgress(dir *os.Root, out any) error {
	data, err := dir.ReadFile(ProgressPath)
	if errors.Is(err, fs.ErrNotExist) {
		legacy, err := dir.ReadFile(".genesis/progress.json")
		if err != nil {
			return err
		}
		return json.Unmarshal(legacy, out)
	}
	if err != nil {
		return err
	}
	return wire.Unmarshal(data, out)
}
