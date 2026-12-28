// SPDX-License-Identifier: MIT

package nap

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const nifHeaderPrefix = "Gamebryo File Format, Version "
const netImmerseHeaderPrefix = "NetImmerse File Format, Version "
const NIFContainerHeaderSchema = "bonasus/nif-container-header/v1"

type NIFContainerHeader struct {
	Schema               string
	Version              string
	VersionCode          uint32
	Endian               uint8
	UserVersion          uint32
	RecordCount          uint32
	RecordTypeTable      []string
	RecordTypeIndices    []uint16
	Groups               []uint32
	PayloadOffset        uint32
	HasEndianness        bool
	HasInlineRecordTypes bool
	HasRecordSeparators  bool
	HasRecordSizes       bool
	HasStringTable       bool
}

type nifContainerProfile struct {
	version              string
	versionCode          uint32
	hasEndianness        bool
	hasUserVersion       bool
	hasRecordTypeListing bool
	hasInlineRecordTypes bool
	hasRecordSizes       bool
	hasStringTable       bool
	hasGroups            bool
	hasRecordSeparators  bool
}

var admittedNIFContainerProfiles = map[uint32]nifContainerProfile{

	0x04020100: {
		version: "4.2.1.0", versionCode: 0x04020100, hasInlineRecordTypes: true,
	},
	0x04020200: {
		version: "4.2.2.0", versionCode: 0x04020200, hasInlineRecordTypes: true,
	},
	0x0a000100: {
		version: "10.0.1.0", versionCode: 0x0a000100,
		hasRecordTypeListing: true, hasGroups: true, hasRecordSeparators: true,
	},
	0x14000004: {
		version:              "20.0.0.4",
		versionCode:          0x14000004,
		hasEndianness:        true,
		hasUserVersion:       true,
		hasRecordTypeListing: true,
		hasGroups:            true,
	},
	0x0a020000: {
		version:              "10.2.0.0",
		versionCode:          0x0a020000,
		hasUserVersion:       true,
		hasRecordTypeListing: true,
		hasGroups:            true,
	},
	0x0a010000: {
		version:              "10.1.0.0",
		versionCode:          0x0a010000,
		hasUserVersion:       true,
		hasRecordTypeListing: true,
		hasGroups:            true,
		hasRecordSeparators:  true,
	},
}

func DecodeNIFContainerHeader(data []byte) (NIFContainerHeader, error) {
	return ReadNIFContainerHeader(bufio.NewReader(bytes.NewReader(data)), int64(len(data)))
}

func ReadNIFContainerHeader(r *bufio.Reader, size int64) (NIFContainerHeader, error) {
	return readNIFContainerHeader(r, size, false)
}

func decodeCurrentSourceHeader(data []byte) (NIFContainerHeader, error) {
	return readNIFContainerHeader(bufio.NewReader(bytes.NewReader(data)), int64(len(data)), true)
}

func readNIFContainerHeader(r *bufio.Reader, size int64, source bool) (NIFContainerHeader, error) {
	return readNIFContainerHeaderAtBase(r, size, source, nil)
}

