//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include <limits.h>
#include <stdlib.h>
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/silvestris"
)

type spatialPreview struct {
	program *C.x5_unit_program
	layout  uint8
}

func splitSpatialProgram(entry string) (string, sourceDisplayTargetProfile, uint8, error) {
	header, code, found := strings.Cut(entry, "\n")
	key, err := strconv.ParseUint(header, 10, 16)
	if !found || err != nil || key>>8 > uint64(sourceDisplayMIXTypedADD) || !strings.Contains(code, "shader_type spatial;") {
		return "", 0, 0, errors.New("invalid spatial history layout")
	}
	return code, sourceDisplayTargetProfile(key >> 8), uint8(key), nil
}

const spatialPreviewBatch = 16

func (w *Window) primeMappedPipelines(samples []spatialPreview) (int, error) {
	if len(samples) == 0 {
		return 0, nil
	}
	defer playwatch.Display.Enter(playwatch.Shaders).Leave()
	submitted := 0
	for batch := range slices.Chunk(samples, spatialPreviewBatch) {
		if err := w.PollInput(); err != nil {
			return submitted, err
		}
		n, err := w.primeMappedBatch(batch)
		if err != nil || n == 0 {
			return submitted, err
		}
		submitted += n
	}
	return submitted, nil
}

func (w *Window) primeMappedBatch(samples []spatialPreview) (int, error) {
	s := scene{w: w}
	port := s.add(s.sceneParent(), "SubViewport")
	if s.err != nil {
		return 0, s.err
	}
	if err := s.bindPipelineSamples(port, samples); err != nil {
		fmt.Fprintln(os.Stderr, "SilvestrisX2 pipeline warmup skipped:", err)
		return 0, errors.Join(w.destroySceneNode(port), w.guiFailure, w.drawFailure)
	}
	closed, err := w.Step()
	if closed {
		err = errors.Join(err, ErrClosed)
	}
	return len(samples), errors.Join(err, w.destroySceneNode(port))
}

