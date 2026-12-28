//go:build cgo && linux && amd64

package bc1

/*
#include <stdint.h>
void x5_encode_bc1(const uint32_t *,uint64_t *,int,int);
*/
import "C"

import (
	"errors"
	"image"
	"math"
	"unsafe"
)

func Encode(src *image.NRGBA) ([]byte, error) {
	if src == nil {
		return nil, errors.New("missing replay image")
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w < 4 || h < 4 || w%4 != 0 || h%4 != 0 || w > math.MaxInt32 || h > math.MaxInt32 || w > math.MaxInt/4/h {
		return nil, errors.New("replay image must contain complete addressable 4x4 BC1 blocks")
	}
	row := w * 4
	if src.Stride < row || len(src.Pix) < row || (h-1) > (len(src.Pix)-row)/src.Stride {
		return nil, errors.New("invalid replay image stride or byte span")
	}
	words := make([]uint32, w*h)
	input := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), w*h*4)
	for y := 0; y < h; y++ {
		pixels := src.Pix[y*src.Stride:][:row]
		for i := 3; i < row; i += 4 {
			if pixels[i] != 255 {
				return nil, errors.New("replay base contains a translucent pixel")
			}
		}
		copy(input[y*row:], pixels)
	}
	blocks := make([]uint64, w*h/16)
	C.x5_encode_bc1((*C.uint32_t)(unsafe.Pointer(&words[0])), (*C.uint64_t)(unsafe.Pointer(&blocks[0])), C.int(w), C.int(h))
	return unsafe.Slice((*byte)(unsafe.Pointer(&blocks[0])), len(blocks)*8), nil
}
