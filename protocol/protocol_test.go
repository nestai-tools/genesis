package protocol_test

import (
	"bytes"
	"io"
	"testing"
	"testing/iotest"

	"github.com/nestai-tools/genesis/protocol"
)

func TestEventStream(t *testing.T) {
	type envelope struct {
		Event  string          `json:"event"`
		Record protocol.Record `json:"record"`
	}
	inner, err := protocol.Marshal(map[string]string{"label": "Łódź"})
	if err != nil {
		t.Fatal(err)
	}
	var s bytes.Buffer
	events := []string{"started", "finished"}
	for _, name := range events {
		if err := protocol.Write(&s, envelope{name, inner}); err != nil {
			t.Fatal(err)
		}
	}
	stream := iotest.OneByteReader(&s)
	for _, name := range events {
		var event struct {
			Event  string           `json:"event"`
			Record protocol.Element `json:"record"`
		}
		if err := protocol.Read(stream, 4096, &event); err != nil || event.Event != name {
			t.Fatal(event, err)
		}
		var values map[string]string
		if err := event.Record.Decode(&values, true); err != nil || values["label"] != "Łódź" {
			t.Fatal(values, err)
		}
	}
	if err := protocol.Read(stream, 4096, new(envelope)); err != io.EOF {
		t.Fatal(err)
	}
}

func TestReadRejectsInvalidSizes(t *testing.T) {
	msg, err := protocol.Marshal(map[string]bool{"running": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{msg[:3], msg[:4], msg[:len(msg)-1], msg, {0, 0, 0, 0}, {255, 255, 255, 255}} {
		if err := protocol.Read(bytes.NewReader(data), len(msg)-1, new(any)); err == nil || err == io.EOF {
			t.Fatal(len(data), err)
		}
	}
	for _, data := range [][]byte{msg[:4], msg[:len(msg)-1]} {
		if err := protocol.Read(bytes.NewReader(data), len(msg), new(any)); err != io.ErrUnexpectedEOF {
			t.Fatal(err)
		}
	}
	var dest struct {
		Ready bool `json:"ready"`
	}
	if err := protocol.UnmarshalStrict(msg, &dest); err == nil {
		t.Fatal("ignored unknown field")
	}
}