func readNIFContainerHeaderAtBase(r *bufio.Reader, size int64, source bool, onBase func(NIFContainerHeader) error) (NIFContainerHeader, error) {
	if size < 0 {
		return NIFContainerHeader{}, errors.New("negative NIF length")
	}
	cursor := nifByteCursor{input: r, total: size}
	var banner strings.Builder
	for {
		b, err := cursor.u8()
		if err != nil {
			return NIFContainerHeader{}, fmt.Errorf("NIF version banner: %w", err)
		}
		if b == '\n' {
			break
		}

		if banner.Len() >= len(netImmerseHeaderPrefix)+16 {
			return NIFContainerHeader{}, errors.New("invalid NIF version banner")
		}
		banner.WriteByte(b)
	}
	line := strings.TrimSuffix(banner.String(), "\r")
	prefix := nifHeaderPrefix
	if strings.HasPrefix(line, netImmerseHeaderPrefix) {
		prefix = netImmerseHeaderPrefix
	} else if !strings.HasPrefix(line, prefix) {
		return NIFContainerHeader{}, fmt.Errorf("nif container header %q does not use a NIF prefix", line)
	}
	versionText := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	versionFromText, err := encodeNIFVersion(versionText)
	if err != nil {
		return NIFContainerHeader{}, fmt.Errorf("nif container version string: %w", err)
	}

	versionCode, err := cursor.u32()
	if err != nil {
		return NIFContainerHeader{}, fmt.Errorf("nif container encoded version: %w", err)
	}
	if versionCode != versionFromText {
		return NIFContainerHeader{}, fmt.Errorf(
			"nif container version mismatch: text=%s/%08x encoded=%08x",
			versionText,
			versionFromText,
			versionCode,
		)
	}

	profile, ok := admittedNIFContainerProfiles[versionCode]
	if !ok {
		return NIFContainerHeader{}, fmt.Errorf("unsupported NIF container version %s", versionText)
	}
	if versionText != profile.version {
		return NIFContainerHeader{}, fmt.Errorf(
			"nif container admitted version code %08x has unexpected text %q",
			versionCode,
			versionText,
		)
	}

	header := NIFContainerHeader{
		Schema:               NIFContainerHeaderSchema,
		Version:              profile.version,
		VersionCode:          versionCode,
		Endian:               1,
		HasEndianness:        profile.hasEndianness,
		HasInlineRecordTypes: profile.hasInlineRecordTypes,
		HasRecordSeparators:  profile.hasRecordSeparators,
		HasRecordSizes:       profile.hasRecordSizes,
		HasStringTable:       profile.hasStringTable,
	}

	if profile.hasEndianness {
		header.Endian, err = cursor.u8()
		if err != nil {
			return NIFContainerHeader{}, fmt.Errorf("nif container endianness: %w", err)
		}
		if header.Endian != 1 {
			return NIFContainerHeader{}, fmt.Errorf("unsupported NIF endianness marker %d", header.Endian)
		}
	}
	if profile.hasUserVersion {
		header.UserVersion, err = cursor.u32()
		if err != nil {
			return NIFContainerHeader{}, fmt.Errorf("nif container user version: %w", err)
		}
	}

	header.RecordCount, err = cursor.u32()
	if err != nil {
		return NIFContainerHeader{}, fmt.Errorf("nif container record count: %w", err)
	}
	if onBase != nil {
		if err := onBase(header); err != nil {
			return NIFContainerHeader{}, err
		}
	}
	if profile.hasInlineRecordTypes {

		if !source && uint64(header.RecordCount)*5 > uint64(cursor.remaining()) {
			return NIFContainerHeader{}, fmt.Errorf("nif inline record count %d cannot fit remaining %d bytes", header.RecordCount, cursor.remaining())
		}
		if uint64(cursor.offset) > uint64(^uint32(0)) {
			return NIFContainerHeader{}, errors.New("nif container header offset exceeds uint32")
		}
		header.PayloadOffset = uint32(cursor.offset)
		return header, nil
	}
	if uint64(header.RecordCount)*2 > uint64(cursor.remaining()) {
		return NIFContainerHeader{}, fmt.Errorf(
			"nif container record count %d cannot fit type-index table in remaining %d bytes",
			header.RecordCount,
			cursor.remaining(),
		)
	}

	if !profile.hasRecordTypeListing {
		return NIFContainerHeader{}, errors.New("NIF without a record type listing")
	}
	typeCount, err := cursor.u16()
	if err != nil {
		return NIFContainerHeader{}, fmt.Errorf("nif container record type count: %w", err)
	}
	if typeCount == 0 && header.RecordCount != 0 {
		return NIFContainerHeader{}, errors.New("nif container has records but no record types")
	}

	if int64(typeCount) > cursor.remaining()/5 {
		return NIFContainerHeader{}, io.ErrUnexpectedEOF
	}
	header.RecordTypeTable = make([]string, 0, int(typeCount))
	for index := 0; index < int(typeCount); index++ {
		recordType, err := cursor.sizedString()
		if err != nil {
			return NIFContainerHeader{}, fmt.Errorf("nif container record type %d: %w", index, err)
		}
		if recordType == "" {
			return NIFContainerHeader{}, fmt.Errorf("nif container record type %d is empty", index)
		}
		if strings.IndexByte(recordType, 0) >= 0 {
			return NIFContainerHeader{}, fmt.Errorf("nif container record type %d contains NUL", index)
		}
		header.RecordTypeTable = append(header.RecordTypeTable, recordType)
	}

	if uint64(header.RecordCount)*2 > uint64(cursor.remaining()) {
		return NIFContainerHeader{}, fmt.Errorf(
			"nif container type-index table needs %d bytes, only %d remain",
			uint64(header.RecordCount)*2,
			cursor.remaining(),
		)
	}
	header.RecordTypeIndices = make([]uint16, int(header.RecordCount))
	for index := range header.RecordTypeIndices {
		value, err := cursor.u16()
		if err != nil {
			return NIFContainerHeader{}, fmt.Errorf("nif container record type index %d: %w", index, err)
		}
		if int(value) >= len(header.RecordTypeTable) {
			return NIFContainerHeader{}, fmt.Errorf(
				"nif container record %d type index %d outside type table size %d",
				index,
				value,
				len(header.RecordTypeTable),
			)
		}
		header.RecordTypeIndices[index] = value
	}

	if profile.hasRecordSizes || profile.hasStringTable {
		return NIFContainerHeader{}, errors.New("internal error: admitted profile unexpectedly requires unsupported header tables")
	}

	if profile.hasGroups {
		groupCount, err := cursor.u32()
		if err != nil {
			return NIFContainerHeader{}, fmt.Errorf("nif container group count: %w", err)
		}
		if uint64(groupCount)*4 > uint64(cursor.remaining()) {
			return NIFContainerHeader{}, fmt.Errorf(
				"nif container groups need %d bytes, only %d remain",
				uint64(groupCount)*4,
				cursor.remaining(),
			)
		}
		header.Groups = make([]uint32, int(groupCount))
		for index := range header.Groups {
			header.Groups[index], err = cursor.u32()
			if err != nil {
				return NIFContainerHeader{}, fmt.Errorf("nif container group %d: %w", index, err)
			}
		}
	}

	if uint64(cursor.offset) > uint64(^uint32(0)) {
		return NIFContainerHeader{}, errors.New("nif container header offset exceeds uint32")
	}
	header.PayloadOffset = uint32(cursor.offset)
	return header, nil
}