func (s *scene) bindPipelineSamples(port nodeRef, samples []spatialPreview) error {
	var failure C.x5_win_error
	s.set(port, "set_use_own_world_3d", true)
	s.set(port, "set_transparent_background", true)
	s.set(port, "set_size", vec2{16, 16})
	s.set(port, "set_disable_input", true)
	s.set(port, "set_update_mode", 1)
	camera := s.add(port, "Camera3D")
	s.set(camera, "set_position", vec3{0, 0, 3})
	s.set(camera, "set_orthogonal", float64(4), float64(.1), float64(10))
	s.set(camera, "make_current")
	if s.err != nil {
		return s.err
	}
	if _, err := s.w.configureSourceDisplayTarget(port, sourceDisplayMIXTypedADD); err != nil {
		return err
	}
	for _, sample := range samples {
		class := "MeshInstance3D"
		if sample.layout&C.X5_LAYOUT_MULTI != 0 {
			class = "MultiMeshInstance3D"
		}
		node := s.add(port, class)
		s.set(node, "set_cast_shadows_setting", 0)
		if s.err != nil {
			return s.err
		}
		if C.x5_unit_program_preview(sample.program, unsafe.Pointer(node), unsafe.Pointer(port), C.uint8_t(sample.layout), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}
	return nil
}

func (w *Window) retainSpatialProgram(code string) (*C.x5_unit_program, error) {
	var failure C.x5_win_error
	text := C.CString(code)
	p := C.x5_unit_program_retain(w.native, text, spatialProgramKind(code), &failure)
	C.free(unsafe.Pointer(text))
	if p == nil {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	return p, nil
}

func (w *Window) withSpatialPrograms(path string, use func(*Window) error) error {
	identity, err := w.RendererIdentity()
	if err != nil {
		return err
	}
	if identity.Backend != RendererForwardPlus || identity.Driver != "vulkan" {
		return use(w)
	}

	var directory [C.PATH_MAX]C.char
	var failure C.x5_win_error
	if C.x5_window_user_data_dir(w.native, &directory[0], C.size_t(len(directory)), &failure) != 0 {
		work := newAssetReadAhead()
		defer work.close()
		go work.warmProjectShaders(C.GoString(&directory[0]))
	}
	if path == "" {
		return use(w)
	}
	skip := func(err error) error {
		fmt.Fprintln(os.Stderr, "SilvestrisX2 shader warmup skipped:", err)
		return use(w)
	}
	started := time.Now()
	history, err := silvestris.OpenPrograms(path, ProviderSHA+identity.Method+identity.Adapter)
	if err != nil {
		return skip(err)
	}
	defer history.Close()
	entries, err := history.Load()
	if err != nil {
		return skip(err)
	}
	programs := make(map[string]*C.x5_unit_program)
	var samples []spatialPreview
	for _, entry := range entries {
		code, profile, layout, err := splitSpatialProgram(entry)
		if err != nil {
			return skip(err)
		}
		p := programs[code]
		if p == nil {
			if strings.Contains(code, "global uniform vec4 x5_unit_clock;") {
				if err := w.ensureUnitPoseClock(); err != nil {
					return err
				}
			}
			p, err = w.retainSpatialProgram(code)
			if err != nil {
				return skip(err)
			}
			defer C.x5_unit_program_drop(p)
			programs[code] = p
			if len(programs)%spatialPreviewBatch == 0 {
				if err := w.PollInput(); err != nil {
					return err
				}
			}
		}

		if profile == sourceDisplayMIXTypedADD {
			samples = append(samples, spatialPreview{p, layout})
		}
	}
	submitted, err := w.primeMappedPipelines(samples)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		fmt.Fprintf(os.Stderr, "SilvestrisX2 prepared %d spatial programs and submitted %d map layouts in %v\n", len(programs), submitted, time.Since(started).Round(time.Millisecond))
	}
	C.x5_unit_program_record(w.native, silvestris.ProgramCount, silvestris.ProgramBytes)
	if err := use(w); err != nil {
		return err
	}
	var n C.size_t
	codes := C.x5_unit_program_history(w.native, &n)
	if err := history.Store(C.GoStringN(codes, C.int(n))); err != nil {
		fmt.Fprintln(os.Stderr, "SilvestrisX2 shader history not saved:", err)
	}
	return nil
}

type mapInteractionProgram struct {
	code string
	bind bool
}

func mapInteractionPrograms() ([]mapInteractionProgram, error) {
	var programs []mapInteractionProgram
	for _, area := range []bool{false, true} {
		code, _ := markMaterial(area, false)
		programs = append(programs, mapInteractionProgram{code: code})
	}
	programs = append(programs, mapInteractionProgram{code: cultureShader})
	raster, err := currentSymbolRaster(nil)
	if err != nil {
		return nil, err
	}

	var levels [3]int
	for i := 0; i <= len(levels); i++ {
		code, err := currentSymbolMipCode(raster, levels)
		if err != nil {
			return nil, err
		}
		programs = append(programs, mapInteractionProgram{code: code, bind: true})
		if i < len(levels) {
			levels[i] = 1
		}
	}
	return programs, nil
}

type WorldPrograms struct {
	w    *Window
	held []*C.x5_unit_program
}

func (p *WorldPrograms) Open(w *Window) error {
	if p.w != nil {
		return errors.New("loading program collector already open")
	}
	if !silvestris.GPU() {
		return nil
	}
	id, err := w.RendererIdentity()
	if err != nil || id.Backend != RendererCompatibility {
		return err
	}
	if C.x5_loading_shaders(w.native, 1) == 0 {
		return errors.New("window already collecting loading programs")
	}
	p.w = w
	if err := p.prepareMap(); err != nil {
		p.Close()
		return err
	}
	return nil
}

func (p *WorldPrograms) Close() {
	if p.w != nil {
		C.x5_loading_shaders(p.w.native, 0)
		p.releaseMap()
		p.w = nil
	}
}

func (p *WorldPrograms) releaseMap() {
	for _, program := range p.held {
		C.x5_unit_program_drop(program)
	}
	p.held = nil
}

const loadingColorMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5 | 1<<6 | 1<<23 | 1<<25

func (p *WorldPrograms) prepareMap() error {
	defer playwatch.Display.Enter(playwatch.Shaders).Leave()
	programs, err := mapInteractionPrograms()
	if err != nil {
		return p.skipMap(err)
	}
	for _, spec := range programs {
		program, err := p.w.retainSpatialProgram(spec.code)
		if err != nil {
			return p.skipMap(err)
		}
		p.held = append(p.held, program)
		for _, mask := range [...]uint64{currentUnitStageSpecialization, loadingColorMask} {
			if mask == currentUnitStageSpecialization && !spec.bind {
				continue
			}
			key := ProgramCompileKey{ProgramCompilerGLES3, currentUnitColorVariant, mask}
			status, err := p.w.observeSpatialVariant(program, key)
			if err != nil {
				return p.skipMap(err)
			}
			if status != ProgramLinked {
				return p.skipMap(fmt.Errorf("GLES map specialization returned %d", status))
			}
			if err := p.w.PollInput(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *WorldPrograms) skipMap(err error) error {

	fmt.Fprintln(os.Stderr, "SilvestrisX2 map warmup skipped:", err)
	p.releaseMap()
	return nil
}

func (p *WorldPrograms) next() (bool, error) {
	var found C.int
	var status C.int32_t
	var failure C.x5_win_error
	if C.x5_loading_shader_next(p.w.native, C.int32_t(currentUnitColorVariant), loadingColorMask, &found, &status, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	if found == 0 {
		return false, nil
	}
	result, err := programCompilationFromNative(ProgramCompilerGLES3, int32(status))
	if err != nil {
		return false, err
	}
	if result != ProgramLinked {
		return false, fmt.Errorf("GLES map specialization returned %d", result)
	}
	return true, nil
}

func (p *WorldPrograms) Prepare() error {
	if p.w == nil {
		return nil
	}
	if err := p.w.check(); err != nil {
		return err
	}
	if p.w.drawRunning || p.w.nativeIterating {
		return errors.New("cannot prepare map shaders inside native draw")
	}
	defer playwatch.Display.Enter(playwatch.Shaders).Leave()
	for {
		linked, err := p.next()
		if err != nil {
			fmt.Fprintln(os.Stderr, "SilvestrisX2 shader warmup skipped:", err)
			p.Close()
			return nil
		}
		if !linked {
			return nil
		}
		if err := p.w.PollInput(); err != nil {
			return err
		}
	}
}
