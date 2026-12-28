//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "init_save.h"
#include <stdlib.h>
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
	"bonasusx5/internal/xmlhost"
)

type SaveInfo struct {
	MapScript                                  string
	Turn, Players, Victories, CustomMapOptions int
	Globals                                    Result
}

type initInput struct {
	reader       *save.Reader
	contribution []byte
	mapScript    string
	err          error
}

func (in *initInput) fail(err error) C.int {
	if in.err == nil {
		in.err = err
	}
	return 0
}

func admitInitAllocations(b []byte) error {
	r := save.NewReader(b)
	if _, err := r.Take(8); err != nil {
		return err
	}
	for i := 0; i < 4; i++ {
		if _, err := r.StringBytes(true); err != nil {
			return err
		}
	}
	if _, err := r.Take(1 + 7*4); err != nil {
		return err
	}
	options, err := r.Word()
	if err != nil {
		return err
	}
	if _, err := r.Word(); err != nil {
		return err
	}
	if int32(options) < 0 {
		return errors.New("negative custom map option count")
	}
	if _, err := r.Take(uint64(options) * 4); err != nil {
		return fmt.Errorf("custom map option extent: %w", err)
	}
	victories, err := r.Word()
	if err != nil {
		return err
	}
	if int32(victories) < 0 {
		return errors.New("negative victory count")
	}
	if _, err := r.Take(uint64(victories)); err != nil {
		return fmt.Errorf("victory extent: %w", err)
	}
	return nil
}

//export x5_save_bytes
func x5_save_bytes(owner C.uintptr_t, dest unsafe.Pointer, size C.size_t, booleans C.int) C.int {
	in := cgo.Handle(owner).Value().(*initInput)
	src, err := in.reader.Take(uint64(size))
	if err != nil {
		return in.fail(err)
	}
	if booleans != 0 {
		for _, v := range src {
			if v > 1 {
				return in.fail(errors.New("invalid boolean in SDK save stream"))
			}
		}
	}
	copy(unsafe.Slice((*byte)(dest), len(src)), src)
	return 1
}

//export x5_save_string
func x5_save_string(owner C.uintptr_t, wide C.int, data *unsafe.Pointer, count *C.size_t, units *C.uint32_t) C.int {
	in := cgo.Handle(owner).Value().(*initInput)
	var b []byte
	if wide != 0 {
		runes, n, err := in.reader.Wide()
		if err != nil {
			return in.fail(err)
		}
		text := sdkUnits(runes)
		*count = C.size_t(len(text))
		*units = C.uint32_t(n)
		if len(text) != 0 {
			b = unsafe.Slice((*byte)(unsafe.Pointer(&text[0])), sdkUnitBytes*len(text))
		}
	} else {
		var err error
		b, err = in.reader.StringBytes(false)
		if err != nil {
			return in.fail(err)
		}
		*count = C.size_t(len(b))
		*units = C.uint32_t(len(b))
	}
	*data = nil
	if len(b) > 0 {
		*data = C.CBytes(b)
	}
	return 1
}

//export x5_save_wide_field
func x5_save_wide_field(owner C.uintptr_t, data *C.x5_wide, count C.size_t) C.int {
	in := cgo.Handle(owner).Value().(*initInput)
	if uint64(count) > uint64(^uint(0)>>1) {
		return in.fail(errors.New("invalid SDK wide field span"))
	}
	text, err := sdkRunes(unsafe.Pointer(data), int(count))
	if err != nil {
		return in.fail(err)
	}
	bytes, err := save.AppendWide(in.contribution, text)
	if err != nil {
		return in.fail(err)
	}
	in.contribution = bytes
	return 1
}

//export x5_save_map_name
func x5_save_map_name(owner C.uintptr_t, data *C.x5_wide, count C.size_t) C.int {
	in := cgo.Handle(owner).Value().(*initInput)
	if uint64(count) > uint64(^uint(0)>>1) {
		return in.fail(errors.New("invalid SDK map name span"))
	}
	text, err := sdkRunes(unsafe.Pointer(data), int(count))
	if err != nil {
		return in.fail(err)
	}
	in.mapScript = string(text)
	return 1
}

func readInitOnProvider(p gamecore.Provider, input *initInput, info *SaveInfo) error {
	handle := cgo.NewHandle(input)
	defer handle.Delete()
	var out C.x5_init_summary
	var diag C.x5_failure
	ok := C.x5_read_saved_init_v1(p.Handle, p.Base, C.uintptr_t(handle), &out, &diag)
	if input.err != nil {
		return input.err
	}
	if ok == 0 {
		return errors.New(C.GoString(&diag.text[0]))
	}
	if input.reader.Left() != 0 {
		return errors.New("unexpected bytes after SDK CvInitCore::read")
	}
	info.Players, info.Turn = int(out.players), int(out.turn)
	info.Victories, info.CustomMapOptions = int(out.victories), int(out.custom_options)
	info.MapScript = input.mapScript
	return Check(p)
}

func readSavedInit(path string, raw []byte) (SaveInfo, []byte, error) {
	return readSavedInitWith(path, raw, gamecore.WithCoreDataProvider)
}

func readSavedInitWith(path string, raw []byte, open openGlobalsProvider) (info SaveInfo, fields []byte, err error) {
	if err := admitInitAllocations(raw); err != nil {
		return info, nil, fmt.Errorf("SDK InitCore allocation spans: %w", err)
	}
	input := &initInput{reader: save.NewReader(raw)}
	info.Globals, err = runGlobals(path, nil, open, func(p gamecore.Provider) error {
		return readInitOnProvider(p, input, &info)
	})
	if err != nil {
		clear(input.contribution)
		return info, nil, err
	}
	return info, input.contribution, nil
}

func VerifySave(path string, e *save.Envelope) (SaveInfo, error) {
	return verifiedSave(path, e, "", gamecore.WithCoreDataProvider)
}

func CopySave(path string, snapshot []byte, maxWorld int64, destination string) (*save.Envelope, SaveInfo, error) {
	if destination == "" {
		return nil, SaveInfo{}, errors.New("missing save destination")
	}
	e, err := save.Decode(snapshot, maxWorld)
	if err != nil {
		return nil, SaveInfo{}, err
	}
	info, err := verifiedSave(path, e, destination, gamecore.WithCoreDataProvider)
	if err != nil {
		return nil, info, err
	}
	return e, info, nil
}

func VerifyMountedSave(path string, catalog *assets.Catalog, e *save.Envelope, destination string) (SaveInfo, error) {
	if catalog == nil || e == nil {
		return SaveInfo{}, errors.New("missing mounted catalog or decoded save")
	}
	if err := checkSavedMod(e, catalog, xmlhost.CommonACP); err != nil {
		return SaveInfo{}, err
	}
	path, open, err := mountedProvider(catalog, path, true, false)
	if err != nil {
		return SaveInfo{}, err
	}
	return verifiedSave(path, e, destination, open)
}

func verifiedSave(path string, e *save.Envelope, destination string, open openGlobalsProvider) (SaveInfo, error) {
	if e == nil {
		return SaveInfo{}, errors.New("missing decoded save")
	}
	snapshot := *e
	snapshot.InitCore = bytes.Clone(e.InitCore)
	info, fields, err := readSavedInitWith(path, snapshot.InitCore, open)
	if err == nil {
		err = snapshot.Verify(fields)
	}
	if err == nil && destination != "" {
		err = save.Publish(destination, &snapshot, fields)
	}
	clear(fields)
	return info, err
}
