//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
)

type currentNamedSkinBindContext struct {
	report                   *UnitFigureReport
	contact                  *unitGroundContact
	root                     nodeRef
	renderLayer, renderClass int
	light, mechLight         *nap.CurrentLightCapture
	primaryColor             nap.UnitPrimaryColor
	parameters               *nap.CurrentShaderParameterObservation
	globals                  *nap.CurrentShaderGlobalObservation
	recordPalette            func(nap.NIFSkinPartitionBlockRaw, lsystem.DefinitionTransform, nap.CurrentShaderPalette, []uint32)
	globalTeam               bool
	draw                     *currentDrawContext
}

func (l *Land) bindCurrentUnitSkinPartitionOperands(operands currentUnitNamedSkinOperands, pass *currentUnitDrawPass, view presentation.UnitCurrentView, pose *nap.Pose, shape *nap.RestShape, partitions *nap.CurrentSkinPartitionView, index int, part *spatialPart, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, plotSize float32, shift vec3) (int, error) {
	context := currentNamedSkinBindContext{
		report:  &pass.report,
		contact: pass.contact,
		root:    l.units.figureRoot, renderLayer: plotUnitLayer, renderClass: member.RenderClass,
		light: body.UnitLight, mechLight: body.MechLight, primaryColor: member.PrimaryColor,
		parameters: view.ShaderParameters, globals: view.ShaderGlobals,
	}
	if pass.target != nil {
		context.root, context.draw = pass.context.unitParent, &pass.context
	}
	if partitions != nil && pass.attempt != nil && pass.attempt.capturePalettes {
		context.recordPalette = func(block nap.NIFSkinPartitionBlockRaw, world lsystem.DefinitionTransform, profile nap.CurrentShaderPalette, words []uint32) {
			sample := UnitPaletteSample{
				Incarnation: body.Incarnation, Serial: body.Serial, Generation: body.Generation, Frame: body.Frame,
				MemberOrdinal: member.Ordinal, Path: member.Path, Time: member.Time, PoseTime: member.PoseTime,
				Source: view.Source, ViewRoot: view.View.Root, Shape: shape.Object, Partition: index,
				Shadow: view.Shadow, BoneMatrix: profile.BoneMatrix, BoneCount: block.NumBones, GeometryWorld: world,
				Vertices: block.NumVertices, Triangles: block.NumTriangles, Words: words, Bones: block.Bones,
			}
			pass.attempt.recordGeometry(UnitGeometrySample{
				Source: view.Source, ViewRoot: view.View.Root, Shape: shape.Object, Partition: index,
				Shadow: view.Shadow, Vertices: int(block.NumVertices), Triangles: int(block.NumTriangles),
				Path: member.Path, Time: member.Time, PoseTime: member.PoseTime, Palette: &sample,
			})

			if !view.Shadow && member.Ordinal == 0 && index == 0 {
				pass.attempt.recordPalette(sample, words, block.Bones)
			}
		}
	}
	return l.window.bindCurrentNamedVertices(l, operands, context, shape, partitions, index, part, plotSize, shift)
}

