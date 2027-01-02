//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
)

type unitProgramInput struct {
	Source  string
	Shape   nap.RestShape
	Program *currentUnitProgram
}

type currentUnitMaterialKey struct {
	raster, mode, blend string
	rows, mipLevels     int
	team, raw, opaque   bool
}

type currentUnitProgram struct {
	fx                   *currentFXProgram
	flag                 *currentFlagProgram
	symbol               *currentSymbolProgram
	mechFixed            *currentMechNonShaderProgram
	rawSkin              *currentUnitRawSkinProgram
	factoryTechnique     *nap.CurrentShaderTechnique
	pool                 *GeometryResidency
	native               *C.x5_unit_program
	ready                atomic.Bool
	code, source, shader string
	team                 bool
	texture              cachedTexture
	materialKey          currentUnitMaterialKey
	hasMaterialKey       bool
	poseProgram          bool
	streamProgram        bool
	panProgram           bool
	immediatePose        bool
	materialBase         *currentUnitProgram
	sourceClipped        bool
	skinless             bool
	auxiliaryMipLevels   [3]int
}

func (p *currentUnitProgram) GeometryProgramReady() bool { return p != nil && p.ready.Load() }
func (p *currentUnitProgram) check() error {
	if p == nil || !p.GeometryProgramReady() {
		return errors.New("retired Unit geometry program")
	}
	if err := p.pool.check(); err != nil {
		return err
	}
	if p.native == nil {
		return errors.New("Unit geometry program lost its native Shader lease")
	}
	return nil
}

func (p *currentUnitProgram) AllPassesHaveVertexShader() (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	if p.fx != nil {
		return p.fx.selection.AllPassesHaveVertexShader()
	}
	if p.rawSkin != nil {
		return p.rawSkin.selection.AllPassesHaveVertexShader()
	}
	if p.flag != nil {
		return p.flag.selection.AllPassesHaveVertexShader()
	}
	if p.symbol != nil {
		return p.symbol.selection.AllPassesHaveVertexShader()
	}
	if p.mechFixed != nil {
		return p.mechFixed.selection.AllPassesHaveVertexShader()
	}
	return false, &nap.UnsupportedCurrent{Operation: "Unit candidate has no qualified source all-pass vertex-program observation (+54)"}
}
func (p *currentUnitProgram) SoftwareVertexProcessingRequested() (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	if p.fx != nil {
		return p.fx.selection.SoftwareVertexProcessingRequested, nil
	}
	if p.rawSkin != nil && p.rawSkin.selection.Declaration != nil {
		return p.rawSkin.selection.Declaration.SoftwareVertexProcessingRequested()
	}
	if p.flag != nil && p.flag.selection.Declaration != nil {
		return p.flag.selection.Declaration.SoftwareVertexProcessingRequested()
	}
	if p.symbol != nil {
		return p.symbol.selection.SoftwareVertexProcessingRequested, nil
	}
	if p.mechFixed != nil {
		return p.mechFixed.selection.SoftwareVertexProcessingRequested, nil
	}
	return false, &nap.UnsupportedCurrent{Operation: "Unit candidate has no qualified source vertex declaration +58 receiver"}
}
func (p *currentUnitProgram) VertexDeclaration() (nap.SkinVertexDeclarationReceiver, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if p.fx != nil {
		return p.fx.selection.VertexDeclaration()
	}
	if p.rawSkin != nil {
		return p.rawSkin.selection.VertexDeclaration()
	}
	if p.flag != nil {
		return p.flag.selection.VertexDeclaration()
	}
	if p.symbol != nil {
		return p.symbol.selection.VertexDeclaration()
	}
	if p.mechFixed != nil {
		return p.mechFixed.selection.VertexDeclaration()
	}
	return nil, &nap.UnsupportedCurrent{Operation: "Unit candidate cannot replace the actual selected source +3C vertex declaration"}
}
func (p *currentUnitProgram) same(part *spatialPart) bool {
	return p.GeometryProgramReady() && p.native != nil && part.mesh != nil && C.x5_unit_program_same(p.native, part.mesh) != 0
}
func (p *currentUnitProgram) close() {
	p.ready.Store(false)
	if p.native != nil {
		C.x5_unit_program_drop(p.native)
		p.native = nil
	}
}

