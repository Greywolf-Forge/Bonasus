// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
)

type currentGeometryLifetime struct {
	directSourceMaterial *currentSourceDrawMaterialState
	skin                 *currentSkinState
	skinPendingRetain    bool
	particleData         *CurrentParticleDataSlot
	data                 *CurrentGeometryData
	state                *currentEffectStateToken
	issuer               *EffectIssuer
	assets               *CurrentAssets
	drawGate             *currentGeometryDrawGate
	drawMaps             []NIFTextureDescriptorRaw
	drawProperties       drawProperties
	drawBorrowed         bool
	drawRetirementDone   bool
}

func initializeCurrentGeometryLifetime(node *plotCurrentAV) error {
	if node == nil || node.effectSnapshot || node.effectLifetime == nil ||
		node.effectLifetime.references != 0 || node.effectLifetime.terminal {
		return errors.New("Geometry constructor requires its fresh physical AV")
	}
	if node.geometry != nil {
		return errors.New("Geometry constructor cannot reset an existing member header")
	}
	node.geometry = &currentGeometryLifetime{drawGate: new(currentGeometryDrawGate)}
	initializeCurrentGeometryProperties(node)
	return nil
}

func (p *EffectIssuer) SetGeometryRetirement(retire func(CurrentAVReference) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.geometryRetirement = retire
	p.profileMu.Unlock()
}

type GeometryDataRetirementBackend interface {
	RetireGeometryData(*CurrentGeometryData) error
}

func (p *EffectIssuer) SetGeometryDataRetirement(retire func(*CurrentGeometryData) error) {
	if p == nil {
		return
	}
	p.profileMu.Lock()
	p.geometryDataRetirement = retire
	p.profileMu.Unlock()
}

func (d *CurrentGeometryData) CheckRendererRetirement() error {
	if d == nil || d.current == nil || d.snapshot {
		return unsupportedCurrent("renderer Data retirement lacks a physical constructor")
	}
	life := d.current
	if !life.terminal || life.retired || life.phase != "renderer" || life.references != 0 {
		return unsupportedCurrent("renderer Data retirement requires its pending terminal renderer phase (phase=%s, references=%d)", life.phase, life.references)
	}
	return nil
}

func RetireUnresidentGeometryData(data *CurrentGeometryData) error {
	resident, err := data.RendererDataForRetirement()
	if err != nil {
		return err
	}
	if resident != nil {
		return unsupportedCurrent("renderer Data retirement requires its actual warm descriptor/cache receiver")
	}
	return nil
}

func setCurrentGeometryData(node *plotCurrentAV, data *CurrentGeometryData, allowNull bool) error {
	if node == nil || node.geometry == nil || node.effectSnapshot {
		return unsupportedCurrent("Geometry Data assignment lacks its physical constructor")
	}
	if data == nil && !allowNull {
		return nil
	}
	old := node.geometry.data
	if old == data {
		return nil
	}
	if data != nil {
		if err := data.live(); err != nil {
			return err
		}
	}
	if old != nil {
		if err := old.Release(); err != nil {
			return err
		}
	}
	node.geometry.data = data
	if node.shape != nil {
		node.shape.currentData = data
	}
	if data != nil {
		return data.Retain()
	}
	return nil
}

func retireCurrentGeometryFactory(node *plotCurrentAV) error {
	life := node.geometry
	if life.assets != nil && life.assets.shaderFactory != nil {

		return life.assets.RetireGeometryShader(CurrentAVReference{node: node})
	}
	if life.issuer == nil {
		return unsupportedCurrent("Geometry terminal lacks its process shader-factory observation")
	}
	life.issuer.profileMu.RLock()
	callback := life.issuer.geometryRetirement
	life.issuer.profileMu.RUnlock()
	if callback == nil {
		return unsupportedCurrent("geometry cleanup requires a shader factory")
	}
	return callback(CurrentAVReference{node: node})
}

