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
	"math"
	"unsafe"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/window/fxprogram"
)

type currentFXDraw struct {
	report *UnitFigureReport
	currentFXProgram
	pool     *GeometryResidency
	camera   nap.CurrentShaderDrawCamera
	world    [16]float32
	values   fxscan.FXInputs
	textures []cachedTexture
	alpha    nap.NIFAlphaPropertyRaw
	depth    nap.NIFZBufferPropertyRaw
}

func (d *currentFXDraw) matrix(semantic string, e nap.CurrentGeometryTextureExecution) ([16]uint32, error) {
	var words [16]uint32
	if semantic == "TEXTRANSFORMBASE" || semantic == "TEXTRANSFORMDECAL" {
		var m nap.NIFMatrix3Raw
		var ok bool
		var err error
		if semantic == "TEXTRANSFORMBASE" {
			m, ok, err = e.GetNormalTextureMatrix(0)
		} else {
			m, ok, err = e.GetDecalTextureMatrix()
		}
		if err != nil {
			return words, err
		}
		if !ok {
			return currentEffectTextureMatrix4(nil), nil
		}
		return currentEffectTextureMatrix4(&m), nil
	}
	if pc24.ReadMXCSR()&0xffc0 != 0x1f80 {
		return words, &nap.UnsupportedCurrent{Operation: "effect requires SSE RN/masked/noDAZ/noFTZ"}
	}
	var result [16]float32
	switch semantic {
	case "WORLD":
		result = d.world
	case "WORLDINVERSE":
		return currentUnitGlossInverseViewWords(d.world), nil
	case "VIEWPROJECTION":
		state, err := d.pool.currentShaderCameraState()
		if err != nil {
			return words, err
		}
		return currentUnitViewProjection(d.camera, state)
	case "WORLDVIEW", "WORLDVIEWPROJECTION":
		view := currentUnitSourceViewValues(d.camera.Eye, d.camera.Basis)
		pc24.D3DXMatrixMultiplySSE(&result, &d.world, &view)
		if semantic == "WORLDVIEWPROJECTION" {
			state, err := d.pool.currentShaderCameraState()
			if err != nil {
				return words, err
			}
			if err = state.admitPerspective(); err != nil {
				return words, err
			}
			if !d.camera.PerspectiveKnown {
				return words, &nap.UnsupportedCurrent{Operation: "effect draw lacks a projection"}
			}
			proj, err := currentSourceCameraProjection(d.camera.Frustum, !d.camera.Perspective)
			if err != nil {
				return words, err
			}
			wv := result
			pc24.D3DXMatrixMultiplySSE(&result, &wv, &proj)
		}
	default:
		return words, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("unbound effect semantic %q", semantic)}
	}
	for i, v := range result {
		words[i] = math.Float32bits(v)
		if words[i]&0x7f800000 == 0x7f800000 {
			return words, &nap.UnsupportedCurrent{Operation: "nonfinite effect matrix " + semantic}
		}
	}
	return words, nil
}

func applyCurrentFXGlobal(t *nap.CurrentShaderTechnique, index int, typ fxscan.FXType) error {
	switch typ.Class {
	case 0:
		if typ.Type == 2 {
			return t.ApplyGlobalInteger(index)
		}
		return t.ApplyGlobalFloat(index)
	case 1:
		if typ.Elements > 0 {
			return t.ApplyGlobalVectorArray(index)
		}
		return t.ApplyGlobalVector(index)
	case 2:
		return t.ApplyGlobalMatrix(index)
	default:
		return &nap.UnsupportedCurrent{Operation: "unhandled GLOBAL effect descriptor"}
	}
}

func (d *currentFXDraw) setTexture(t *nap.CurrentShaderTechnique, sampler fxprogram.Sampler, shape *nap.RestShape) error {
	return d.pool.setShapeTexture(d.report, t, sampler.Parameter, shape, sampler.Slot, sampler.ShaderMap)
}

func (d *currentFXDraw) snapshot(t *nap.CurrentShaderTechnique, index int) error {
	snap, err := t.ParameterSnapshot(index)
	if err != nil {
		return err
	}
	d.values[snap.Name] = fxscan.FXInputValue{Type: snap.Type, Words: snap.Words}
	return nil
}

