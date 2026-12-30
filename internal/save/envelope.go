package save

import (
	"bytes"
	"compress/flate"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

type Header struct {
	Version, ChecksumWord  uint32
	RequiredMod, ModDigest []byte
	LockFields             [5][]byte
}

type Envelope struct {
	Header
	InitCore, World, Python, Interface []byte
	CompressedBytes                    int
	CompressedMD5                      [md5.Size]byte
	ChecksumFlag                       byte
	StoredRollup                       string
}

func (e *Envelope) ReleaseSections() {
	e.InitCore, e.World, e.Python, e.Interface = nil, nil, nil, nil
}

type cursor struct {
	rest []byte
	err  error
}

func (c *cursor) take(n uint32) []byte {
	if c.err != nil {
		return nil
	}
	if uint64(n) > uint64(len(c.rest)) {
		c.err = io.ErrUnexpectedEOF
		return nil
	}
	result := c.rest[:n:n]
	c.rest = c.rest[n:]
	return result
}
func (c *cursor) word() uint32 {
	b := c.take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}
func (c *cursor) field() []byte { return c.take(c.word()) }

func ReadHeader(snapshot []byte) (Header, error) {
	c := cursor{rest: snapshot}
	return c.header()
}

func ValidVersion(version uint32, mod bool) bool {
	return version > 0 && version <= math.MaxInt32 && (mod || version >= 300 && version < 400)
}

func (h Header) CheckSDKVersion(version int32) error {
	if version <= 0 || h.Version != uint32(version) && (!ValidVersion(h.Version, false) || !ValidVersion(uint32(version), false)) {
		return fmt.Errorf("save version %d does not match the mounted SDK SAVE_VERSION %d", h.Version, version)
	}
	return nil
}

func (c *cursor) header() (Header, error) {
	var h Header
	h.Version = c.word()
	if c.err != nil {
		return Header{}, c.err
	}
	h.RequiredMod = c.field()
	if !ValidVersion(h.Version, len(h.RequiredMod) > 0) {
		return Header{}, fmt.Errorf("unsupported BTS save version %d", h.Version)
	}
	h.ModDigest = c.field()
	h.ChecksumWord = c.word()
	for i := range h.LockFields {
		h.LockFields[i] = c.field()
	}
	return h, c.err
}

func ModName(required string) (string, error) {
	if required == "" {
		return "", nil
	}
	name := strings.ReplaceAll(required, "\\", "/")
	if parent, leaf, ok := strings.Cut(name, "/"); ok && strings.EqualFold(parent, "Mods") {
		name = leaf
	}
	name = strings.TrimRight(name, "/")
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/:\x00") {
		return "", fmt.Errorf("unrecognized saved mod path %q", required)
	}
	return name, nil
}

func Decode(snapshot []byte, maxWorld int64) (*Envelope, error) {
	if maxWorld <= 0 || maxWorld == math.MaxInt64 {
		return nil, errors.New("invalid inflated-world byte budget")
	}
	c := cursor{rest: snapshot}
	header, err := c.header()
	if err != nil {
		return nil, err
	}
	e := &Envelope{Header: header}
	e.InitCore = c.field()
	if c.err != nil {
		return nil, c.err
	}
	if len(e.InitCore) == 0 {
		return nil, errors.New("empty SDK InitCore")
	}
	if c.word() != 0 {
		return nil, errors.New("unsupported compressed-world bridge")
	}
	var compressed bytes.Buffer
	for n := c.word(); n != 0 && c.err == nil; n = c.word() {

		if n > 65536 {
			return nil, fmt.Errorf("invalid BTS compressed chunk size %d", n)
		}
		compressed.Write(c.take(n))
	}
	if c.err != nil {
		return nil, c.err
	}
	stream := compressed.Bytes()
	if len(stream) < 6 || !bytes.HasSuffix(stream, []byte{0, 0, 255, 255}) {
		return nil, errors.New("BTS world lacks its sync-flush boundary")
	}
	cmf, flg := stream[0], stream[1]
	if cmf&15 != 8 || cmf>>4 > 7 || (uint16(cmf)<<8|uint16(flg))%31 != 0 || flg&32 != 0 {
		return nil, errors.New("invalid BTS zlib header")
	}
	e.CompressedBytes = len(stream)
	e.CompressedMD5 = md5.Sum(stream)

	compressed.Write([]byte{1, 0, 0, 255, 255})
	input := bytes.NewReader(compressed.Bytes()[2:])
	decoder := flate.NewReader(input)
	world, err := io.ReadAll(io.LimitReader(decoder, maxWorld+1))
	closeErr := decoder.Close()
	if err = errors.Join(err, closeErr); err != nil {
		return nil, fmt.Errorf("inflate BTS world: %w", err)
	}
	if int64(len(world)) > maxWorld {
		return nil, errors.New("world exceeds decoding byte budget")
	}
	if input.Len() != 0 || len(world) == 0 {
		return nil, errors.New("incomplete or prematurely finalized BTS world")
	}
	e.World = world
	e.Python = c.field()
	if c.err != nil {
		return nil, c.err
	}

	const tail = 1 + 4 + 32
	if len(c.rest) < tail {
		return nil, io.ErrUnexpectedEOF
	}
	n := len(c.rest) - tail
	e.Interface = c.rest[:n:n]
	c.rest = c.rest[n:]
	e.ChecksumFlag = c.take(1)[0]
	rollup := c.field()
	if len(rollup) != 32 || len(c.rest) != 0 || c.err != nil {
		return nil, errors.New("invalid BTS checksum footer")
	}
	var raw [16]byte
	if _, err := hex.Decode(raw[:], rollup); err != nil {
		return nil, errors.New("invalid BTS rollup digest")
	}
	e.StoredRollup = hex.EncodeToString(raw[:])
	return e, nil
}

func (e *Envelope) Verify(sdkContribution []byte) error {
	sum, err := e.rollup(sdkContribution)
	if err != nil {
		return err
	}
	if sum != e.StoredRollup {
		return errors.New("BTS checksum mismatch against the SDK")
	}
	return nil
}

func (e *Envelope) rollup(sdkContribution []byte) (string, error) {
	if len(sdkContribution) == 0 || len(sdkContribution) > len(e.InitCore) {
		return "", errors.New("missing or invalid SDK checksum contribution")
	}
	hash := md5.New()
	word := func(v uint32) { var b [4]byte; binary.LittleEndian.PutUint32(b[:], v); hash.Write(b[:]) }
	field := func(b []byte) { word(uint32(len(b))); hash.Write(b) }
	word(e.ChecksumWord)
	word(e.Version)
	hash.Write([]byte{e.ChecksumFlag})
	for _, b := range e.LockFields {
		field(b)
	}
	hash.Write(sdkContribution)
	field([]byte(hex.EncodeToString(e.CompressedMD5[:])))
	initDigest := md5.Sum(e.InitCore)
	field([]byte(hex.EncodeToString(initDigest[:])))
	hash.Write([]byte{0x4d, 0xe6, 0x40, 0xbb})
	return hex.EncodeToString(hash.Sum(nil)), nil
}
