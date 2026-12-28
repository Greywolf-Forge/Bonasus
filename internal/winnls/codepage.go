package winnls

import "fmt"

type CPInfo struct {
	CodePage                uint16
	MaximumCharacterSize    uint16
	DefaultChar             uint16
	UnicodeDefaultChar      uint16
	TransDefaultChar        uint16
	TransUnicodeDefaultChar uint16
	LeadBytes               [12]byte
}

type CodePage struct {
	info        CPInfo
	multibyte   []byte
	wide        []byte
	dbcs        []byte
	dbcsOffsets [256]uint16
	ready       bool
}

func ParseCodePage(data []byte) (*CodePage, error) {
	owned := append([]byte(nil), data...)
	header, err := region(owned, 0, 26, "code page header")
	if err != nil {
		return nil, err
	}
	headerWords := tableWord(header, 0)
	if headerWords < 13 {
		return nil, fmt.Errorf("%w: code page header length", ErrInvalidData)
	}
	headerBytes := uint64(headerWords) * 2
	if _, err := region(owned, 0, headerBytes, "code page extended header"); err != nil {
		return nil, err
	}
	c := &CodePage{info: CPInfo{
		CodePage: tableWord(header, 1), MaximumCharacterSize: tableWord(header, 2),
		DefaultChar: tableWord(header, 3), UnicodeDefaultChar: tableWord(header, 4),
		TransDefaultChar: tableWord(header, 5), TransUnicodeDefaultChar: tableWord(header, 6),
	}}
	copy(c.info.LeadBytes[:], header[14:26])
	if c.info.CodePage == 0 {
		return nil, fmt.Errorf("%w: physical code page identifier is zero", ErrInvalidData)
	}
	if c.info.MaximumCharacterSize != 1 && c.info.MaximumCharacterSize != 2 {
		return nil, fmt.Errorf("%w: code page character width %d", ErrUnsupported, c.info.MaximumCharacterSize)
	}
	wideDistance, err := readWord(owned, headerBytes, "wide table displacement")
	if err != nil {
		return nil, err
	}
	wideStart := headerBytes + 2*(uint64(wideDistance)+1)
	c.multibyte, err = region(owned, headerBytes+2, 512, "multibyte table")
	if err != nil {
		return nil, err
	}
	cursor := headerBytes + 2 + 512
	glyphFlag, err := readWord(owned, cursor, "glyph table marker")
	if err != nil {
		return nil, err
	}
	cursor += 2
	if glyphFlag != 0 {
		if _, err := region(owned, cursor, 512, "glyph table"); err != nil {
			return nil, err
		}
		cursor += 512
	}
	rangeCount, err := readWord(owned, cursor, "DBCS range count")
	if err != nil {
		return nil, err
	}
	cursor += 2

	if wideStart < cursor+2 {
		return nil, fmt.Errorf("%w: overlapping code page tables", ErrInvalidData)
	}
	markerStart := wideStart - 2
	marker, err := readWord(owned, markerStart, "wide table marker")
	if err != nil {
		return nil, err
	}
	c.wide, err = region(owned, wideStart, 65536*uint64(c.info.MaximumCharacterSize), "wide table")
	if err != nil {
		return nil, err
	}
	switch c.info.MaximumCharacterSize {
	case 1:
		if rangeCount != 0 || c.info.LeadBytes != [12]byte{} {
			return nil, fmt.Errorf("%w: SBCS table has lead-byte ranges", ErrInvalidData)
		}
		if marker != 0 || markerStart != cursor {
			return nil, fmt.Errorf("%w: SBCS pre-wide-table layout", ErrUnsupported)
		}
	case 2:
		if marker != 4 {
			return nil, fmt.Errorf("%w: DBCS wide table marker", ErrUnsupported)
		}
		if rangeCount == 0 || rangeCount > 6 {
			return nil, fmt.Errorf("%w: DBCS range count", ErrInvalidData)
		}
		c.dbcs, err = region(owned, cursor, markerStart-cursor, "DBCS table")
		if err != nil {
			return nil, err
		}
		if len(c.dbcs)%2 != 0 {
			return nil, fmt.Errorf("%w: odd DBCS table size", ErrInvalidData)
		}
		offsetTable, err := region(c.dbcs, 0, 512, "DBCS offset table")
		if err != nil {
			return nil, err
		}
		var lead [256]bool
		lastEnd := -1
		for i := 0; i < 6; i++ {
			lo, hi := int(c.info.LeadBytes[2*i]), int(c.info.LeadBytes[2*i+1])
			if i >= int(rangeCount) {
				if lo != 0 || hi != 0 {
					return nil, fmt.Errorf("%w: excess lead-byte range", ErrInvalidData)
				}
				continue
			}
			if lo == 0 || lo > hi || lo <= lastEnd {
				return nil, fmt.Errorf("%w: invalid lead-byte range", ErrInvalidData)
			}
			for b := lo; b <= hi; b++ {
				lead[b] = true
			}
			lastEnd = hi
		}
		for b := range c.dbcsOffsets {
			offset := tableWord(offsetTable, b)
			if (offset != 0) != lead[b] {
				return nil, fmt.Errorf("%w: lead-byte range/offset disagreement", ErrInvalidData)
			}
			if offset != 0 {
				if offset < 256 {
					return nil, fmt.Errorf("%w: DBCS payload overlaps offset table", ErrInvalidData)
				}
				if _, err := region(c.dbcs, uint64(offset)*2, 512, "DBCS lead-byte payload"); err != nil {
					return nil, err
				}
			}
			c.dbcsOffsets[b] = offset
		}
	}
	c.ready = true
	return c, nil
}

func (c *CodePage) Info() CPInfo {
	if c == nil || !c.ready {
		return CPInfo{}
	}
	return c.info
}

func (c *CodePage) IsLeadByte(b byte) bool {
	return c != nil && c.ready && c.dbcsOffsets[b] != 0
}

func (c *CodePage) DecodeUnit(src []byte) (uint16, int, error) {
	if c == nil || !c.ready {
		return 0, 0, ErrUninitialized
	}
	if len(src) == 0 {
		return 0, 0, ErrIncompleteInput
	}
	offset := c.dbcsOffsets[src[0]]
	if offset == 0 {
		return tableWord(c.multibyte, int(src[0])), 1, nil
	}
	if len(src) < 2 {
		return 0, 0, ErrIncompleteInput
	}
	return tableWord(c.dbcs, int(offset)+int(src[1])), 2, nil
}

func (c *CodePage) EncodeUnit(ch uint16) ([2]byte, int, error) {
	if c == nil || !c.ready {
		return [2]byte{}, 0, ErrUninitialized
	}
	if c.info.MaximumCharacterSize == 1 {
		return [2]byte{c.wide[int(ch)], 0}, 1, nil
	}
	v := tableWord(c.wide, int(ch))
	if v > 0xff {
		return [2]byte{byte(v >> 8), byte(v)}, 2, nil
	}
	return [2]byte{byte(v), 0}, 1, nil
}
