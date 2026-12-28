//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include "scene.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"math"
	"strings"
	"time"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
)

const (
	skinBatchWidth   = 4
	skinBatchMaxRows = 768
)

func (p *spatialPart) recordUnitBlend(alpha *nap.NIFAlphaPropertyRaw) {
	p.unitBlend = p.renderLayer == plotUnitLayer && p.skinSource == nil &&
		alpha != nil && alpha.Flags&1 != 0 && !deferredWorldAlpha(alpha, p.deferAlpha)
}

func (pass *currentUnitDrawPass) completePart(p *spatialPart, alpha *nap.NIFAlphaPropertyRaw) error {
	p.recordUnitBlend(alpha)
	return pass.captureSourcePart(p)
}

func skinSortSpan(frame presentation.UnitFrame) float32 {
	c := frame.Camera
	if c.Orthographic || !(c.Far > 0) || !(frame.PlotSize > 0) {
		return 0
	}
	x, y := max(math.Abs(c.Left), math.Abs(c.RightEdge)), max(math.Abs(c.Top), math.Abs(c.Bottom))
	span := float32((2 * c.Far / float64(frame.PlotSize)) * math.Sqrt(1+x*x+y*y))
	if !(span > 0) || math.IsInf(float64(span), 0) {
		return 0
	}
	return span
}

func (p *currentUnitProgram) batchable(sh *nap.RestShape) bool {
	if p == nil || !p.hasMaterialKey || !p.team || p.rawSkin == nil || p.sourceClipped ||
		!p.rawSkin.team || p.rawSkin.mech || p.rawSkin.fog ||
		p.rawSkin.rows <= 0 || p.rawSkin.rows > skinBatchMaxRows/skinBatchWidth ||
		sh == nil || sh.Material == nil || sh.Material.Alpha != 1 {
		return false
	}
	if p.rawSkin.gloss && (sh.Texturing == nil || len(sh.Texturing.Textures) <= 4 ||
		!sh.Texturing.Textures[3].Enabled || !sh.Texturing.Textures[4].Enabled) {
		return false
	}
	if z := sh.Raster.Depth; z != nil && (z.Flags&3 != 3 || z.TestFunction != 3) {
		return false
	}
	if a := sh.Alpha; a != nil && a.Flags&0x2001 == 1 {
		return false
	}
	key := p.materialKey
	return key.mode == "blend_mix" && (key.opaque || key.blend == "ALPHA=alpha;") &&
		strings.Contains(key.raster, "depth_draw_always") && !strings.Contains(key.raster, "depth_test_disabled")
}

type skinBatchKey struct {
	serial, generation uint64
	source             *residentUnitSkinPartition
	constants          unitMaterialUniforms
	transform          [12]uint32
	layer, class       int
	order              float32
}

type skinBatchRun struct {
	key   skinBatchKey
	first skinBatchOwner
	parts [skinBatchWidth]*spatialPart
	count int
}

type skinBatchOwner struct {
	member, index int
}

type skinBatch struct {
	key         skinBatchKey
	first       skinBatchOwner
	count       int
	capacity    int
	node        nodeRef
	panMaterial nodeRef
	mesh        *C.x5_unit_mesh
	touched     bool
	hidden      bool
	poseProgram bool
	stream      *skinStreamSlot
}

func (g *skinBatch) canPark(u *unitScene, first nodeRef, matched bool) bool {
	if !matched || first == nil || g.key.source == nil {
		return false
	}
	f := u.figures[figureKey{serial: g.key.serial, member: g.first.member}]
	if f == nil || f.current == nil || f.current.generation != g.key.generation ||
		f.current.hiddenSince == 0 || uint(g.first.index) >= uint(len(f.parts)) {
		return false
	}
	p := &f.parts[g.first.index]
	return !p.visible && p.node == first && p.skinSource == g.key.source && p.skinGroup == nil
}

type skinBatchScene struct {
	byFirst map[nodeRef]*skinBatch
	runs    []skinBatchRun
	index   map[skinBatchKey]int
}

