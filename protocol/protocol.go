// Package protocol is the public Go codec for Genesis FlatBuffers records,
// CLI streams and HTTP API v2. Each GNS1 frame includes its own length.
package protocol

import (
	"encoding/binary"
	"errors"
	"io"

	"github.com/nestai-tools/genesis/internal/wire"
)

const MediaType = wire.MediaType
const Identifier = wire.Identifier

// Element is a borrowed, validated subtree. Keep its original frame immutable.
// Use Element.Decode for a typed read, or Element.Frame for an independent record.
type Element = wire.Element

// Record embeds a GNS1 frame as a subtree. Payload is a separate byte vector
// used for outputs with their own file format or version.
type Record = wire.Record
type Payload = wire.Payload

// Marshal encodes a value, using the public field names from its json tags.
func Marshal(v any) ([]byte, error) { return wire.Marshal(v) }

// Unmarshal verifies one complete frame. It ignores unknown object fields.
func Unmarshal(frame []byte, dst any) error { return wire.Unmarshal(frame, dst) }

// UnmarshalStrict also rejects fields absent from the destination schema.
func UnmarshalStrict(frame []byte, dst any) error { return wire.UnmarshalStrict(frame, dst) }

// Write emits a complete frame. Writers sharing a stream must synchronize.
func Write(w io.Writer, v any) error { return wire.Write(w, v) }

// Read consumes exactly one frame. maxBytes includes the four-byte prefix.
// It returns io.EOF only between frames. After any error other than a clean
// EOF discard the stream. An Element retains its entire frame.
func Read(r io.Reader, maxBytes int, dst any) error {
	var prefix [4]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return err
	}
	size := int64(binary.LittleEndian.Uint32(prefix[:])) + 4
	if size < 16 || size > int64(maxBytes) {
		return errors.New("invalid or oversized Genesis frame")
	}
	frame := make([]byte, size)
	copy(frame, prefix[:])
	if _, err := io.ReadFull(r, frame[4:]); err != nil {
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	return Unmarshal(frame, dst)
}
