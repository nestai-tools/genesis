// Command fixture encodes the JSON of one test record with the Go writer
// used by Genesis. It only uses stdin and stdout, never the source project.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/nestai-tools/genesis/internal/wire"
)

func main() {
	data, err := io.ReadAll(os.Stdin)
	if err == nil {
		data, err = wire.FromJSON(data)
	}
	if err == nil {
		_, err = os.Stdout.Write(data)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
