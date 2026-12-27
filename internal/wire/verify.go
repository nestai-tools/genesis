package wire

import (
	"encoding/binary"

	"github.com/nestai-tools/genesis/internal/wire/fb"
)

// Check every present field, including the fields ignored by the target
// type. Offset arithmetic is performed in uint64 before generated accessors
// may narrow it to a FlatBuffers UOffsetT. Vtables can be shared.
func validTable(v *fb.Value) bool {
	tab := v.Table()
	b := tab.Bytes
	pos, end := uint64(tab.Pos), uint64(len(b))
	if pos < 12 || pos+4 > end || pos%4 != 0 {
		return false
	}
	u16 := func(i uint64) uint64 { return uint64(binary.LittleEndian.Uint16(b[i:])) }
	u32 := func(i uint64) uint64 { return uint64(binary.LittleEndian.Uint32(b[i:])) }
	vt := uint64(int64(pos) - int64(int32(u32(pos))))
	if vt < 12 || vt > end-4 || vt%2 != 0 {
		return false
	}
	size, width := u16(vt), u16(vt+2)
	if size < 4 || size > 22 || size%2 != 0 || vt+size > end || width < 4 || pos+width > end || vt <= pos && vt+size > pos {
		return false
	}
	// The Go builder deduplicates vtables by field offsets. Tables
	// with identical slots can have different trailing alignment bytes.
	// A shared vtable can therefore describe padding which is already
	// occupied by the following vector. Never permit overlap with a slot.
	used, first := pos+4, end
	if vt > pos {
		first = vt
	}
	var present uint16
	lengths := [9]uint64{4, 1, 1, 8, 8, 8, 4, 4, 4}
	for i, n := range lengths {
		index := uint64(4 + 2*i)
		if index >= size {
			break
		}
		off := u16(vt + index)
		if off == 0 {
			continue
		}
		present |= 1 << i
		at := pos + off
		if off < 4 || off+n > width || at%n != 0 {
			return false
		}
		used = max(used, at+n)
		if i == 2 && b[at] > 1 {
			return false
		}
		if n != 4 {
			continue
		}
		start := at + u32(at)
		first = min(first, start)
		if start+4 > end || start%4 != 0 {
			return false
		}
		count := u32(start)
		body := start + 4
		switch i {
		case 0, 6:
			if body+count >= end || b[body+count] != 0 {
				return false
			}
		case 7:
			if body+count > end {
				return false
			}
		case 8:
			if body+4*count > end {
				return false
			}
			// A child table follows its vector, including when a malicious
			// offset would wrap in the generated 32-bit accessor.
			for field := body; field < body+4*count; field += 4 {
				child := field + u32(field)
				if child < body+4*count || child+4 > end {
					return false
				}
			}
		}
	}
	if first < used || vt <= pos && first < pos+width || first+7 < pos+width {
		return false
	}
	kind := v.Kind()
	if kind > fb.KindDecimal {
		return false
	}
	allowed := uint16(3)
	if kind == fb.KindDecimal {
		allowed |= 1 << 6
	} else if kind != fb.KindNull {
		allowed |= 1 << min(kind+1, 8)
	}
	if kind >= fb.KindText && present&(allowed&^3) == 0 {
		return false
	}
	return present & ^allowed == 0
}