func (p *GeometryResidency) selectUnitCPUProgram(input unitProgramInput) (*currentUnitProgram, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if input.Program != nil {
		selected := input.Program
		if selected.pool != p {
			return nil, errors.New("Geometry program belongs to another renderer owner")
		}
		if err := selected.check(); err != nil {
			return nil, err
		}
		if err := selected.validate(input.Source, &input.Shape); err != nil {
			return selected, err
		}
		return selected, nil
	}
	sh := &input.Shape
	if sh.Shader != "TCiv4Skinning" && sh.Shader != "TCiv4SkinningNoTeamColor" {
		return nil, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Unit CPU Geometry requires a qualified material receiver for %q", sh.Shader)}
	}
	if p.w.textures.catalog == nil {
		return nil, errors.New("Unit material selection has no current asset catalog")
	}
	hash, err := p.w.textures.catalog.EffectLibrarySHA()
	if err != nil {
		return nil, err
	}
	if hash != "8a7c8ff42fbb140502b07a7202340f01f18351613566dede60df0efabd0f101e" {
		return nil, &nap.UnsupportedCurrent{Operation: "Unit material selection has an unqualified actual FX library"}
	}
	selected := &currentUnitProgram{pool: p, source: input.Source, shader: sh.Shader, team: sh.Shader == "TCiv4Skinning"}
	code, tex, key, err := selected.material(&input.Shape)
	if err != nil {
		return nil, err
	}
	selected.code, selected.texture = code, tex
	if err := selected.retainNative(); err != nil {
		return nil, err
	}
	selected.materialKey, selected.hasMaterialKey = key, true
	return selected, nil
}
func (p *currentUnitProgram) retainNative() error {
	var partial *currentSymbolPartialMipProfile
	if p.symbol != nil && p.auxiliaryMipLevels != ([3]int{}) {
		partial = &currentSymbolPartialMipProfile{raster: p.symbol.raster, levels: p.auxiliaryMipLevels}
	}
	if err := p.pool.w.checkSpatialMaterialBudgetProfile(p.code, partial); err != nil {
		return err
	}
	code := p.code
	if silvestris.GPU() && p.needsDisplayPan() {
		extended, ok := p.rawSkin.displayPanShader(code)
		if ok {
			if err := p.pool.w.checkSpatialMaterialBudget(extended); err == nil {
				code, p.panProgram = extended, true
			} else if _, unsupported := err.(*nap.UnsupportedCurrent); !unsupported {
				return err
			}
		}
	}
	code, enabled, err := p.motionProgram(code, 1)
	if err != nil {
		return err
	}
	p.poseProgram = enabled

	if enabled && !p.rawSkin.gloss && !p.rawSkin.mech {
		code, p.streamProgram, err = p.pool.w.skinStreamProgram(code, p.rawSkin.rows)
		if err != nil {
			return err
		}
	}
	text := C.CString(code)
	defer C.free(unsafe.Pointer(text))
	var failure C.x5_win_error
	p.native = C.x5_unit_program_retain(p.pool.w.native, text, spatialProgramKind(code), &failure)
	if p.native == nil {
		return errors.New(C.GoString(&failure.text[0]))
	}
	p.ready.Store(true)
	p.pool.unitPrograms = append(p.pool.unitPrograms, p)
	return nil
}

