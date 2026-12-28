//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"

	"bonasusx5/internal/nap"
)

const rigidColumns, rigidRows = 7, 512

type rigidRow [rigidColumns * 4]float32
type rigidPage struct {
	data    []rigidRow
	texture *C.x5_texture
	free    []int
	used    int
	dirty   bool
}

type rigidPageSet struct {
	pages []*rigidPage
}

func (pg *rigidPage) pixels() *C.uint8_t {
	return (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(pg.data)))
}

func (pg *rigidPage) reserve() int {
	if n := len(pg.free); n != 0 {
		i := pg.free[n-1]
		pg.free = pg.free[:n-1]
		pg.data[i] = rigidRow{}
		pg.dirty = true
		return i
	}
	if pg.used == len(pg.data) {
		return -1
	}
	pg.used++
	return pg.used - 1
}

func (w *Window) reserveRigidRow(p *rigidPoseProgram) error {
	for _, pg := range w.rigidPages.pages {
		if i := pg.reserve(); i >= 0 {
			p.page, p.row = pg, i
			return nil
		}
	}
	pg := &rigidPage{data: make([]rigidRow, rigidRows)}
	var failure C.x5_win_error
	pg.texture = C.x5_texture_dds(w.native, pg.pixels(), rigidColumns*rigidRows*16, rigidColumns, rigidRows, viewportImageRGBAF, 0, &failure)
	if pg.texture == nil {
		return errors.New(C.GoString(&failure.text[0]))
	}
	w.rigidPages.pages = append(w.rigidPages.pages, pg)
	p.page, p.row = pg, pg.reserve()
	return nil
}

func (p *rigidPoseProgram) releaseRow() {
	if p != nil && p.page != nil {
		p.page.free = append(p.page.free, p.row)
		p.page = nil
	}
}

func (w *Window) flushRigidPages() error {
	for _, pg := range w.rigidPages.pages {
		if !pg.dirty {
			continue
		}
		var failure C.x5_win_error
		if C.x5_texture_update(w.native, pg.texture, pg.pixels(), rigidColumns*rigidRows*16, rigidColumns, rigidRows, viewportImageRGBAF, 0, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		pg.dirty = false
	}
	return nil
}

func (bank *rigidPageSet) close() {
	for _, pg := range bank.pages {
		C.x5_texture_drop(pg.texture)
	}
	bank.pages = nil
}

func (p *rigidPoseProgram) setPageNormals(rows [3][3]float32, normalize bool) {
	dst := &p.page.data[p.row]
	for i, xyz := range rows {
		copy(dst[16+i*4:], xyz[:])
	}
	dst[27] = 0
	if normalize {
		dst[27] = 1
	}
	p.page.dirty = true
}

func (p *rigidPoseProgram) setPagePose(id uint64, m [16]float32) {

	const mask = 1<<22 - 1
	m[3], m[7], m[11] = float32(id&mask), float32((id>>22)&mask), float32(id>>44)
	copy(p.page.data[p.row][:16], m[:])
	p.page.dirty = true
}

const rigidPageUniforms = `
uniform sampler2D x5_rigid_stream:filter_nearest,repeat_disable;
uniform int x5_rigid_index;
vec4 x5_rigid_row(int col){return texelFetch(x5_rigid_stream,ivec2(col,x5_rigid_index),0);}
`

var rigidPageLighting = strings.NewReplacer(
	currentNormalUniforms, rigidPageUniforms,
	"current_normal_x", "x5_rigid_row(4).xyz",
	"current_normal_y", "x5_rigid_row(5).xyz",
	"current_normal_z", "x5_rigid_row(6).xyz",
	"current_normalize", "(x5_rigid_row(6).w != 0.0)",
).Replace(currentVertexLighting)

func rigidPageShader(code string) (string, bool) {
	if strings.Count(code, rigidPoseDeclaration) != 1 || strings.Count(code, rigidPoseVertex) != 1 ||
		strings.Contains(code, "x5_rigid_") || strings.Contains(code, currentNormalUniforms) {
		return code, false
	}

	clock := "global uniform vec4 x5_unit_clock;\n"
	if strings.Count(code, rigidPoseLighting) == 1 {
		code = strings.Replace(code, rigidPoseLighting, rigidPageLighting, 1)
	} else if strings.Contains(code, "x5_normal_rows") {
		return code, false
	} else {
		clock += rigidPageUniforms
	}
	code = strings.Replace(code, rigidPoseDeclaration, clock, 1)
	const body = `
    if (x5_unit_clock.w < 1.0) {
        mat4 x5_previous_local = mat4(x5_rigid_row(0),x5_rigid_row(1),x5_rigid_row(2),x5_rigid_row(3));
        if (` + rigidPoseMix + "}\n"
	return strings.Replace(code, rigidPoseVertex, body, 1), true
}

func (w *Window) admitRigidPage(code string) (string, bool, error) {
	extended, ok := rigidPageShader(code)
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

func (w *Window) bindRigidPage(part *spatialPart, material nodeRef, code string) error {
	p := part.rigidPose
	if p == nil || p.page == nil || !strings.Contains(code, rigidPageUniforms) {
		return nil
	}
	if err := bindSpatialMaterialTextureLevel(part, material, "x5_rigid_stream", p.page.texture); err != nil {
		return err
	}
	s := scene{w: w}
	s.set(material, "set_shader_parameter", "x5_rigid_index", p.row)
	return s.err
}
