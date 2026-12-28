//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

package audio

/*
#cgo CXXFLAGS: -std=c++20
#include "decoder.h"
#include <stdlib.h>
*/
import "C"
import (
	"errors"
	"math"
	"slices"
	"unsafe"
)

type pcm struct {
	samples        []int16
	rate, channels uint32
}

func decodeWAV(data []byte) (pcm, error) {
	if len(data) == 0 {
		return pcm{}, errors.New("empty encoded audio")
	}
	var out C.x5_pcm
	var reason [256]C.char
	if C.x5_audio_decode((*C.uchar)(unsafe.Pointer(unsafe.SliceData(data))), C.size_t(len(data)), &out, &reason[0], C.size_t(len(reason))) == 0 {
		return pcm{}, errors.New(C.GoString(&reason[0]))
	}
	defer C.x5_audio_release(out.owner)
	if out.words > math.MaxInt/2 {
		return pcm{}, errors.New("cannot represent decoded PCM")
	}
	return pcm{slices.Clone(unsafe.Slice((*int16)(unsafe.Pointer(out.data)), int(out.words))), uint32(out.rate), uint32(out.channels)}, nil
}