func (p *currentUnitProgram) motionProgram(code string, count int) (string, bool, error) {
	if !silvestris.GPU() || p.immediatePose || p.sourceClipped || p.rawSkin == nil || p.rawSkin.fog {
		return code, false, nil
	}
	key := shaderTextKey{stage: skinPoseText, source: code, rows: p.rawSkin.rows, instances: count}
	extended, ok := p.pool.w.unitShaderCompiler().skinText(key, func() (string, bool) {
		return p.rawSkin.poseShader(code, count)
	})
	if !ok {
		return code, false, nil
	}
	actual, err := p.pool.w.RendererIdentity()
	if err != nil {
		return "", false, err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return code, false, nil
	}
	if err = p.pool.w.checkSpatialMaterialBudget(extended); err != nil {
		if _, unsupported := err.(*nap.UnsupportedCurrent); unsupported {
			return code, false, nil
		}
		return "", false, err
	}
	if err := p.pool.w.ensureUnitPoseClock(); err != nil {
		return "", false, err
	}
	return extended, true, nil
}

func (p *currentUnitProgram) validate(source string, sh *nap.RestShape) error {
	if p.mechFixed != nil {
		return p.validateMechNonShader(source, sh)
	}
	if p.symbol != nil {
		return p.validateSymbol(source, sh)
	}
	if p.flag != nil {
		return p.validateFlag(source, sh)
	}
	matches, err := p.matchesRetainedMaterial(source, sh)
	if err != nil {
		return err
	}
	if !matches {
		return &nap.UnsupportedCurrent{Operation: currentUnitMaterialChangedReason}
	}
	return nil
}

func (p *currentUnitProgram) matchesRetainedMaterial(source string, sh *nap.RestShape) (bool, error) {
	if source != p.source || sh.Shader != p.shader {
		return false, errors.New("Unit Geometry changed its selected source/program")
	}
	return p.matchesMaterial(sh)
}

func (p *currentUnitProgram) matchesMaterial(sh *nap.RestShape) (bool, error) {
	key, tex, err := p.materialInputs(sh)
	if err != nil {
		return false, err
	}
	if !p.hasMaterialKey {
		return false, &nap.UnsupportedCurrent{Operation: "Unit current sampler/raster changed beyond its retained program selection"}
	}
	return key == p.materialKey && tex.sameUpload(p.texture), nil
}

func (p *currentUnitProgram) material(sh *nap.RestShape) (string, cachedTexture, currentUnitMaterialKey, error) {
	key, tex, err := p.materialInputs(sh)
	if err != nil {
		return "", cachedTexture{}, currentUnitMaterialKey{}, err
	}
	return p.materialCode(key, tex, sh.Alpha, sh.Raster.Depth), tex, key, nil
}

func (p *currentUnitProgram) materialCode(key currentUnitMaterialKey, tex cachedTexture, alpha *nap.NIFAlphaPropertyRaw, depth *nap.NIFZBufferPropertyRaw) string {
	code := unitProgramShader(p.team, p.rawSkin, key.raster, key.mode, key.blend)
	code, _ = worldMaterialOrderValues(code, alpha, depth, 22)
	return skinBaseMipShader(code, tex)
}

func skinBaseMipShader(code string, tex cachedTexture) string {
	return mipShader(code, tex, 2)
}

func (p *currentUnitProgram) materialInputs(sh *nap.RestShape) (currentUnitMaterialKey, cachedTexture, error) {
	empty, emptyKey := cachedTexture{}, currentUnitMaterialKey{}
	if sh.Material != nil {
		if err := p.materialFade(sh.Material.Alpha); err != nil {
			return emptyKey, empty, err
		}
	}
	if p.rawSkin == nil && sh.ShaderImplementation != -1 {
		return emptyKey, empty, &nap.UnsupportedCurrent{Operation: "Unit named program requires its observed default implementation request"}
	}
	baseSlot := 0
	if p.rawSkin != nil && p.rawSkin.mech {
		baseSlot = 2
	}
	if sh.Material == nil || sh.Texturing == nil || len(sh.Texturing.Textures) <= baseSlot {
		return emptyKey, empty, errors.New("Unit named program lacks current Material/BASE")
	}
	if d := sh.Texturing.Textures[baseSlot]; !p.admitsBaseMap(baseSlot, d.Enabled, d.HasTransform, d.UVSet) {
		return emptyKey, empty, &nap.UnsupportedCurrent{Operation: "Unit named BASE requires its qualified untransformed source binding"}
	}
	if p.rawSkin == nil && (len(sh.Data.UVSets) == 0 || len(sh.Data.UVSets[0]) != int(sh.Data.VertexCount) || len(sh.Data.Normals) != int(sh.Data.VertexCount)) {
		return emptyKey, empty, errors.New("Unit CPU program lacks actual NORMAL/TEXCOORD0 streams")
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return emptyKey, empty, err
	}
	mode, blend, err := spatialBlend(sh.Alpha)
	if err != nil {
		return emptyKey, empty, err
	}
	var tex cachedTexture
	if sh.Texturing.Textures[baseSlot].Enabled {
		tex, err = p.pool.currentUnitTexture(sh, baseSlot)
		if err != nil {
			return emptyKey, empty, err
		}
	}
	tex, err = p.resolveBaseTexture(baseSlot, tex)
	if err != nil {
		return emptyKey, empty, err
	}
	return p.codegenKey(sh, tex, raster, mode, blend), tex, nil
}

