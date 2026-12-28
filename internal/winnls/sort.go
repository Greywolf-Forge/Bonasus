package winnls

import (
	"encoding/binary"
	"fmt"
)

const (
	CType1 uint32 = 1
	CType2 uint32 = 2
	CType3 uint32 = 4
)

type SortData struct {
	upper       []byte
	lower       []byte
	ctypeValues []byte
	ctypeIndex  []byte
	ready       bool
}

func ParseSort(data []byte) (*SortData, error) {
	owned := append([]byte(nil), data...)
	header, err := region(owned, 0, 16, "sort header")
	if err != nil {
		return nil, err
	}
	var offsets [4]uint64
	for i := range offsets {
		offsets[i] = uint64(binary.LittleEndian.Uint32(header[i*4 : i*4+4]))
		if offsets[i] < 16 || (i > 0 && offsets[i] <= offsets[i-1]) {
			return nil, fmt.Errorf("%w: sort section ordering", ErrInvalidData)
		}
		if _, err := region(owned, offsets[i], 0, "sort section offset"); err != nil {
			return nil, err
		}
	}
	caseSection, err := region(owned, offsets[1], offsets[2]-offsets[1], "case section")
	if err != nil {
		return nil, err
	}
	marker, err := readWord(caseSection, 0, "default case marker")
	if err != nil {
		return nil, err
	}
	if marker != 1 {
		return nil, fmt.Errorf("%w: default case layout", ErrUnsupported)
	}
	upperWords, err := readWord(caseSection, 2, "upper table length")
	if err != nil {
		return nil, err
	}
	if upperWords == 0 {
		return nil, fmt.Errorf("%w: upper table length", ErrInvalidData)
	}
	s := &SortData{}

	s.upper, err = region(caseSection, 4, (uint64(upperWords)-1)*2, "upper table")
	if err != nil {
		return nil, err
	}
	lowerHeader := 2 + uint64(upperWords)*2
	lowerWords, err := readWord(caseSection, lowerHeader, "lower table length")
	if err != nil {
		return nil, err
	}
	if lowerWords == 0 {
		return nil, fmt.Errorf("%w: lower table length", ErrInvalidData)
	}
	s.lower, err = region(caseSection, lowerHeader+2, (uint64(lowerWords)-1)*2, "lower table")
	if err != nil {
		return nil, err
	}
	if err := validateCase(s.upper, "upper table"); err != nil {
		return nil, err
	}
	if err := validateCase(s.lower, "lower table"); err != nil {
		return nil, err
	}

	ctypeSection, err := region(owned, offsets[2], offsets[3]-offsets[2], "character type section")
	if err != nil {
		return nil, err
	}
	logicalSize, err := readWord(ctypeSection, 0, "character type length")
	if err != nil {
		return nil, err
	}
	valueSize, err := readWord(ctypeSection, 2, "character type value length")
	if err != nil {
		return nil, err
	}
	if logicalSize < 4 || valueSize < 2 || (valueSize-2)%6 != 0 || valueSize == 2 {
		return nil, fmt.Errorf("%w: character type lengths", ErrInvalidData)
	}
	logical, err := region(ctypeSection, 0, uint64(logicalSize), "character type logical table")
	if err != nil {
		return nil, err
	}

	indexStart := 2 + uint64(valueSize)
	s.ctypeValues, err = region(logical, 4, uint64(valueSize)-2, "character type values")
	if err != nil {
		return nil, err
	}
	if indexStart > uint64(len(logical)) {
		return nil, fmt.Errorf("%w: character type index offset", ErrInvalidData)
	}
	s.ctypeIndex, err = region(logical, indexStart, uint64(len(logical))-indexStart, "character type index")
	if err != nil {
		return nil, err
	}
	if err := validateCType(s.ctypeIndex, len(s.ctypeValues)/6); err != nil {
		return nil, err
	}
	s.ready = true
	return s, nil
}

func validateCase(table []byte, part string) error {
	if _, err := region(table, 0, 512, part+" BMP root"); err != nil {
		return err
	}
	for high := 0; high < 256; high++ {

		second, err := region(table, uint64(tableWord(table, high))*2, 32, part+" second level")
		if err != nil {
			return err
		}
		for middle := 0; middle < 16; middle++ {
			if _, err := region(table, uint64(tableWord(second, middle))*2, 32, part+" delta block"); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateCType(index []byte, records int) error {
	if _, err := region(index, 0, 512, "character type BMP root"); err != nil {
		return err
	}
	for high := 0; high < 256; high++ {

		second, err := region(index, uint64(tableWord(index, high)), 32, "character type second level")
		if err != nil {
			return err
		}
		for middle := 0; middle < 16; middle++ {
			leaf, err := region(index, uint64(tableWord(second, middle)), 16, "character type leaf")
			if err != nil {
				return err
			}
			for _, record := range leaf {
				if int(record) >= records {
					return fmt.Errorf("%w: character type record index", ErrInvalidData)
				}
			}
		}
	}
	return nil
}

func caseUnit(table []byte, ch uint16) uint16 {
	second := int(tableWord(table, int(ch>>8)))
	leaf := int(tableWord(table, second+int((ch>>4)&15)))
	delta := tableWord(table, leaf+int(ch&15))
	return ch + delta
}

func (s *SortData) Upper(ch uint16) (uint16, error) {
	if s == nil || !s.ready {
		return 0, ErrUninitialized
	}
	return caseUnit(s.upper, ch), nil
}

func (s *SortData) Lower(ch uint16) (uint16, error) {
	if s == nil || !s.ready {
		return 0, ErrUninitialized
	}
	return caseUnit(s.lower, ch), nil
}

func (s *SortData) CType(ch uint16, kind uint32) (uint16, error) {
	if s == nil || !s.ready {
		return 0, ErrUninitialized
	}
	var column int
	switch kind {
	case CType1:
		column = 0
	case CType2:
		column = 1
	case CType3:
		column = 2
	default:
		return 0, fmt.Errorf("%w: character type kind %d", ErrUnsupported, kind)
	}
	second := int(tableWord(s.ctypeIndex, int(ch>>8)))
	leaf := int(binary.LittleEndian.Uint16(s.ctypeIndex[second+int((ch>>4)&15)*2:]))
	record := int(s.ctypeIndex[leaf+int(ch&15)])
	return tableWord(s.ctypeValues, record*3+column), nil
}
