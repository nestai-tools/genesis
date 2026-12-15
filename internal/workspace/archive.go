package workspace

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const archiveReadLimit = 100 << 20

type documentArchive struct {
	reader *zip.ReadCloser
	budget int64
}

func (source *documentArchive) readPart(name string) ([]byte, error) {
	part, err := source.reader.Open(name)
	if err != nil {
		return nil, err
	}
	defer part.Close()
	data, err := io.ReadAll(io.LimitReader(part, source.budget+1))
	if err != nil {
		return nil, err
	}
	source.budget -= int64(len(data))
	if source.budget < 0 {
		return nil, errors.New("document archive exceeds the 100 MiB extraction limit")
	}
	return data, nil
}

func (source *documentArchive) readXML(name string, result any) error {
	data, err := source.readPart(name)
	if err != nil {
		return err
	}
	data, transcoded, err := archiveUTF8(data)
	if err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	if transcoded {
		decoder.CharsetReader = func(encoding string, input io.Reader) (io.Reader, error) {
			switch strings.ToLower(encoding) {
			case "utf-16", "utf-16le", "utf-16be":
				return input, nil
			default:
				return nil, fmt.Errorf("unsupported XML encoding %q", encoding)
			}
		}
	}
	if err := decoder.Decode(result); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

func archiveUTF8(data []byte) ([]byte, bool, error) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	default:
		if !utf8.Valid(data) {
			return nil, false, errors.New("expected UTF-8 or UTF-16 text")
		}
		return bytes.TrimPrefix(data, []byte("\uFEFF")), false, nil
	}
	if len(data)%2 != 0 {
		return nil, false, errors.New("invalid UTF-16 length")
	}
	units := make([]uint16, (len(data)-2)/2)
	for index := range units {
		units[index] = order.Uint16(data[2+index*2:])
	}
	return []byte(string(utf16.Decode(units))), true, nil
}