func (p *currentUnitProgram) codegenKey(sh *nap.RestShape, tex cachedTexture, raster, mode, blend string) currentUnitMaterialKey {
	return p.codegenKeyValues(sh.Alpha, tex, raster, mode, blend)
}

func (p *currentUnitProgram) codegenKeyValues(alpha *nap.NIFAlphaPropertyRaw, tex cachedTexture, raster, mode, blend string) currentUnitMaterialKey {
	key := currentUnitMaterialKey{
		raster: raster, mode: mode, blend: blend,
		team: p.team, raw: p.rawSkin != nil, mipLevels: len(tex.levels),
		opaque: alpha == nil || alpha.Flags&1 == 0,
	}
	if p.rawSkin != nil {
		key.rows = p.rawSkin.rows
	}

	return key
}

func (p *currentUnitProgram) materialFade(alpha float32) error {
	signedConstant := p.rawSkin != nil && !p.rawSkin.fog
	if math.IsNaN(float64(alpha)) || math.IsInf(float64(alpha), 0) || !signedConstant && (alpha < 0 || alpha > 1) {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Unit CPU material fade outside the qualified domain for its selected program (alpha=%g raw=%t)", alpha, p.rawSkin != nil)}
	}
	return nil
}

func (p *GeometryResidency) currentUnitTexture(shape *nap.RestShape, slot int) (cachedTexture, error) {
	if shape == nil || shape.Texturing == nil || slot < 0 || slot >= len(shape.Texturing.Textures) {
		return cachedTexture{}, errors.New("Unit texture lacks its current descriptor")
	}
	source, known, err := shape.Texturing.Textures[slot].ObserveCurrentSourceTexture()
	if err != nil {
		return cachedTexture{}, err
	}
	texture, err := p.currentUnitTextureObservation(source, known)
	return texture, p.currentUnitTextureFailure(slot, source, known, err)
}

func (p *GeometryResidency) currentUnitTextureFailure(slot int, source *nap.CurrentSourceTextureObservation, known bool, err error) error {
	refusal, direct := err.(*nap.UnsupportedCurrent)
	if !direct || refusal == nil {
		return err
	}
	operation := fmt.Sprintf("%s [Map%d", refusal.Operation, slot)
	if refusal.Operation == "native texture borrow requires its actual live renderer lease" {
		filename, filenameKnown := source.Filename()
		truncated := len(filename) > 160
		if truncated {
			filename = filename[:160]
		}
		preferences := source.Preferences()
		operation += fmt.Sprintf(" source_known=%t source_present=%t source_id=%s filename_known=%t filename=%q filename_truncated=%t preferences=%d/%d/%d %s",
			known, source != nil, source.DiagnosticIdentity(), filenameKnown, filename, truncated,
			preferences.PixelLayout, preferences.AlphaFormat, preferences.MipMapFormat,
			p.currentUnitTextureLeaseDiagnostic(source.Resident()))
	}
	return &nap.UnsupportedCurrent{Operation: operation + "]"}
}

