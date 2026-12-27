package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestRecordPrecedence(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err = dir.Mkdir("versions", 0700); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"label":"v1"}`)
	fresh, err := Marshal(map[string]string{"label": "v2"})
	if err != nil {
		t.Fatal(err)
	}
	put := func(name string, data []byte) {
		t.Helper()
		if err := dir.WriteFile("versions/"+name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("a.json", raw)
	put("b.json", raw)
	put("b.gfb", fresh)
	put("c.gfb", fresh)
	put("d.md", raw)
	if files, err := Records(dir, "versions"); err != nil || !slices.Equal(files, []string{"versions/a.json", "versions/b.gfb", "versions/c.gfb"}) {
		t.Fatal(files, err)
	}
	if files, err := Glob(dir, "versions/*.gfb"); err != nil || !slices.Equal(files, []string{"versions/a.gfb", "versions/b.gfb", "versions/c.gfb"}) {
		t.Fatal(files, err)
	}
	for n, want := range map[string][]byte{"a": raw, "b": fresh, "c": fresh} {
		got, err := ReadFile(filepath.Join(dir.Name(), "versions", n+".gfb"))
		if err != nil || !bytes.Equal(got, want) || !MatchesDigest(dir, "versions/"+n+".gfb", fmt.Sprintf("%x", sha256.Sum256(want))) {
			t.Fatal(n, err)
		}
	}
	put("b.gfb", raw)
	if _, err := Read(dir, "versions/b.gfb"); err == nil || MatchesDigest(dir, "versions/b.gfb", fmt.Sprintf("%x", sha256.Sum256(raw))) {
		t.Fatal("mislabeled native record")
	}
	put("b.gfb", fresh[:len(fresh)-1])
	if _, err := Read(dir, "versions/b.gfb"); err == nil {
		t.Fatal("fell back to an older generation")
	}
	if err := os.Symlink("missing", filepath.Join(dir.Name(), "versions/a.gfb")); err == nil {
		if _, err := Read(dir, "versions/a.gfb"); err == nil {
			t.Fatal("read through dangling symlink")
		}
	}
}

func TestNumberRoundTripAndBounds(t *testing.T) {
	raw := []byte(`[-0,18446744073709551615,18446744073709551616,-9223372036854775808,0.0000000000000000000012300,1e1000]`)
	f, err := FromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	var values []json.Number
	if err = Unmarshal(f, &values); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(values)
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatal(string(out), err)
	}
	typed, err := SchemaValue(f)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(typed, []any{values[0], values[1], values[2], values[3], values[4], values[5]}) {
		t.Fatal(typed)
	}
	for _, bad := range []json.Number{"1e", "-", "NaN", "01", " 2", "Inf", "1."} {
		if _, err = Marshal(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, bad := range []any{uint64(math.MaxUint64), -129, 128, json.Number("2.2")} {
		x, err := Marshal(bad)
		if err != nil {
			t.Fatal(err)
		}
		var target int8 = 7
		if Unmarshal(x, &target) == nil || target != 7 {
			t.Fatal("invalid conversion", bad, target)
		}
	}
}

func TestFrameRejectsInvalidOffsetsAndKeys(t *testing.T) {
	f, err := Marshal(map[string]any{"aaaa": 1, "bbbb": []string{"ok"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		bytes.Replace(f, []byte("aaaa"), []byte("bbbb"), 1),
		bytes.Replace(f, []byte("aaaa"), []byte("\xffaaa"), 1),
		bytes.Replace(f, []byte("GNS1"), []byte("GNS0"), 1),
	} {
		var x any
		if Unmarshal(bad, &x) == nil {
			t.Fatal("invalid frame accepted")
		}
	}
	root := int(binary.LittleEndian.Uint32(f[4:])) + 4
	for _, off := range []uint32{0, 1, 2, math.MaxUint32, math.MaxInt32} {
		bad := bytes.Clone(f)
		binary.LittleEndian.PutUint32(bad[root:], off)
		var x any
		if Unmarshal(bad, &x) == nil {
			t.Fatal("invalid vtable", off)
		}
	}
	if _, err := FromJSON([]byte("{} {}")); err == nil {
		t.Fatal("two JSON values")
	}
}

type benchmarkHit struct {
	Document string  `json:"document"`
	Page     int     `json:"page"`
	Body     string  `json:"text"`
	Score    float64 `json:"score"`
}

func BenchmarkPacket(b *testing.B) {
	var packet []benchmarkHit
	for i := range 20 {
		packet = append(packet, benchmarkHit{"SRC-100", i + 1, strings.Repeat("Wniosek złożony w terminie. ", 20), 1.25})
	}
	for _, format := range []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{{"json", json.Marshal, json.Unmarshal}, {"flatbuffers", Marshal, Unmarshal}} {
		b.Run(format.name, func(b *testing.B) {
			buf, err := format.marshal(packet)
			if err != nil {
				b.Fatal(err)
			}
			var decoded []benchmarkHit
			if err := format.unmarshal(buf, &decoded); err != nil || !reflect.DeepEqual(decoded, packet) {
				b.Fatal(err)
			}
			b.Run("encode", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := format.marshal(packet); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("stream", func(b *testing.B) {
				b.ReportAllocs()
				write := Write
				if format.name == "json" {
					write = func(w io.Writer, v any) error { return json.NewEncoder(w).Encode(v) }
				}
				for b.Loop() {
					if err := write(io.Discard, packet); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("decode", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					var dst []benchmarkHit
					if err := format.unmarshal(buf, &dst); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

func TestStreamDigest(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	data, err := Marshal(strings.Repeat("Zawartość źródła", 50000))
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("%x", sha256.Sum256(data))
	for i, raw := range [][]byte{data, data[:len(data)-1], append(bytes.Clone(data), 0)} {
		if err := dir.WriteFile("a.gfb", raw, 0600); err != nil {
			t.Fatal(err)
		}
		if MatchesDigest(dir, "a.gfb", key) != (i == 0) || MatchesDigest(dir, "a.gfb", fmt.Sprintf("%x", sha256.Sum256(raw))) != (i == 0) {
			t.Fatalf("bad verification of sample %d", i)
		}
	}
	if MatchesDigest(dir, "../a.gfb", key) {
		t.Fatal("escaped root")
	}
}
