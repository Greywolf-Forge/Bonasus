package nap

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"math"
)

func DecodeColorTGA(raw []byte, byteBudget int64) (*image.NRGBA, error) {
	if len(raw) < 18 {
		return nil, io.ErrUnexpectedEOF
	}
	typ, depth, desc := raw[2], raw[16], raw[17]
	if raw[1] != 0 || binary.LittleEndian.Uint32(raw[3:7]) != 0 || typ != 2 && typ != 10 ||
		depth != 24 && depth != 32 || desc&0xc0 != 0 || desc&15 != 0 && (depth != 32 || desc&15 != 8) {
		return nil, errors.New("unsupported true-color TGA header")
	}
	w, h := int(binary.LittleEndian.Uint16(raw[12:])), int(binary.LittleEndian.Uint16(raw[14:]))
	size := int64(w) * int64(h) * 4
	if size == 0 || size > int64(math.MaxInt) || size > byteBudget {
		return nil, errors.New("TGA exceeds decoded image budget or has zero extent")
	}
	start := 18 + int(raw[0])
	end := len(raw)
	footer := end >= 26 && string(raw[end-18:]) == "TRUEVISION-XFILE.\x00"
	hasTables := false
	if footer {
		end -= 26
		if start > end {
			return nil, io.ErrUnexpectedEOF
		}
		for _, at := range []int{end, end + 4} {
			n := int64(binary.LittleEndian.Uint32(raw[at:]))
			if n == 0 {
				continue
			}
			if n < int64(start) || n > int64(len(raw)-26)-2 {
				return nil, errors.New("invalid TGA table offset")
			}
			hasTables = true
			end = min(end, int(n))
		}
	}
	if start > end {
		return nil, io.ErrUnexpectedEOF
	}
	pixels := w * h
	stride := int(depth) / 8
	data := raw[start:end]
	consume := func(write func(int, []byte)) (int64, error) {
		if typ == 2 {
			n := pixels * stride
			if n > len(data) {
				return 0, io.ErrUnexpectedEOF
			}
			if write != nil {
				for i := range pixels {
					write(i, data[i*stride:(i+1)*stride])
				}
			}
			return int64(n), nil
		}
		return consumeTGARLE(bytes.NewReader(data), pixels, stride, write)
	}
	used, e := consume(nil)
	if e != nil {
		return nil, e
	}
	if !hasTables && used != int64(len(data)) {
		return nil, errors.New("unexpected data after TGA pixels")
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	_, e = consume(func(i int, p []byte) {
		x, y := i%w, i/w
		if desc&0x10 != 0 {
			x = w - 1 - x
		}
		if desc&0x20 == 0 {
			y = h - 1 - y
		}
		dest := out.Pix[y*out.Stride+x*4:][:4]
		dest[0], dest[1], dest[2] = p[2], p[1], p[0]
		dest[3] = 255
		if stride == 4 {
			dest[3] = p[3]
		}
	})
	return out, e
}
