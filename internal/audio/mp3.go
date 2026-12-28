//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

package audio

/*
#include "decoder.h"
*/
import "C"
import (
	"errors"
	"io"
	"math"
	"runtime/cgo"
	"unsafe"
)

type mp3Reader struct {
	file           io.ReadSeekCloser
	err            error
	token          cgo.Handle
	decoder        unsafe.Pointer
	rate, channels uint32
}

func openMP3(file io.ReadSeekCloser) (*mp3Reader, error) {
	m := &mp3Reader{file: file}
	m.token = cgo.NewHandle(m)
	var rate, channels C.uint32_t
	m.decoder = C.x5_mp3_open(C.uintptr_t(m.token), &rate, &channels)
	m.rate, m.channels = uint32(rate), uint32(channels)
	if m.decoder == nil || m.err != nil || m.rate == 0 || m.channels == 0 || m.channels > 2 {
		err := errors.Join(errors.New("invalid MPEG Layer III source"), m.err)
		m.close()
		return nil, err
	}
	return m, nil
}
func (m *mp3Reader) close() {
	if m.decoder != nil {
		C.x5_mp3_close(m.decoder)
		m.decoder = nil
	}
	m.token.Delete()
	_ = m.file.Close()
}
func (m *mp3Reader) next(target []int16) ([]int16, bool, error) {
	frames := len(target) / int(m.channels)
	n := int(C.x5_mp3_read(m.decoder, C.size_t(frames), (*C.int16_t)(unsafe.Pointer(unsafe.SliceData(target)))))
	return target[:n*int(m.channels)], n < frames, m.err
}
func (m *mp3Reader) rewind() error {
	if C.x5_mp3_rewind(m.decoder) == 0 {
		return errors.New("cannot rewind MP3")
	}
	return m.err
}

//export x5_source_read
func x5_source_read(token C.uintptr_t, target unsafe.Pointer, size C.size_t) C.size_t {
	m := cgo.Handle(token).Value().(*mp3Reader)
	if m.err != nil {
		return 0
	}
	if uint64(size) > math.MaxInt {
		m.err = errors.New("unrepresentable MP3 read")
		return 0
	}
	n, e := io.ReadFull(m.file, unsafe.Slice((*byte)(target), int(size)))
	if e != nil && !errors.Is(e, io.EOF) && !errors.Is(e, io.ErrUnexpectedEOF) {
		m.err = e
	}
	return C.size_t(n)
}

//export x5_source_seek
func x5_source_seek(token C.uintptr_t, offset C.int64_t, whence C.int) C.int64_t {
	m := cgo.Handle(token).Value().(*mp3Reader)
	if m.err != nil {
		return -1
	}
	pos, e := m.file.Seek(int64(offset), int(whence))
	if e != nil {
		m.err = e
		return -1
	}
	return C.int64_t(pos)
}
