package cli

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Selection belongs to this invocation, including watch streams. Never touch
// the positional question after -- or use an environment/global format flag.
type frameOutput struct{ io.Writer }

func outputFormat(argv []string, out io.Writer) ([]string, io.Writer, error) {
	end := slices.Index(argv, "--")
	if end < 0 {
		end = len(argv)
	}
	i := slices.Index(argv[:end], "--flatbuffers")
	if i < 0 {
		return argv, out, nil
	}
	for j, s := range argv[:end] {
		if j != i && (s == "--flatbuffers" || s == "--json" || s == "-json" || strings.HasPrefix(s, "--json=") || s == "--a2ui") {
			return nil, nil, errors.New("use one output format")
		}
	}
	args := slices.Clone(argv)
	// Most commands use their existing machine-output mode. Commands that
	// always print a result need no additional flag.
	if args[0] == "instance" || len(args) > 1 && args[0] == "project" && args[1] == "publish" {
		args = slices.Delete(args, i, i+1)
	} else {
		args[i] = "--json"
	}
	return args, frameOutput{out}, nil
}

func writeValue(out io.Writer, v any, pretty bool) error {
	if f, ok := out.(frameOutput); ok {
		return wire.Write(f.Writer, v)
	}
	enc := json.NewEncoder(out)
	if pretty {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(v)
}