func destroyCurrentGeometry(node *plotCurrentAV, state *currentAVLifetime) error {
	if node.geometry == nil {
		return unsupportedCurrent("geometry cleanup requires initialized members")
	}
	if state.phase == "typed-destructor" {
		state.phase = "geometry-factory"
	}
	if state.phase == "geometry-factory" {
		if err := retireCurrentGeometryDraw(node); err != nil {
			return err
		}
		if err := retireCurrentGeometryFactory(node); err != nil {
			return err
		}
		state.phase = "geometry-data"
	}
	if state.phase == "geometry-data" {
		if node.geometry.particleData != nil {
			if err := node.geometry.particleData.Clear(); err != nil {
				return err
			}
		}
		if err := setCurrentGeometryData(node, nil, true); err != nil {
			return err
		}
		state.phase = "geometry-shader"
	}
	if state.phase == "geometry-shader" {
		if node.shader != nil {
			if err := releaseCurrentGeometryShader(node.shader); err != nil {
				return err
			}
		}
		state.phase = "geometry-skin"
	}
	if state.phase == "geometry-skin" {
		if err := releaseCurrentGeometrySkin(node); err != nil {
			return err
		}
		state.phase = "geometry-data-member"
	}
	if state.phase == "geometry-data-member" {
		if node.geometry.data != nil || node.geometry.particleData != nil && !node.geometry.particleData.Borrow().IsNull() {
			return errors.New("Geometry explicit B4 release failed to NULL its slot")
		}
		state.phase = "geometry-effect-state"
	}
	if state.phase == "geometry-effect-state" {
		if node.geometry.state != nil {
			if err := releaseCurrentEffectState(node.geometry.state); err != nil {
				return err
			}
		}
		state.phase = "geometry-property-state"
	}
	if state.phase == "geometry-property-state" {
		if err := releaseCurrentGeometryProperties(node); err != nil {
			return err
		}
		state.phase = "properties"
	}
	return destroyCurrentAVBase(node, state)
}

type currentGeometryDataLifetime struct {
	rendererMu           sync.Mutex
	rendererDrawClosed   atomic.Bool
	rendererType1        bool
	rendererType2        bool
	rendererContourType1 bool
	commonContour        bool
	kind                 string
	references           uint32
	terminal, retired    bool
	phase                string
	issuer               *EffectIssuer
	assets               *CurrentAssets
	loaded               bool
	legacyGroupLoaded    bool
	additionalRead       bool
	buffers, freed       uint16
	matchGroups          uint16
	matchLoaded          uint16
	stripCount           uint16
	stripLengthsKnown    int

	normalStride, uvStride                            int
	verticesKnown, normalsKnown, colorsKnown, uvKnown int
	boundsWords                                       uint8
}

const (
	geometryVertices uint16 = 1 << iota
	geometryNormals
	geometryColors
	geometryUV
	geometryTriangles
	geometryMatchArray
	geometryMatchPool
	geometryStripLengths
	geometryStripPoints
	geometryParticleRadii
	geometryParticleSizes
	geometryParticleRotations
	geometryParticleAngles
	geometryParticleAxes
	geometryLineConnections
)

func newCurrentGeometryData(kind string, record int, issuer *EffectIssuer, assets *CurrentAssets) (*CurrentGeometryData, error) {
	d, err := newCurrentGeometryDataHeader(kind, record, issuer, assets)
	if err != nil {
		return nil, err
	}

	d.issueStreamID()
	if currentLegacyParticleDataKind(kind) {
		d.legacyParticles = &currentLegacyParticleData{rotating: kind == "NiRotatingParticlesData", loadPhase: "constructed"}
		d.maskConsistency(0x0fff, 0x8000)
		if kind == "NiParticleMeshesData" {
			if err := d.constructLegacyParticleMeshes(issuer); err != nil {
				return d, err
			}
			d.legacyParticles.rotating = true
		}
	}
	return d, nil
}

func newCurrentGeometryDataHeader(kind string, record int, issuer *EffectIssuer, assets *CurrentAssets) (*CurrentGeometryData, error) {
	if issuer != nil && !issuer.geometryDataIDReady {
		return nil, unsupportedCurrent("GeometryData requires an initialized construction process")
	}
	switch kind {
	case "NiTriShapeData", "NiTriStripsData", "NiLinesData", "NiParticlesData", "NiAutoNormalParticlesData", "NiRotatingParticlesData", "NiParticleMeshesData":
	default:
		return nil, unsupportedCurrent("GeometryData constructor %s is not qualified", kind)
	}
	value := &NIFTriShapeDataRaw{RecordIndex: uint32(record)}
	value.AdditionalGeometryData = -1
	d := &CurrentGeometryData{allocation: &CurrentGeometryAllocation{}, sourceRecord: int32(record), value: value, boundsUnknown: true,
		current: &currentGeometryDataLifetime{kind: kind, phase: "constructed", issuer: issuer, assets: assets}}
	return d, nil
}