func (s *skinBatchScene) append(key skinBatchKey, part *spatialPart, owner skinBatchOwner) {
	index, ok := s.index[key]
	if !ok || s.runs[index].count == skinBatchWidth {
		if s.index == nil {
			s.index = make(map[skinBatchKey]int)
		}
		index = len(s.runs)
		s.index[key] = index
		s.runs = append(s.runs, skinBatchRun{key: key, first: owner})
	}
	r := &s.runs[index]
	r.parts[r.count] = part
	r.count++
}

func (s *skinBatchScene) reset() {
	clear(s.runs)
	s.runs = s.runs[:0]
	clear(s.index)
}

func (s *skinBatchScene) close() {

	for _, g := range s.byFirst {
		g.release(nil)
	}
	*s = skinBatchScene{}
}

func (g *skinBatch) release(w *Window) {
	if g.mesh != nil {
		C.x5_unit_mesh_drop(g.mesh)
		g.mesh = nil
	}
	if g.node != nil && w != nil {
		w.retireDrawLeaf(g.node)
	}
	g.stream.release()
	g.stream = nil
	g.node, g.panMaterial = nil, nil
}

type unitOrderClasses map[int]bool

func (classes unitOrderClasses) observe(parts []spatialPart) {
	for i := range parts {
		p := &parts[i]
		if p.visible && p.unitBlend {
			classes[p.bodyClass] = true
		}
	}
}

func (classes unitOrderClasses) order(p *spatialPart, at int, span float32, batchable bool) (float32, bool) {
	if p.visible && p.renderLayer == plotUnitLayer && classes[p.bodyClass] {
		return float32(at) * span, batchable && span > 0
	}
	return 0, batchable
}

func (l *Land) collectSkinBatches(frame presentation.UnitFrame, ordered []currentUnitDrawPass) error {
	bank := &l.units.skinGroups
	s := scene{w: l.window}
	checked, enabled := !silvestris.GPU(), false
	span := skinSortSpan(frame)
	for i := range ordered {
		pass := &ordered[i]
		if pass.figure == nil || pass.target != nil || pass.flag != nil || pass.report.OrdinaryEffect || pass.report.Parent || pass.reached == 0 {
			continue
		}
		parts := pass.figure.parts[:pass.reached]
		classes := make(unitOrderClasses)
		classes.observe(parts)
		for j := range parts {
			p := &parts[j]
			if len(classes) == 0 && p.skinSource == nil && p.skinGroup == nil && p.unitOrder == 0 {
				continue
			}
			if !checked && p.skinSource != nil {
				actual, err := l.window.RendererIdentity()
				if err != nil {
					return err
				}
				enabled = actual.Backend == RendererForwardPlus && actual.Method == "forward_plus" && actual.Driver == "vulkan"
				checked = true
			}
			order, canOrder := classes.order(p, j, span, enabled && p.visible && p.skinSource != nil && !pass.quarantined && p.displayTarget.owner == nil)
			if order != p.unitOrder {
				s.set(p.node, "set_sorting_offset", float64(order))
				if s.err != nil {
					return s.err
				}
				p.unitOrder = order
			}
			if !canOrder || p.currentLight == nil ||
				!p.currentLight.initialized || !p.hasUnitPlacement() {
				p.drawScalar(&s)
				continue
			}
			constants := p.currentLight.unit
			if constants.material != p.material || constants.program != p.currentProgram || constants.opacity != 1 {
				p.drawScalar(&s)
				continue
			}
			constants.material = nil
			bank.append(skinBatchKey{serial: pass.report.Serial, generation: pass.figure.current.generation, source: p.skinSource,
				constants: constants, transform: p.placement.words, layer: p.renderLayer, class: p.bodyClass, order: order},
				p, skinBatchOwner{pass.report.Member, j})
		}
	}
	return s.err
}

