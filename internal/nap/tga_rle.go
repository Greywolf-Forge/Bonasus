// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
)

func consumeTGARLE(r io.Reader, pixels, stride int, write func(int, []byte)) (int64, error) {
	if pixels < 0 || (stride != 3 && stride != 4) {
		return 0, errors.New("invalid TGA RLE pixel extent")
	}
	var header [1]byte
	var packet [128 * 4]byte
	var used int64
	read := func(dst []byte) error {
		_, err := io.ReadFull(r, dst)
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	for i := 0; i < pixels; {
		if err := read(header[:]); err != nil {
			return 0, err
		}
		count := int(header[0]&127) + 1
		if count > pixels-i {
			return 0, errors.New("TGA RLE run exceeds image")
		}
		stored := count
		if header[0]&128 != 0 {
			stored = 1
		}
		n := stored * stride
		if err := read(packet[:n]); err != nil {
			return 0, err
		}
		if write != nil {
			for j := range count {
				at := 0
				if stored > 1 {
					at = j * stride
				}
				write(i+j, packet[at:at+stride])
			}
		}
		used += int64(1 + n)
		i += count
	}
	return used, nil
}
