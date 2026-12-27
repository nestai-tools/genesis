package wire

import (
	"bytes"
	"encoding/json"
)

// Frame detaches a nested submission from an already verified message.
// The new root owns its bytes and has no field name from the parent object.
func (e Element) Frame() ([]byte, error) {
	if !e.Valid() {
		return nil, errInvalid
	}
	value, err := materialize(e.value, false)
	if err != nil {
		return nil, err
	}
	return Marshal(value)
}

// Payload carries a separately versioned (or opaque external) record. It is
// a byte vector inside a GNS1 frame. JSON conversion is only for legacy
// publications and explicit text exports, never part of a native round trip.
type Payload []byte

func (p Payload) MarshalJSON() ([]byte, error) {
	if len(p) == 0 {
		return []byte("null"), nil
	}
	if !IsFrame(p) {
		return json.RawMessage(p).MarshalJSON()
	}
	var v any
	if err := Unmarshal(p, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
func (p *Payload) UnmarshalJSON(data []byte) error {
	*p = bytes.Clone(data)
	return nil
}

// Valid also accepts v1 plugin responses. A binary identifier by itself
// does not prove that offsets, types and all nested records are valid.
func Valid(data []byte) bool {
	if !IsFrame(data) {
		return json.Valid(data)
	}
	var root Element
	return Unmarshal(data, &root) == nil
}

// Blobs stores arbitrary immutable file contents without interpreting
// FlatBuffers as UTF-8. SDK maps remain copyable without exposing mutable bytes.
type Blobs map[string][]byte

func FileBytes(files map[string]string) Blobs {
	if files == nil {
		return nil
	}
	blobs := make(Blobs, len(files))
	for k, v := range files {
		blobs[k] = []byte(v)
	}
	return blobs
}
func (files Blobs) Strings() map[string]string {
	if files == nil {
		return nil
	}
	out := make(map[string]string, len(files))
	for k, v := range files {
		out[k] = string(v)
	}
	return out
}

// Row borrows one validated table item. Consumers can project several
// shapes from it without serializing and parsing the item each time.
type Row struct {
	node   Element
	legacy json.RawMessage
}

func Rows(data []byte) ([]Row, error) {
	if IsFrame(data) {
		var nodes []Element
		if err := Unmarshal(data, &nodes); err != nil {
			return nil, err
		}
		rows := make([]Row, len(nodes))
		for i, x := range nodes {
			rows[i].node = x
		}
		return rows, nil
	}
	var legacy []json.RawMessage
	if err := json.Unmarshal(data, &legacy); err != nil {
		return nil, err
	}
	rows := make([]Row, len(legacy))
	for i, x := range legacy {
		rows[i].legacy = x
	}
	return rows, nil
}

func (r Row) Decode(dst any) error {
	if r.node.Valid() {
		return r.node.Decode(dst, false)
	}
	return json.Unmarshal(r.legacy, dst)
}

// Text is used at the model boundary and for human-readable output.
func (r Row) Text() (string, error) {
	if r.node.Valid() {
		var v any
		if err := r.node.Decode(&v, false); err != nil {
			return "", err
		}
		data, err := json.Marshal(v)
		return string(data), err
	}
	return string(r.legacy), nil
}
