package sfnt

import (
	"encoding/binary"
	"fmt"
	"slices"
)

func Tables(data []byte, index int, names ...string) (map[string][]byte, string, error) {
	if index < 0 {
		return nil, "", fmt.Errorf("invalid font face index %d", index)
	}
	u16 := binary.BigEndian.Uint16
	u32 := binary.BigEndian.Uint32
	var directory uint32
	if len(data) < 12 {
		return nil, "", fmt.Errorf("truncated SFNT header")
	}
	if string(data[:4]) == "ttcf" {
		n := u32(data[8:12])
		if uint64(index) >= uint64(n) || uint64(n)*4 > uint64(len(data)-12) {
			return nil, "", fmt.Errorf("invalid TTC face directory")
		}
		directory = u32(data[12+4*index:])
	} else if index != 0 {
		return nil, "", fmt.Errorf("index %d outside individual SFNT face", index)
	}
	if uint64(directory)+12 > uint64(len(data)) {
		return nil, "", fmt.Errorf("invalid SFNT directory")
	}
	d := data[directory:]
	count := int(u16(d[4:6]))
	if count > (len(d)-12)/16 {
		return nil, "", fmt.Errorf("truncated SFNT table records")
	}
	tables := map[string][]byte{}
	for i := 0; i < count; i++ {
		entry := d[12+i*16:][:16]
		name := string(entry[:4])
		if !slices.Contains(names, name) {
			continue
		}
		off, length := u32(entry[8:12]), u32(entry[12:16])
		end := uint64(off) + uint64(length)
		if end > uint64(len(data)) {
			return nil, "", fmt.Errorf("truncated %s font table", name)
		}
		if _, exists := tables[name]; exists {
			return nil, "", fmt.Errorf("duplicate %s font table", name)
		}
		tables[name] = data[off:end]
	}
	return tables, string(d[:4]), nil
}