func (d *CurrentGeometryData) live() error {
	if d == nil || d.current == nil || d.snapshot {
		return unsupportedCurrent("GeometryData has no physical strong-owner constructor")
	}
	if d.current.terminal {
		return unsupportedCurrent("GeometryData is terminal at %s", d.current.phase)
	}
	return nil
}

func (d *CurrentGeometryData) ReferenceCount() (uint32, error) {
	if d == nil || d.current == nil || d.snapshot {
		return 0, unsupportedCurrent("GeometryData count is not a live physical observation")
	}
	return d.current.references, nil
}
func (d *CurrentGeometryData) Retain() error {
	if err := d.live(); err != nil {
		return err
	}
	if d.current.references == math.MaxUint32 {
		return unsupportedCurrent("GeometryData DWORD count would overflow")
	}
	d.current.references++
	return nil
}
func (d *CurrentGeometryData) Release() error {
	if d == nil || d.current == nil || d.snapshot {
		return unsupportedCurrent("GeometryData release has no physical owner")
	}
	life := d.current
	if life.retired {
		return nil
	}
	if !life.terminal {
		if life.references == 0 {
			return unsupportedCurrent("GeometryData has no releasable strong reference")
		}
		life.references--
		if life.references != 0 {
			return nil
		}
		life.terminal, life.phase = true, "typed-buffers"
		if life.kind == "NiParticleMeshesData" {
			life.phase = "mesh-node-clear"
		}
	}
	return d.destroy()
}
func (d *CurrentGeometryData) FinishRelease() error {
	if d == nil || d.current == nil || !d.current.terminal || d.snapshot {
		return unsupportedCurrent("GeometryData has no pending terminal release")
	}
	if d.current.retired {
		return nil
	}
	return d.destroy()
}

func (d *CurrentGeometryData) retireRenderer() error {
	life := d.current
	if life.assets != nil && life.assets.geometry != nil {
		if receiver, ok := life.assets.geometry.(GeometryDataRetirementBackend); ok {
			return receiver.RetireGeometryData(d)
		}
	}
	if life.issuer != nil {
		life.issuer.profileMu.RLock()
		callback := life.issuer.geometryDataRetirement
		life.issuer.profileMu.RUnlock()
		if callback != nil {
			return callback(d)
		}
	}
	return unsupportedCurrent("GeometryData terminal lacks the actual renderer+9C receiver")
}

func (d *CurrentGeometryData) destroy() error {
	life := d.current
	if life.phase == "mesh-node-clear" {
		if d.legacyParticles == nil || d.legacyParticles.meshes == nil {
			return unsupportedCurrent("MeshData terminal lost its constructed +5C owner")
		}
		if err := d.legacyParticles.meshes.node.Clear(); err != nil {
			return err
		}
		life.phase = "mesh-node-member"
	}
	if life.phase == "mesh-node-member" {
		if err := d.legacyParticles.meshes.node.releaseMember(); err != nil {
			return err
		}
		life.phase = "typed-buffers"
	}
	if life.phase == "typed-buffers" {
		switch life.kind {
		case "NiParticlesData", "NiAutoNormalParticlesData", "NiRotatingParticlesData", "NiParticleMeshesData":

			for _, mask := range []uint16{geometryParticleRadii, geometryParticleSizes, geometryParticleRotations, geometryParticleAngles, geometryParticleAxes} {
				life.freed |= life.buffers & mask
			}
		case "NiLinesData":

			life.freed |= life.buffers & geometryLineConnections
		case "NiTriShapeData", "NiTriShapeDynamicData":

			life.freed |= life.buffers & (geometryTriangles | geometryMatchPool | geometryMatchArray)
		case "NiTriStripsData":

			life.freed |= life.buffers & geometryStripLengths
			d.stripPoints.retire()
			life.freed |= life.buffers & geometryStripPoints
		default:
			return unsupportedCurrent("GeometryData terminal %s is not qualified", life.kind)
		}
		life.phase = "renderer"
	}
	if life.phase == "renderer" {
		if err := d.retireRenderer(); err != nil {
			return fmt.Errorf("GeometryData renderer retirement: %w", err)
		}
		if err := d.finishRendererDataRetirement(); err != nil {
			return err
		}
		life.phase = "additional-data"
	}
	if life.phase == "additional-data" {

		life.phase = "geometry-buffers"
	}
	if life.phase == "geometry-buffers" {

		life.freed |= life.buffers & (geometryVertices | geometryNormals | geometryColors | geometryUV)
		life.phase = "ref-object"
	}
	if life.phase == "ref-object" {
		life.retired, life.phase = true, "retired"
	}
	return nil
}