func (w *Window) bindCurrentNamedVertices(l *Land, operands currentUnitNamedSkinOperands, context currentNamedSkinBindContext, shape *nap.RestShape, partitions *nap.CurrentSkinPartitionView, index int, part *spatialPart, plotSize float32, shift vec3) (int, error) {
	part.skinSource = nil
	program := part.currentProgram
	if err := program.check(); err != nil {
		return 0, err
	}
	if program.pool.w != w {
		return 0, errors.New("raw partition program belongs to another Window")
	}
	if program.rawSkin == nil {
		return 0, errors.New("raw partition lost its actual selected Skin program")
	}
	if context.draw != nil {
		c := context.draw
		if c.privateModel != nil {
			if l != nil || c.window != w || c.parent != context.root || c.target.owner != w || c.space.kind != currentDrawSourceWorld ||
				c.waterPlot || c.sourceClip != nil || program.poseProgram || program.streamProgram || program.sourceClipped ||
				program.rawSkin.mech && (context.mechLight == nil || context.mechLight != c.privateModel.MechLight) ||
				context.light == nil || context.light != c.privateModel.UnitLight {
				return 0, errors.New("raw Skin changed its private target, light or program")
			}
		} else if l == nil || c.window != w || c.sourceClip == nil || c.parent != context.root ||
			c.target.owner != w || !c.target.domain || c.target.profile != sourceDisplayMIXTypedADD ||
			!program.sourceClipped || c.waterPlot && !program.rawSkin.mech && !program.rawSkin.ordinaryMapSkin() || !c.waterPlot && program.rawSkin.fog {
			return 0, errors.New("raw Skin changed its clipped SOURCE target/program")
		}
		if err := c.check(); err != nil {
			return 0, err
		}
		if part.mesh != nil {
			if part.displayTarget != c.target {
				return 0, errors.New("raw Skin changed its retained physical target")
			}
			if _, err := w.spatialPartBindTarget(part); err != nil {
				return 0, err
			}
		}
	} else if l == nil || program.sourceClipped {
		return 0, errors.New("clipped Skin program has no SOURCE target context")
	}

	if program.rawSkin.mech {
		if err := requireCurrentUnitMechSamplerSRGB(program.rawSkin.gloss, w.textures.requireCurrentSamplerSRGB); err != nil {
			return 0, err
		}
	} else if program.rawSkin.gloss {

		if err := w.textures.requireSkinGlossSamplers(); err != nil {
			return 0, err
		}
	}
	if err := program.pool.setCurrentUnitVertexProcessing(program.rawSkin.selection.SoftwareVertexProcessingRequested); err != nil {
		return 0, err
	}
	handle, err := operands.GeometrySkin()
	if err != nil {
		return 0, err
	}
	world, err := operands.DrawWorld()
	if err != nil {
		return 0, err
	}
	profile := program.rawSkin.selection.Palette
	var resource *residentUnitSkinPartition
	var native *C.x5_unit_mesh_data
	var block nap.NIFSkinPartitionBlockRaw
	var rows []uint32
	var triangles int
	started := w.assetStart()
	if partitions == nil {
		if handle != nil || shape.Bones != 0 || context.recordPalette != nil || program.poseProgram || !program.skinless {
			return 0, errors.New("rigid raw draw lost its NULL B8 or immediate program")
		}
		d := shape.CurrentGeometryData().Value()
		triangles = int(d.TriangleCount)
		if shared, ok := shape.CurrentGeometryData().Resident().(*residentGeometry); ok && shared.GeometryReady() {

			if shared.pool != program.pool {
				return 0, errors.New("rigid raw draw reached a vertex buffer of another renderer")
			}
			if part.mesh != nil && !shared.sameNativeData(part) {
				w.releaseCurrentPart(part)
				part.currentProgram = program
				part.renderLayer, part.bodyClass = context.renderLayer, context.renderClass
			}
			if part.mesh == nil {
				if err = program.pool.validateRigidRawDeclaration(shared, program.rawSkin.selection.Declaration); err != nil {
					return 0, err
				}
			}
			native = shared.native
		} else if part.mesh == nil {
			native, err = program.pool.prepareRigidRawMesh(d, program.rawSkin.selection.Declaration)
			w.unitDrawWork.Residency.record(started, 0, err != nil)
			if err != nil {
				return 0, err
			}

			defer C.x5_unit_mesh_data_drop(native)
		} else if !part.retainedProgramMesh {
			return 0, errors.New("rigid raw draw lost its selected material")
		}
	} else {

		palette, err := operands.PrepareSkinPalette(handle, program.pool, &nap.SkinPaletteRequest{World: &world, Format: profile.Rows, Transpose: true, BoneMatrix: profile.BoneMatrix})
		w.unitDrawWork.PalettePrepare.record(started, 0, err != nil)
		if err != nil {
			return 0, err
		}
		block, err = partitions.Block(index)
		if err != nil {
			return 0, err
		}
		if uint32(block.NumBones)*3 > uint32(program.rawSkin.rows) {
			return 0, &nap.UnsupportedCurrent{Operation: "semantic35 partition exceeds the selected program's authored register range"}
		}
		started = w.assetStart()
		rows, err = nap.SkinPaletteRows35Into(w.unitSkinRows, palette, block)
		w.unitSkinRows = rows
		w.unitDrawWork.PaletteGather.record(started, len(rows)*4, err != nil)
		if err != nil {
			return 0, err
		}
		started = w.assetStart()
		resource, err = program.pool.rawSkinPartition(*partitions, index, shape.CurrentGeometryData(), program.rawSkin.selection.Declaration)
		w.unitDrawWork.Residency.record(started, 0, err != nil)
		if err != nil {
			return 0, err
		}
		if err := program.pool.currentRawSkinDeclaration(resource, program.rawSkin.selection.Declaration); err != nil {
			return 0, err
		}
		native = resource.native
		triangles = int(block.NumTriangles)
	}
	part.renderLayer, part.bodyClass = context.renderLayer, context.renderClass
	if part.mesh == nil {
		if err := program.prepareRawBind(); err != nil {
			return 0, err
		}
		if err = w.bindSkinMesh(part, program, native, context, shape); err != nil {
			return 0, err
		}
	}
	if (native != nil && C.x5_unit_mesh_data_same(native, part.mesh) == 0) || !program.same(part) {
		return 0, errors.New("raw Unit draw replaced its actual Partition/Shader lease")
	}

	if err := program.check(); err != nil {
		return 0, err
	}
	w.untrackedLightWrite("named Skin material publication is outside the tracked CURRENT light bind")
	if program.rawSkin.mech {

		if err := w.publishCurrentUnitMechPrefix(operands, context.parameters, part, context.mechLight); err != nil {
			return 0, err
		}
	}

	upload := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(upload)

	staged := part.skinGroup != nil && context.draw == nil

	if program.rawSkin.fog {
		started = w.assetStart()
		err = bindCurrentUnitGlobalMatrix(currentUnitNamedGlobalMatrixReceiver{
			CurrentShaderTechnique: program.rawSkin.selection.Technique, operands: operands,
		},
			program.rawSkin.fogParameter, &program.rawSkin.fogTable, 64, 2,
			&w.unitSkinParameters.fx, func(words []uint32) error {
				nativeStarted := w.assetStart()
				ok := C.x5_unit_mesh_fow_rows(part.mesh, (*C.uint32_t)(unsafe.Pointer(unsafe.SliceData(words))), C.size_t(len(words)/4), &upload.failure)
				w.unitDrawWork.NativeSubmit.record(nativeStarted, len(words)*4, ok == 0)
				if ok == 0 {
					return errors.New(C.GoString(&upload.failure.text[0]))
				}
				return nil
			})
		w.unitDrawWork.EffectBindInclusive.record(started, 0, err != nil)
		if err != nil {
			return 0, err
		}
	}
	if program.rawSkin.gloss && !program.rawSkin.mech {

		matrix, inverseErr := operands.GlossInverseView()
		if inverseErr != nil {
			return 0, inverseErr
		}
		started = w.assetStart()
		err = bindCurrentUnitInverseViewMatrix(program.rawSkin.selection.Technique,
			program.rawSkin.invViewParameter, matrix, &program.rawSkin.invViewTable,
			&w.unitSkinParameters.fx, func(words []uint32) error {
				nativeStarted := w.assetStart()
				data := (*C.uint32_t)(unsafe.Pointer(unsafe.SliceData(words)))
				var ok C.int
				if staged {
					ok = C.x5_unit_mesh_stage_invview(part.mesh, data, C.size_t(len(words)/4), &upload.failure)
				} else {
					ok = C.x5_unit_mesh_invview_rows(part.mesh, data, C.size_t(len(words)/4), &upload.failure)
				}
				w.unitDrawWork.NativeSubmit.record(nativeStarted, len(words)*4, ok == 0)
				if ok == 0 {
					return errors.New(C.GoString(&upload.failure.text[0]))
				}
				return nil
			})
		w.unitDrawWork.EffectBindInclusive.record(started, 0, err != nil)
		if err != nil {
			return 0, err
		}
	}
	started = w.assetStart()
	uploadRows := func(words []uint32) error {
		nativeStarted := w.assetStart()
		data := (*C.uint32_t)(unsafe.Pointer(unsafe.SliceData(words)))
		var ok C.int
		if staged {
			ok = C.x5_unit_mesh_stage_skin_rows(part.mesh, data, C.size_t(len(words)/4), &upload.failure)
		} else {
			ok = C.x5_unit_mesh_skin_rows(part.mesh, data, C.size_t(len(words)/4), part.skinStream.output(), &upload.failure)
		}
		w.unitDrawWork.NativeSubmit.record(nativeStarted, len(words)*4, ok == 0)
		if ok == 0 {
			return errors.New(C.GoString(&upload.failure.text[0]))
		}
		if context.recordPalette != nil {
			context.recordPalette(block, world, profile, words)
		}
		return nil
	}
	raw := program.rawSkin
	if partitions == nil {
		err = uploadCurrentUnitSkinParameters(raw.selection.Technique, raw.paletteParameter, &raw.paletteTable, raw.rows, &w.unitSkinParameters, uploadRows)
	} else {
		err = bindCurrentUnitSkinParameters(raw.selection.Technique, raw.paletteParameter, &raw.paletteTable, raw.rows, rows, uint32(block.NumBones), &w.unitSkinParameters, uploadRows)
	}
	w.unitDrawWork.EffectBindInclusive.record(started, 0, err != nil)
	if err != nil {
		return 0, err
	}
	if context.contact != nil {
		if program.rawSkin.mech || context.draw != nil || resource == nil {
			context.contact.invalid = true
		} else {
			context.contact.observe(resource.contact, rows)
		}
	}

	identity := [12]float64{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}
	if context.draw != nil {
		err = context.draw.publishTransform(part, identity)
	} else {
		err = l.publishCurrentUnitTransformInView(part, identity, plotSize, shift)
	}
	if err != nil {
		return 0, err
	}
	bound, err := operands.Bound()
	if err != nil {
		return 0, err
	}
	if err = publishSkinBounds(part, bound, staged, upload); err != nil {
		return 0, err
	}
	if program.rawSkin.mech {
		if err := w.publishCurrentUnitMechSuffix(context.report, operands, context.globals, shape, part); err != nil {
			return 0, err
		}
	} else {
		primary, known := context.primaryColor.RGBA()
		if context.draw != nil && context.draw.privateModel != nil {
			primary, known = context.draw.privateModel.Primary, true
		} else if context.globalTeam {
			if primary, err = ordinaryTeamColor(program.rawSkin.selection.Technique); err != nil {
				return 0, err
			}
			known = true
		}
		if err := w.publishCurrentUnitMaterial(part, shape, context.light, primary, known); err != nil {
			return 0, err
		}
	}
	if program.rawSkin.fog {

		var world *terrain.Surface
		if l != nil {
			world = l.source
		}
		texture, err := w.currentUnitFogTexture(program.pool, shape, 1, world)
		if err != nil {
			return 0, err
		}
		if texture, err = w.sampledTexture(texture); err != nil {
			return 0, err
		}
		if err := w.textures.requireCurrentSamplerSRGB(1, 0); err != nil {
			return 0, err
		}
		if err := w.bindMainSampler(part, "unit_fow", texture); err != nil {
			return 0, err
		}
	}
	s := scene{w: w}
	if program.rawSkin.gloss && !program.rawSkin.mech {

		active := true

		for _, input := range skinGlossMaps {
			if shape != nil && shape.Texturing != nil && input.slot < len(shape.Texturing.Textures) && !shape.Texturing.Textures[input.slot].Enabled {
				active = false
				continue
			}
			texture, err := program.pool.currentUnitTexture(shape, input.slot)
			if err != nil {
				return 0, err
			}
			if texture, err = w.sampledTexture(texture); err != nil {
				return 0, err
			}
			if err := w.bindMainSampler(part, input.uniform, texture); err != nil {
				return 0, err
			}
		}
		u := &part.currentLight.unit
		if !silvestris.X2() || !u.glossKnown || u.glossActive != active {
			s.set(part.material, "set_shader_parameter", "unit_gloss_active", active)
			u.glossKnown, u.glossActive = s.err == nil, active
		}
	}
	if context.draw != nil && context.draw.sourceClip != nil {
		context.draw.sourceClip.publish(&s, part)
	}
	if !part.visible {
		s.set(part.node, "set_visible", true)
		part.visible = s.err == nil
	}
	if s.err == nil && context.draw == nil && l.units != nil && context.root == l.units.figureRoot && silvestris.GPU() {
		if resource != nil && program.batchable(shape) {
			part.skinSource = resource
		}
	}
	return triangles, s.err
}