func encodeNIFVersion(version string) (uint32, error) {
	parts := strings.Split(version, ".")
	if len(parts) != 4 {
		return 0, fmt.Errorf("expected four numeric components, got %q", version)
	}
	var encoded uint32
	for index, part := range parts {
		value, err := strconv.ParseUint(part, 10, 8)
		if err != nil {
			return 0, fmt.Errorf("component %d %q: %w", index, part, err)
		}
		encoded |= uint32(value) << uint(24-index*8)
	}
	return encoded, nil
}

type nifByteCursor struct {
	input         *bufio.Reader
	total, offset int64
}

func (c *nifByteCursor) remaining() int64 { return c.total - c.offset }
func (c *nifByteCursor) read(p []byte) error {
	if int64(len(p)) > c.remaining() {
		return io.ErrUnexpectedEOF
	}
	n, err := io.ReadFull(c.input, p)
	c.offset += int64(n)
	return err
}
func (c *nifByteCursor) u8() (uint8, error) {
	if c.remaining() < 1 {
		return 0, io.ErrUnexpectedEOF
	}
	b, err := c.input.ReadByte()
	if err == nil {
		c.offset++
	}
	return b, err
}
func (c *nifByteCursor) u16() (uint16, error) {
	var b [2]byte
	if err := c.read(b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b[:]), nil
}
func (c *nifByteCursor) u32() (uint32, error) {
	var b [4]byte
	if err := c.read(b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}
func (c *nifByteCursor) sizedString() (string, error) {
	size, err := c.u32()
	if err != nil {
		return "", err
	}
	if int64(size) > c.remaining() {
		return "", io.ErrUnexpectedEOF
	}
	b := make([]byte, int(size))
	if err = c.read(b); err != nil {
		return "", err
	}
	return string(b), nil
}
