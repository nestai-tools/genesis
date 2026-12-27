package api

import (
	"errors"
	"io"
	"net/http"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/internal/wire"
)

// The path selects the codec for the entire interaction, including failures,
// async job results and every event. Keep HTTP/1 flushing and deadlines.
type binaryResponse struct{ http.ResponseWriter }

func (w binaryResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func isBinary(w http.ResponseWriter) bool            { _, ok := w.(binaryResponse); return ok }

func binaryReply(w http.ResponseWriter, code int, v any) {
	raw, err := wire.Marshal(v)
	if err != nil {
		code = 500
		raw, _ = wire.Marshal(map[string]string{"error": "cannot encode response"})
	}
	w.Header().Set("Content-Type", wire.MediaType)
	w.WriteHeader(code)
	_, _ = w.Write(raw)
}

func binaryInput(w http.ResponseWriter, r *http.Request, media string, dst any) bool {
	if media != wire.MediaType {
		problem(w, 415, "use "+wire.MediaType)
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxInput))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		problem(w, 413, "request exceeds 8 MiB")
		return false
	}
	var obj wire.Element
	if err != nil || wire.UnmarshalStrict(raw, &obj) != nil {
		problem(w, 400, "expected one GNS1 FlatBuffer")
		return false
	}
	if _, err = obj.Object(); err != nil {
		problem(w, 400, "expected an object")
		return false
	}
	if c, ok := dst.(*call); ok {
		var frame struct {
			Action string       `json:"action"`
			Input  wire.Element `json:"input"`
			AI     bool         `json:"ai"`
		}
		err = obj.Decode(&frame, true)
		*c = call{Action: frame.Action, AI: frame.AI, frame: frame.Input}
	} else {
		err = obj.Decode(dst, true)
	}
	if err != nil {
		problem(w, 400, "invalid fields in request")
		return false
	}
	return true
}

// Answers and bundles are subtrees, not strings. Detach them as complete
// GNS1 records for the same validation path as --submit and --import.
func decodeActionInput(frame wire.Element, dst *genesis.Input) error {
	var input struct {
		genesis.Input
		Answer wire.Element `json:"answer"`
		Bundle wire.Element `json:"bundle"`
	}
	if err := frame.Decode(&input, true); err != nil {
		return err
	}
	var err error
	if !input.Answer.Missing() {
		input.Input.Answer, err = input.Answer.Frame()
		if err != nil {
			return err
		}
	}
	if !input.Bundle.Missing() {
		input.Input.Bundle, err = input.Bundle.Frame()
		if err != nil {
			return err
		}
	}
	*dst = input.Input
	return nil
}