func (w *Window) bindMainSampler(part *spatialPart, uniform string, texture cachedTexture) error {
	if !silvestris.X2() {
		return bindSpatialTexture(part, uniform, texture)
	}
	if err := texture.checkUpload(); err != nil {
		return err
	}
	b := w.borrowSceneCall(uniform, 0)
	defer w.releaseSceneCall(b)
	name := (*C.char)(unsafe.Pointer(&b.method[0]))
	if C.x5_mesh_texture_chain(part.mesh, unsafe.Pointer(part.material), name, texture.ref, unsafe.SliceData(texture.levels), C.size_t(len(texture.levels)), &b.failure) == 0 {
		return errors.New(C.GoString(&b.failure.text[0]))
	}
	return nil
}

func (w *Window) bindMainSamplers(part *spatialPart, names []string, textures []cachedTexture) error {
	if len(names) != len(textures) {
		return errors.New("sampler names and physical textures disagree")
	}
	if len(names) < 2 || !silvestris.X2() {
		for i, name := range names {
			if err := w.bindMainSampler(part, name, textures[i]); err != nil {
				return err
			}
		}
		return nil
	}
	b := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(b)
	b.method = b.method[:0]
	for i, name := range names {
		t := &textures[i]
		b.method = append(append(b.method, name...), 0)
		b.textureLevels = append(append(b.textureLevels, t.ref), t.levels...)
		b.textureSpans = append(b.textureSpans, C.x5_texture_span{bytes: C.size_t(len(name) + 1), count: C.size_t(len(t.levels) + 1)})
	}
	if C.x5_mesh_texture_chains(part.mesh, unsafe.Pointer(part.material), (*C.char)(unsafe.Pointer(&b.method[0])), C.size_t(len(b.method)),
		&b.textureLevels[0], C.size_t(len(b.textureLevels)), &b.textureSpans[0], C.size_t(len(b.textureSpans)), &b.failure) == 0 {
		return errors.New(C.GoString(&b.failure.text[0]))
	}
	return nil
}