func (d *currentFXDraw) descriptors(shape *nap.RestShape, e nap.CurrentGeometryTextureExecution) error {
	sel, ok, err := e.Selection()
	if err != nil {
		return err
	}
	if !ok || sel != d.selection {
		return errors.New("effect lost its physical shader selection")
	}
	t := sel.Technique
	if err = d.pool.checkShaderTechniqueOwner(t); err != nil {
		return err
	}
	w := d.pool.w
	scene := scene{w: w}
	if err = w.writeCurrentFogPropertyOffWith(e.FogProperty, func(part *spatialPart, name string, value bool) error {
		part.currentParameter(&scene, name, value)
		return scene.err
	}); err != nil {
		return err
	}
	effect, _ := t.Compiled()
	d.values = make(fxscan.FXInputs, len(d.stages.Parameters))
parameters:
	for _, index := range d.stages.Parameters {
		for _, sampler := range d.stages.Samplers {
			if sampler.Parameter == index {
				if err = d.setTexture(t, sampler, shape); err != nil {
					return err
				}
				continue parameters
			}
		}
		par := effect.Parameters[index]
		typ := effect.Types[par.TypeID]
		switch typ.Semantic {
		case "GLOBAL":
			err = applyCurrentFXGlobal(t, index, typ)
		case "BONEMATRIX3", "SKINWORLDVIEWPROJ", "SKINWORLDVIEW":
			continue
		default:
			var words [16]uint32
			words, err = d.matrix(typ.Semantic, e)
			if err == nil {
				err = t.SetMatrix(index, words)
			}
		}
		if err != nil {
			return fmt.Errorf("effect parameter %s: %w", par.Name, err)
		}
		if err = d.snapshot(t, index); err != nil {
			return err
		}
	}
	d.depth, d.alpha, err = currentFXPassStates(d.stages.States, shape)
	if err != nil {
		return err
	}
	for _, sampler := range d.stages.Samplers {
		if err = w.requireCurrentSamplerSRGB(sampler.Register, 0); err != nil {
			return err
		}
		texture, err := d.pool.currentUnitMechTextureValue(t, sampler.Parameter)
		if err != nil {
			return err
		}
		texture, err = w.sampledTexture(texture)
		if err != nil {
			return err
		}
		d.textures = append(d.textures, texture)
	}
	if len(d.textures) == 0 {
		return &nap.UnsupportedCurrent{Operation: "effect needs an untextured mesh binding"}
	}
	return nil
}

func (d *currentFXDraw) program(source string, shape *nap.RestShape) (*currentUnitProgram, error) {
	raster, err := spatialBodyRasterValues(&d.depth, shape.Raster.Stencil, false)
	if err != nil {
		return nil, err
	}
	mode, blend, err := spatialBlend(&d.alpha)
	if err != nil {
		return nil, err
	}
	code, _ := worldMaterialOrderValues(d.shader(raster, mode, blend), &d.alpha, &d.depth, 22)
	for _, p := range d.pool.unitPrograms {
		if p.materialBase == nil && p.fx != nil && *p.fx == d.currentFXProgram && p.source == source && p.shader == shape.Shader && p.code == code {
			if err = p.check(); err != nil {
				return nil, err
			}
			p.texture = d.textures[0]
			return p, nil
		}
	}
	fx := d.currentFXProgram
	p := &currentUnitProgram{pool: d.pool, source: source, shader: shape.Shader, fx: &fx, code: code, texture: d.textures[0]}
	if err = p.retainNative(); err != nil {
		return nil, err
	}
	return p, nil
}

