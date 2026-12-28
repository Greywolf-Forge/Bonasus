//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"bonasusx5/internal/nap"
)

const skinStreamUniforms = `uniform sampler2D x5_skin_stream:filter_nearest,repeat_disable;
uniform int x5_skin_index;
vec4 x5_skin_load(int col) {return texelFetch(x5_skin_stream,ivec2(col,x5_skin_index),0);}`

func skinStreamShader(code string, rows int) (string, bool) {
	if rows <= 0 || rows > skinBatchMaxRows/2 || strings.Contains(code, "x5_skin_") {
		return code, false
	}

	var edits [12]shaderEdit
	replace := func(index int, from, to string) bool {
		at := strings.Index(code, from)
		if at < 0 || strings.Contains(code[at+len(from):], from) {
			return false
		}
		edits[index] = shaderEdit{at: at, remove: len(from), text: to}
		return true
	}
	for i, name := range [...]string{"unit_bone_rows", "unit_previous_rows"} {
		declaration := fmt.Sprintf("uniform vec4 %s[%d];", name, rows)
		replacement := ""
		if i == 0 {
			replacement = skinStreamUniforms
		}
		if !replace(i, declaration, replacement) || strings.Count(code, name+"[") != 5 {
			return "", false
		}
		for j, lane := range [...]string{"x", "y", "z", "w"} {
			arg := "address." + lane + " + row"
			access := name + "[" + arg + "]"
			if !replace(2+i*4+j, access, fmt.Sprintf("x5_skin_load(%d + %s)", 1+i*rows, arg)) {
				return "", false
			}
		}
	}
	const id = "uniform vec3 unit_pose_id;"
	const gate = "x5_unit_clock.xyz != unit_pose_id"
	if !replace(10, id, "") || !replace(11, gate, "x5_unit_clock.xyz != x5_skin_load(0).xyz") {
		return "", false
	}
	return editShaderText(code, edits[:]...), true
}

func (w *Window) skinStreamProgram(code string, rows int) (string, bool, error) {
	key := shaderTextKey{stage: skinStreamText, source: code, rows: rows}
	extended, ok := w.unitShaderCompiler().skinText(key, func() (string, bool) {
		return skinStreamShader(code, rows)
	})
	if !ok {
		return code, false, nil
	}
	if err := w.checkSpatialMaterialBudget(extended); err != nil {
		if _, unsupported := err.(*nap.UnsupportedCurrent); unsupported {
			return code, false, nil
		}
		return "", false, err
	}
	return extended, true, nil
}

type skinStreamPage struct {
	rows, height, used int
	back               bool
	free               []int
	data               []uint32
	texture            *C.x5_texture
}

type skinStreamSlot struct {
	page  *skinStreamPage
	index int
}

func newSkinStreamPage(rows int) *skinStreamPage {
	width := 2*rows + 1
	height := min(128, 8192/width)
	return &skinStreamPage{rows: rows, height: height, data: make([]uint32, 1+width*height*4)}
}

func (pg *skinStreamPage) pixels() *C.uint8_t { return (*C.uint8_t)(unsafe.Pointer(&pg.data[1])) }

func (pg *skinStreamPage) reserve() *skinStreamSlot {
	if n := len(pg.free); n > 0 {
		index := pg.free[n-1]
		pg.free = pg.free[:n-1]
		s := &skinStreamSlot{pg, index}
		clear(s.words())
		pg.data[0] = 1
		return s
	}
	if pg.used >= pg.height {
		return nil
	}
	pg.used++
	return &skinStreamSlot{pg, pg.used - 1}
}

func (s *skinStreamSlot) release() {
	if s != nil && s.page != nil {
		s.page.free = append(s.page.free, s.index)
		s.page = nil
	}
}

func (s *skinStreamSlot) words() []uint32 {
	n := (s.page.rows*2 + 1) * 4
	start := 1 + n*s.index
	return s.page.data[start : start+n : start+n]
}

func (s *skinStreamSlot) output() C.x5_skin_output {
	if s == nil {
		return C.x5_skin_output{}
	}
	return C.x5_skin_output{words: (*C.uint32_t)(&s.words()[0]), rows: C.size_t(s.page.rows), dirty: (*C.uint32_t)(&s.page.data[0])}
}

func (w *Window) reserveSkinStream(rows int) *skinStreamSlot {
	var idle *skinStreamPage
	for _, pg := range w.skinPages {
		if pg.rows != rows {
			continue
		}
		if pg.back == w.backUnitLayer {
			if slot := pg.reserve(); slot != nil {
				return slot
			}
		} else if idle == nil && pg.used == len(pg.free) {
			idle = pg
		}
	}
	if idle != nil {
		idle.back = w.backUnitLayer
		return idle.reserve()
	}
	return nil
}

func (w *Window) bindSkinStream(mesh *C.x5_unit_mesh, rows int) (*skinStreamSlot, error) {
	if rows <= 0 || rows > skinBatchMaxRows/2 || !w.recordPosePages {
		return nil, errors.New("Skin stream outside its qualified WORLD palette scope")
	}
	slot := w.reserveSkinStream(rows)
	var failure C.x5_win_error
	if slot == nil {
		pg := newSkinStreamPage(rows)
		pg.back = w.backUnitLayer
		pg.texture = C.x5_texture_dds(w.native, pg.pixels(), C.size_t((len(pg.data)-1)*4), C.uint32_t(rows*2+1), C.uint32_t(pg.height), viewportImageRGBAF, 0, &failure)
		if pg.texture == nil {
			return nil, errors.New(C.GoString(&failure.text[0]))
		}
		w.skinPages = append(w.skinPages, pg)
		slot = pg.reserve()
	}
	if C.x5_skin_stream_bind(mesh, slot.page.texture, C.int(slot.index), C.size_t(rows), &failure) == 0 {
		slot.release()
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	return slot, nil
}

func (w *Window) closeSkinPages() {
	for _, pg := range w.skinPages {
		C.x5_texture_drop(pg.texture)
	}
	w.skinPages = nil
}

func (w *Window) flushPosePages(attempt *UnitDrawAttempt) error {
	err := w.flushRigidPages()
	for _, pg := range w.skinPages {
		if pg.data[0] == 0 {
			continue
		}
		var failure C.x5_win_error
		if C.x5_texture_update(w.native, pg.texture, pg.pixels(), C.size_t((len(pg.data)-1)*4), C.uint32_t(pg.rows*2+1), C.uint32_t(pg.height), viewportImageRGBAF, 0, &failure) == 0 {
			return errors.Join(err, errors.New(C.GoString(&failure.text[0])))
		}
		pg.data[0] = 0
		if attempt != nil {
			attempt.SkinStreamUploads++
			attempt.SkinStreamBytes += (len(pg.data) - 1) * 4
		}
	}
	return err
}
