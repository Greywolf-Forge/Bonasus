package save

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"unicode/utf16"
	"unicode/utf8"
)

type Reader struct{ remaining []byte }

func NewReader(b []byte) *Reader { return &Reader{remaining: b} }
func (r *Reader) Left() int      { return len(r.remaining) }
func (r *Reader) Take(n uint64) ([]byte, error) {
	if n > uint64(len(r.remaining)) {
		return nil, io.ErrUnexpectedEOF
	}
	b := r.remaining[:n:n]
	r.remaining = r.remaining[n:]
	return b, nil
}
func (r *Reader) Word() (uint32, error) {
	b, e := r.Take(4)
	if e != nil {
		return 0, e
	}
	return binary.LittleEndian.Uint32(b), nil
}
func (r *Reader) StringBytes(wide bool) ([]byte, error) {
	n, e := r.Word()
	if e != nil {
		return nil, e
	}
	size := uint64(n)
	if wide {
		size *= 2
	}
	return r.Take(size)
}

func (r *Reader) Wide() ([]rune, uint32, error) {
	b, e := r.StringBytes(true)
	if e != nil {
		return nil, 0, e
	}
	units := uint32(len(b) / 2)
	text := make([]rune, 0, len(b)/2)
	for len(b) > 0 {
		v := rune(binary.LittleEndian.Uint16(b))
		b = b[2:]
		if utf16.IsSurrogate(v) {
			if v > 0xdbff || len(b) < 2 {
				return nil, 0, errors.New("invalid UTF-16 sequence in SDK stream")
			}
			next := rune(binary.LittleEndian.Uint16(b))
			b = b[2:]
			if next < 0xdc00 || next > 0xdfff {
				return nil, 0, errors.New("invalid UTF-16 sequence in SDK stream")
			}
			v = utf16.DecodeRune(v, next)
		}
		text = append(text, v)
	}
	return text, units, nil
}

func AppendWide(out []byte, s []rune) ([]byte, error) {
	var n uint64
	for _, v := range s {
		if !utf8.ValidRune(v) {
			return nil, errors.New("invalid wide code point from SDK")
		}
		n += uint64(utf16.RuneLen(v))
	}
	if n > math.MaxUint32 {
		return nil, errors.New("SDK wide field exceeds wire length")
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(n))
	for _, v := range s {
		if v <= 0xffff {
			out = binary.LittleEndian.AppendUint16(out, uint16(v))
			continue
		}
		h, l := utf16.EncodeRune(v)
		out = binary.LittleEndian.AppendUint16(out, uint16(h))
		out = binary.LittleEndian.AppendUint16(out, uint16(l))
	}
	return out, nil
}