func (job *currentUnitSubmission) submitSkinBatches(l *Land) error {
	bank := &l.units.skinGroups
	s := scene{w: l.window}
	first := job.nextBatch
	for job.nextBatch < len(bank.runs) {
		if !job.until.IsZero() && job.nextBatch != first && time.Now().After(job.until) {
			return nil
		}
		run := &bank.runs[job.nextBatch]
		if run.count == 1 {
			run.parts[0].drawScalar(&s)
		} else if err := bank.submit(&s, l.units.figureRoot, run, job.attempt); err != nil {
			return err
		}
		if s.err != nil {
			return s.err
		}
		job.nextBatch++
	}
	for first, g := range bank.byFirst {
		switch {
		case g.touched:
			g.touched = false
		case g.canPark(l.units, first, job.reused):
			if !g.hidden {
				s.set(g.node, "set_visible", false)
				if s.err != nil {
					return s.err
				}
				g.hidden = true
			}
			if job.attempt != nil {
				job.attempt.HiddenSkinBatches++
			}
		default:
			delete(bank.byFirst, first)
			g.release(l.window)
		}
	}
	bank.reset()
	job.batched = true
	return s.err
}

func (p *spatialPart) drawScalar(s *scene) {
	if p.skinGroup != nil && s.err == nil {
		var failure C.x5_win_error
		if C.x5_unit_mesh_restore_skin(p.mesh, unsafe.Pointer(p.node), p.skinStream.output(), &failure) == 0 {
			s.err = errors.New(C.GoString(&failure.text[0]))
			return
		}
		if p.visible {
			s.set(p.node, "set_visible", true)
		}
		if s.err == nil {
			p.skinSlot = 0
			p.skinGroup = nil
		}
	}
}

func (g *skinBatch) matches(run *skinBatchRun) bool {
	if g == nil || g.first != run.first || run.count < 2 || run.count > g.capacity {
		return false
	}

	if g.count != run.count && (!g.poseProgram || g.capacity != skinBatchWidth) {
		return false
	}
	key := g.key
	key.order = run.key.order
	return key == run.key
}

func (p *currentUnitRawSkinProgram) pageCapacity(count int) int {
	if p.rows > 0 && p.rows <= skinBatchMaxRows/2/skinBatchWidth {
		return skinBatchWidth
	}
	return count
}

type skinPageProgram struct {
	code       string
	capacity   int
	pose       bool
	streamRows int
}

func (p *currentUnitProgram) skinPage(w *Window, count int) (skinPageProgram, error) {
	for capacity := p.rawSkin.pageCapacity(count); ; capacity = count {
		key := shaderTextKey{stage: skinInstanceText, source: p.code, rows: p.rawSkin.rows, instances: capacity}
		code, ok := w.unitShaderCompiler().skinText(key, func() (string, bool) {
			return p.rawSkin.instancedShader(p.code, capacity)
		})
		if ok && p.needsDisplayPan() {
			code, ok = p.rawSkin.displayPanShader(code)
		}
		if !ok {
			return skinPageProgram{}, nil
		}
		if err := w.checkSpatialMaterialBudget(code); err != nil {
			if _, unsupported := err.(*nap.UnsupportedCurrent); !unsupported {
				return skinPageProgram{}, err
			}
			if capacity > count {
				continue
			}
			return skinPageProgram{}, nil
		}
		code, pose, err := p.motionProgram(code, capacity)
		if err != nil {
			return skinPageProgram{}, err
		}
		if capacity > count && !pose {
			continue
		}
		pg := skinPageProgram{code: code, capacity: capacity, pose: pose}
		if pose {
			rows := p.rawSkin.rows * capacity
			if stream, ok, e := w.skinStreamProgram(code, rows); e != nil {
				return skinPageProgram{}, e
			} else if ok {
				pg.code, pg.streamRows = stream, rows
			}
		}
		return pg, nil
	}
}