func (p *GeometryResidency) currentUnitTextureLeaseDiagnostic(resident nap.CurrentSourceTextureResident) string {
	if resident == nil {
		return "lease_state=resident_absent native_checked=false"
	}
	r, ownKind := resident.(*residentSourceTexture)
	if !ownKind {
		return fmt.Sprintf("lease_state=resident_kind_mismatch resident_kind=%T native_checked=false", resident)
	}
	if r == nil {
		return "lease_state=resident_typed_nil native_checked=false"
	}
	ready, released, gpuReady := r.ready.Load(), r.released.Load(), r.gpuReady.Load()
	poolMatches := p != nil && r.pool == p
	state, nativeChecked, nativePresent := "not_ready", false, false
	if ready {
		state = "foreign_pool"
		if poolMatches {
			nativeChecked, nativePresent = true, r.native != nil
			state = "native_missing"
			if nativePresent {
				state = "live_at_diagnostic"
			}
		}
	}
	detail := fmt.Sprintf("lease_state=%s lease_id=%p ready=%t released=%t gpu_ready=%t pool_match=%t native_checked=%t",
		state, r, ready, released, gpuReady, poolMatches, nativeChecked)
	if nativeChecked {
		detail += fmt.Sprintf(" native_present=%t", nativePresent)
	}
	if released && poolMatches {
		detail += r.drop.diagnostic()
	}
	return detail
}

func (p *GeometryResidency) currentUnitTextureObservation(source *nap.CurrentSourceTextureObservation, known bool) (cachedTexture, error) {
	if !known {
		return cachedTexture{}, &nap.UnsupportedCurrent{Operation: "Unit Map SourceTexture has not reached its actual constructor/Link"}
	}
	if source == nil {
		return cachedTexture{}, nil
	}
	return currentOrdinaryEnvironmentTexture(p, source)
}

func (p *GeometryResidency) currentUnitShaderTexture(shape *nap.RestShape, slot int) (cachedTexture, error) {
	return p.currentUnitShaderTextureWithPublication(shape, slot, nil)
}

func (p *GeometryResidency) currentUnitShaderTextureWithPublication(shape *nap.RestShape, slot int, publication *nap.CurrentSourceTextureObservation) (cachedTexture, error) {
	if err := p.check(); err != nil {
		return cachedTexture{}, err
	}
	source, err := currentUnitShaderSource(shape, slot)
	if err != nil || source == nil {
		return cachedTexture{}, err
	}
	return currentOrdinaryEnvironmentTexture(p, currentSourceTextureInPublication(source, publication))
}

func currentUnitShaderSource(shape *nap.RestShape, slot int) (*nap.CurrentSourceTextureObservation, error) {
	if slot < 0 {
		return nil, errors.New("negative physical shader-map index")
	}
	if shape == nil || shape.Texturing == nil || slot >= len(shape.Texturing.ShaderTextures) {
		return nil, nil
	}
	descriptor := &shape.Texturing.ShaderTextures[slot].Texture
	if !descriptor.Enabled {
		return nil, nil
	}
	source, known, err := descriptor.ObserveCurrentSourceTexture()
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, &nap.UnsupportedCurrent{Operation: "ShaderMap SourceTexture has not reached its physical constructor/Link"}
	}
	return source, nil
}

func (w *Window) currentUnitFogTexture(pool *GeometryResidency, shape *nap.RestShape, slot int, world *terrain.Surface) (cachedTexture, error) {
	if world.IsCaptureFog() {
		source, err := currentUnitShaderSource(shape, slot)
		if err != nil || source == nil {
			return cachedTexture{}, err
		}
		return w.constantTexture("\x00lit capture fog", [4]byte{255, 255, 255, 255})
	}

	var publication *nap.CurrentSourceTextureObservation
	if effect := world.FogEffect(); effect != nil {
		value, err := effect.TextureEffect()
		if err != nil {
			return cachedTexture{}, err
		}
		publication = value.SourceTexture
	}
	return pool.currentUnitShaderTextureWithPublication(shape, slot, publication)
}
