package winnls

import (
	"encoding/binary"
	"fmt"
	"sort"
)

const (
	localeHeaderBytes = 68
	localeIndexBytes  = 8
	localeANSIOffset  = 0x6e
)

type localeANSI struct {
	lcid uint32
	ansi uint16
}

type LocaleData struct {
	entries []localeANSI
	ready   bool
}

func ParseLocaleData(data []byte) (*LocaleData, error) {
	outer, err := region(data, 0, 32, "locale outer header")
	if err != nil {
		return nil, err
	}
	start := uint64(binary.LittleEndian.Uint32(outer[16:20]))
	end := uint64(binary.LittleEndian.Uint32(outer[20:24]))
	if start < 32 || end <= start {
		return nil, fmt.Errorf("%w: locale section bounds", ErrInvalidData)
	}
	section, err := region(data, start, end-start, "locale section")
	if err != nil {
		return nil, err
	}
	header, err := region(section, 0, localeHeaderBytes, "locale header")
	if err != nil {
		return nil, err
	}
	if binary.LittleEndian.Uint32(header[8:12]) != 7 || string(header[12:16]) != "NSDS" {
		return nil, fmt.Errorf("%w: locale version or magic", ErrUnsupported)
	}
	indexCount := uint64(binary.LittleEndian.Uint16(header[30:32]))
	recordCount := uint64(binary.LittleEndian.Uint16(header[32:34]))
	recordSize := uint64(binary.LittleEndian.Uint16(header[34:36]))
	recordOffset := uint64(binary.LittleEndian.Uint32(header[36:40]))
	indexOffset := uint64(binary.LittleEndian.Uint32(header[44:48]))
	stringsOffset := uint64(binary.LittleEndian.Uint32(header[64:68]))
	if indexCount == 0 || recordCount == 0 || recordSize < localeANSIOffset+2 {
		return nil, fmt.Errorf("%w: locale counts or record size", ErrInvalidData)
	}
	if indexOffset < localeHeaderBytes || recordOffset < localeHeaderBytes ||
		stringsOffset < localeHeaderBytes {
		return nil, fmt.Errorf("%w: locale table overlaps header", ErrInvalidData)
	}

	tables, err := region(section, 0, stringsOffset, "locale tables")
	if err != nil {
		return nil, err
	}
	indexSize, recordsSize := indexCount*localeIndexBytes, recordCount*recordSize
	index, err := region(tables, indexOffset, indexSize, "LCID index")
	if err != nil {
		return nil, err
	}
	records, err := region(tables, recordOffset, recordsSize, "locale records")
	if err != nil {
		return nil, err
	}
	if indexOffset < recordOffset+recordsSize && recordOffset < indexOffset+indexSize {
		return nil, fmt.Errorf("%w: overlapping LCID index and locale records", ErrInvalidData)
	}
	entries := make([]localeANSI, int(indexCount))
	for i := range entries {
		row := index[i*localeIndexBytes : (i+1)*localeIndexBytes]
		lcid := binary.LittleEndian.Uint32(row[:4])
		record := uint64(binary.LittleEndian.Uint16(row[4:6]))
		if i != 0 && lcid <= entries[i-1].lcid {
			return nil, fmt.Errorf("%w: LCID index is not strictly ordered", ErrInvalidData)
		}
		if record >= recordCount {
			return nil, fmt.Errorf("%w: LCID record index %d", ErrInvalidData, record)
		}
		offset := record*recordSize + localeANSIOffset
		entries[i] = localeANSI{lcid: lcid, ansi: binary.LittleEndian.Uint16(records[offset : offset+2])}
	}
	return &LocaleData{entries: entries, ready: true}, nil
}

func (l *LocaleData) DefaultANSI(lcid uint32) (uint16, error) {
	if l == nil || !l.ready {
		return 0, ErrUninitialized
	}
	i := sort.Search(len(l.entries), func(i int) bool { return l.entries[i].lcid >= lcid })
	if i == len(l.entries) || l.entries[i].lcid != lcid {
		return 0, fmt.Errorf("%w: unknown exact LCID %#08x", ErrUnsupported, lcid)
	}
	return l.entries[i].ansi, nil
}