func (bank *skinBatchScene) submit(s *scene, root nodeRef, run *skinBatchRun, attempt *UnitDrawAttempt) error {
	first := run.parts[0].node
	g := bank.byFirst[first]
	prog := run.key.constants.program
	var meshes [skinBatchWidth]*C.x5_unit_mesh
	for i, p := range run.parts[:run.count] {
		meshes[i] = p.mesh
	}
	rebuild := !g.matches(run)
	var gloss C.int
	if prog.rawSkin.gloss {
		var retained *C.x5_unit_mesh
		if !rebuild {
			retained = g.mesh
		}
		if C.x5_skin_group_gloss_match(retained, &meshes[0], C.size_t(run.count)) == 0 {
			for _, p := range run.parts[:run.count] {
				p.drawScalar(s)
			}
			return s.err
		}
		gloss = 1
	}
	if rebuild {
		page, err := prog.skinPage(s.w, run.count)
		if err != nil {
			return err
		}
		if page.code == "" {
			for _, p := range run.parts[:run.count] {
				p.drawScalar(s)
			}
			return s.err
		}
		if g != nil {
			delete(bank.byFirst, first)
			g.release(s.w)
		}
		g = &skinBatch{key: run.key, first: run.first, count: run.count, capacity: page.capacity, poseProgram: page.pose}
		if err := g.create(s, root, run.parts[0], page); err != nil {
			g.release(s.w)
			return err
		}
		if bank.byFirst == nil {
			bank.byFirst = make(map[nodeRef]*skinBatch)
		}
		bank.byFirst[first] = g
		if attempt != nil {
			attempt.SkinBatchBuilds++
		}
	}
	if g.key.order != run.key.order {
		s.set(g.node, "set_sorting_offset", float64(run.key.order))
		if s.err != nil {
			return s.err
		}
		g.key.order = run.key.order
	}
	var failure C.x5_win_error
	if C.x5_skin_group_update(g.mesh, unsafe.Pointer(g.node), &meshes[0], C.size_t(run.count),
		C.size_t(prog.rawSkin.rows), gloss, g.stream.output(), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if g.count != run.count {
		g.count = run.count
		if attempt != nil {
			attempt.SkinBatchResizes++
		}
	}
	for i, p := range run.parts[:run.count] {
		p.skinSlot = i
		if p.skinGroup == nil {
			s.set(p.node, "set_visible", false)
		}
		p.skinGroup = g
	}

	if g.hidden {
		s.set(g.node, "set_visible", true)
		if s.err != nil {
			return s.err
		}
		g.hidden = false
		if attempt != nil {
			attempt.ReturningSkinBatches++
		}
	}
	g.touched = true
	if attempt != nil {
		attempt.SkinBatches++
		attempt.SkinInstances += run.count
		if prog.rawSkin.gloss {
			attempt.GlossInstances += run.count
		}
	}
	return s.err
}

func (g *skinBatch) create(s *scene, root nodeRef, first *spatialPart, page skinPageProgram) error {
	g.node = s.add(root, "MultiMeshInstance3D")
	s.set(g.node, "set_layer_mask", s.w.unitLayer(g.key.layer))
	if g.key.order != 0 {
		s.set(g.node, "set_sorting_offset", float64(g.key.order))
	}
	if s.err != nil {
		return s.err
	}
	text := C.CString(page.code)
	defer C.free(unsafe.Pointer(text))
	var failure C.x5_win_error
	matrix := g.key.transform
	g.mesh = C.x5_skin_group_create(first.mesh, unsafe.Pointer(g.node), text, C.size_t(g.count), C.size_t(page.capacity),
		(*C.float)(unsafe.Pointer(&matrix[0])), &failure)
	if g.mesh == nil {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if page.streamRows != 0 {
		var err error
		g.stream, err = s.w.bindSkinStream(g.mesh, page.streamRows)
		if err != nil {
			return err
		}
	}
	if g.key.constants.program.needsDisplayPan() {
		g.panMaterial = s.borrowedNode(g.node, "get_material_override")
	}
	return s.err
}