func (w *Window) bindSkinMesh(part *spatialPart, program *currentUnitProgram, native *C.x5_unit_mesh_data, context currentNamedSkinBindContext, shape *nap.RestShape) error {
	if err := program.texture.checkUpload(); err != nil {
		return err
	}
	var err error
	s := scene{w: w}
	part.node = s.add(context.root, "MeshInstance3D")
	s.set(part.node, "set_layer_mask", s.w.unitLayer(part.renderLayer))

	s.set(part.node, "set_visible", false)
	if s.err != nil {
		return s.err
	}
	var target nodeRef
	if context.draw != nil {
		target, err = w.prepareSpatialPartTarget(part, context.draw.target)
		if err != nil {
			return err
		}
	}
	var material unsafe.Pointer
	var failure C.x5_win_error
	w.untrackedLightWrite("named Skin material publication is outside the tracked CURRENT light bind")
	part.mesh = C.x5_unit_mesh_data_bind_program(native, unsafe.Pointer(part.node), unsafe.Pointer(target), program.texture.ref, program.native, &material, &failure)
	if part.mesh == nil {
		return errors.New(C.GoString(&failure.text[0]))
	}
	part.retainedProgramMesh = true
	part.material = nodeRef(material)
	if program.streamProgram {
		part.skinStream, err = w.bindSkinStream(part.mesh, program.rawSkin.rows)
		if err != nil {
			return err
		}
	}
	s.set(part.material, "set_render_priority", worldBodyPriorityMode(shape, part.bodyClass, part.deferAlpha))
	if s.err != nil {
		return s.err
	}
	for i, mip := range program.texture.levels {
		if C.x5_unit_mesh_mip(part.mesh, mip, C.int(i+1), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}

	return nil
}

func skinDrawBox(box []float32, bound lsystem.SceneBound) error {
	if !(bound.Radius >= 0) {
		return &nap.UnsupportedCurrent{Operation: "raw Unit draw has an invalid source WorldBound radius"}
	}
	center := [3]float32{bound.Center[0], bound.Center[2], -bound.Center[1]}
	for axis := range 3 {
		box[axis], box[axis+3] = center[axis]-bound.Radius, 2*bound.Radius
		if bound.Radius == 0 && !math.IsInf(float64(center[axis]), 0) {

			x := center[axis]
			tiny := math.Float32frombits(1 << 23)
			lo, hi := math.Nextafter32(x, -math.MaxFloat32), math.Nextafter32(x, math.MaxFloat32)
			if -tiny <= x && x <= tiny {
				lo, hi = -tiny, tiny
			}
			box[axis], box[axis+3] = lo, hi-lo
		}
		if math.IsNaN(float64(box[axis])) || math.IsInf(float64(box[axis]), 0) || math.IsNaN(float64(box[axis+3])) || math.IsInf(float64(box[axis+3]), 0) {
			return errors.New("nonfinite source Unit draw bound")
		}
	}
	return nil
}

func publishSkinBounds(part *spatialPart, bound lsystem.SceneBound, staged bool, upload *sceneCallBuffer) error {
	box := upload.matrix[:6]
	if err := skinDrawBox(box, bound); err != nil {
		return err
	}
	var bounded C.int
	bounds := (*C.float)(unsafe.Pointer(&box[0]))
	if staged {
		bounded = C.x5_unit_mesh_stage_bounds(part.mesh, unsafe.Pointer(part.node), bounds, &upload.failure)
	} else {
		bounded = C.x5_unit_mesh_source_bounds(part.mesh, unsafe.Pointer(part.node), bounds, &upload.failure)
	}
	if bounded == 0 {
		return errors.New(C.GoString(&upload.failure.text[0]))
	}

	return nil
}