func (d *currentFXDraw) publish(part *spatialPart) error {
	if part.mesh == nil || part.currentProgram == nil || part.currentProgram.fx == nil || *part.currentProgram.fx != d.currentFXProgram {
		return errors.New("effect draw changed its mesh or program")
	}
	effect, _ := d.selection.Technique.Compiled()
	for i, bank := range []*fxprogram.Bank{&d.stages.Vertex, &d.stages.Pixel} {
		words, err := bank.Bind(effect, d.values)
		if err != nil {
			return err
		}
		if len(words) == 0 {
			continue
		}
		var failure C.x5_win_error
		if C.x5_unit_mesh_fx_rows(part.mesh, C.int(1-i), (*C.uint32_t)(unsafe.Pointer(unsafe.SliceData(words))), C.size_t(len(words)/4), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}
	s := scene{w: d.pool.w}
	function, threshold := currentUnitAlphaTestValues(&d.alpha)
	part.currentParameter(&s, "unit_alpha_func", function)
	part.currentParameter(&s, "unit_alpha_ref", threshold)
	if s.err != nil {
		return s.err
	}
	for i, sampler := range d.stages.Samplers {
		if err := s.w.bindMainSampler(part, fmt.Sprintf("fx_s%d", sampler.Register), d.textures[i]); err != nil {
			return err
		}
	}
	return s.w.showNamedPart(part)
}

func (c currentDrawContext) prepareCurrentFX(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, selection nap.CurrentShaderSelection, factory *currentUnitProgram) (*currentFXDraw, error) {
	if err := factory.check(); err != nil {
		return nil, err
	}
	if selection.Declaration == nil || selection.Technique != factory.factoryTechnique || factory.pool.w != c.window {
		return nil, errors.New("programmable draw lacks its declaration or factory")
	}
	if c.sourceClip != nil {
		return nil, &nap.UnsupportedCurrent{Operation: "effect requires a source clip plane"}
	}
	d := &currentFXDraw{report: &pass.report, currentFXProgram: currentFXProgram{selection: selection, stages: factory.fx.stages}, pool: factory.pool}
	for _, el := range selection.Declaration.Elements() {
		if (el.Usage == 6 || el.Usage == 7) && shape.CurrentGeometryData().NormalsOnly() {

			if !c.window.extendedNAP {
				return nil, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("geometry %d: effect %q requires a tangent basis, Data declares normals only", shape.Object, shape.Shader)}
			}
			d.nullBasis = true
			pass.report.Partial = append(pass.report.Partial, fmt.Sprintf("Bonasus extension: geometry %d, shader %q, normals only. Gamebryo 2.3 NULL tangent and binormal inputs", shape.Object, shape.Shader))
			break
		}
	}
	if c.privateCamera != nil {
		d.camera = *c.privateCamera
	} else {
		d.camera = pass.mapCamera.CurrentShaderDrawCamera()
	}
	world, err := pose.CurrentDrawWorld(shape.Object)
	if err != nil {
		return nil, err
	}
	d.world, err = currentFlagGlossWorld(world)
	if err != nil {
		return nil, err
	}
	err = tree.WithCurrentSourceDrawMaterial(item, func(m nap.CurrentSourceDrawMaterial) error {
		return m.WithGeometryTextureExecution(func(e nap.CurrentGeometryTextureExecution) error { return d.descriptors(shape, e) })
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (c currentDrawContext) appendRigidFX(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, selection nap.CurrentShaderSelection, factory *currentUnitProgram, class int32) error {
	d, err := c.prepareCurrentFX(pass, tree, pose, item, shape, selection, factory)
	if err != nil {
		return err
	}
	if c.privateCamera == nil {
		c.mapObject, c.unitParent = true, c.parent
	}
	row := treeNamedRow{tree: tree, pose: pose, object: item.Object}
	before := pass.reached
	err = c.window.appendCurrentRigidPart(pass, item, shape, func(_ *nap.RestShape, part *spatialPart) (cachedTexture, error) {
		p, err := d.program(item.Source, shape)
		if err != nil {
			return cachedTexture{}, err
		}
		defer func() { p.texture = cachedTexture{} }()
		if part.currentProgram != p {
			c.window.releaseCurrentPart(part)
			part.currentProgram = p
		}
		if err = c.bindNamedRow(row, c.unitParent, shape, part, p, class); err != nil {
			return cachedTexture{}, err
		}
		if err = d.publish(part); err != nil {
			return cachedTexture{}, err
		}
		return d.textures[0], nil
	})
	if err == nil && before < pass.reached {
		for _, texture := range d.textures[1:] {
			pass.report.Textures = append(pass.report.Textures, texture.info)
		}
	}
	return err
}

func (f *currentFXProgram) softwareAttributes(sh *nap.RestShape, part *spatialPart) error {
	n := len(part.points)
	basis := func(dst *[][3]float32, values []nap.NIFVec3) error {
		if f.nullBasis && values == nil && sh.CurrentGeometryData().NormalsOnly() {
			if len(*dst) != n {
				*dst = make([][3]float32, n)
			} else {
				clear(*dst)
			}
			return nil
		}
		if len(values) != n {
			return &nap.UnsupportedCurrent{Operation: "effect requires the complete authored tangent basis"}
		}
		if len(*dst) != n {
			*dst = make([][3]float32, n)
		}
		for i, v := range values {
			(*dst)[i] = [3]float32{v.X, v.Y, v.Z}
		}
		return nil
	}
	for _, e := range f.selection.Declaration.Elements() {
		if e.UsageIndex != 0 {
			return &nap.UnsupportedCurrent{Operation: "effect requires an additional software stream"}
		}
		switch e.Usage {
		case 0, 5:
		case 3:
			if n != len(part.normalSource) {
				if sh.Data.HasNormals || sh.Data.Normals != nil {
					return errors.New("effect lost its NORMAL0 stream")
				}
				part.normalSource = make([][3]float32, n)
			}
		case 6:
			if err := basis(&part.binormalSource, sh.Data.Bitangents); err != nil {
				return err
			}
		case 7:
			if err := basis(&part.tangentSource, sh.Data.Tangents); err != nil {
				return err
			}
		case 10:
			if len(part.colors) != n {
				part.colors = make([][4]byte, n)
			}
			if !sh.Data.HasVertexColors && sh.Data.VertexColors == nil {
				for i := range part.colors {
					part.colors[i] = [4]byte{255, 255, 255, 255}
				}
			} else {
				if len(sh.Data.VertexColors) != n {
					return errors.New("effect lost its COLOR0 stream")
				}
				for i, c := range sh.Data.VertexColors {
					part.colors[i] = packedCityColor(c)
				}
			}
		default:
			return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("effect requires software input %d", e.Usage)}
		}
	}
	return nil
}
