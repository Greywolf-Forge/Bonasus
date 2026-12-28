// SPDX-License-Identifier: MIT
package nap

import "fmt"

type currentLegacyParticleNativeFrame struct {
	source, copied                           *currentTimeController
	phase                                    string
	descriptionIndex                         int
	descriptionBit                           uint16
	sourceData, data                         *CurrentGeometryData
	base                                     NIFTriShapeDataRaw
	particles                                NIFParticleArrays
	copiedWords                              [6]int
	radiiDefaultDeleted, sizesDefaultDeleted bool
	b4Stored                                 bool
	meshIndex, meshLimit                     int
	meshCopy                                 CurrentAVReference
}

func oldNativeCopyVec3(dst, src []NIFVec3, words *int) error {
	for j := range dst {
		if j >= len(src) {
			return unsupportedCurrent("native old Particle memcpy reached unavailable vector storage")
		}
		dst[j].X = src[j].X
		(*words)++
		dst[j].Y = src[j].Y
		(*words)++
		dst[j].Z = src[j].Z
		(*words)++
	}
	return nil
}
func oldNativeCopyVec4(dst, src []NIFVec4, words *int) error {
	for j := range dst {
		if j >= len(src) {
			return unsupportedCurrent("native old Particle memcpy reached unavailable color storage")
		}
		dst[j].X = src[j].X
		(*words)++
		dst[j].Y = src[j].Y
		(*words)++
		dst[j].Z = src[j].Z
		(*words)++
		dst[j].W = src[j].W
		(*words)++
	}
	return nil
}

func (f *currentLegacyParticleNativeFrame) copyTargetData(issuer *EffectIssuer, context *nativeInlineCopy) error {
	f.phase = "source-target"
	target := f.source.target
	if target == nil {
		if f.source.propertyTarget != nil {
			return unsupportedCurrent("legacy particle copy: target is not geometry")
		}
		return nil
	}
	life, err := currentAVLifetimeOf(target)
	if err != nil {
		return err
	}
	if life.terminal || target.geometry == nil {
		return unsupportedCurrent("legacy particle copy: target data is unavailable")
	}
	old := target.geometry.data
	if old == nil {
		return nil
	}
	f.sourceData = old
	if err := old.live(); err != nil {
		return err
	}
	if old.value == nil {
		return unsupportedCurrent("native old Particle Copy has no Data WORD count")
	}
	n := int(old.value.VertexCount)
	f.base.VertexCount = old.value.VertexCount
	f.phase = "vertices"
	f.base.Vertices = make([]NIFVec3, n)
	if n != 0 && !old.current.loaded {
		return unsupportedCurrent("legacy particle copy: vertex storage is uninitialized")
	}
	if err := oldNativeCopyVec3(f.base.Vertices, old.value.Vertices, &f.copiedWords[0]); err != nil {
		return err
	}
	f.phase = "colors"
	if old.value.VertexColors != nil {
		f.base.VertexColors = make([]NIFVec4, n)
		if err := oldNativeCopyVec4(f.base.VertexColors, old.value.VertexColors, &f.copiedWords[1]); err != nil {
			return err
		}
	}
	f.phase = "normals"
	if old.value.Normals != nil {
		f.base.Normals = make([]NIFVec3, n)
		if err := oldNativeCopyVec3(f.base.Normals, old.value.Normals, &f.copiedWords[2]); err != nil {
			return err
		}
	}
	f.phase = "rotations-pointer"
	p := old.legacyParticles
	if p == nil || !currentLegacyParticleDataKind(old.current.kind) {

		return unsupportedCurrent("legacy particle copy: required data field is unavailable")
	}
	f.phase = "rotations"
	if p.arrays.Rotations != nil {
		f.particles.Rotations = make([][4]float32, n)
		for j := range f.particles.Rotations {
			for component := range f.particles.Rotations[j] {
				if j >= len(p.arrays.Rotations) || j*4+component >= p.rotationWords {
					return unsupportedCurrent("legacy particle copy: quaternion contains unknown components")
				}
				f.particles.Rotations[j][component] = p.arrays.Rotations[j][component]
				f.copiedWords[3]++
			}
		}
	}

	mesh := old.current.kind == "NiParticleMeshesData"
	if mesh != (p.meshes != nil) {
		return unsupportedCurrent("native MeshData RTTI lacks its actual derived allocation")
	}
	kind := "NiParticlesData"
	if mesh {
		kind = "NiParticleMeshesData"
	}
	f.phase = "parameter-data"
	data, err := newCurrentGeometryDataHeader(kind, -1, issuer, old.current.assets)
	if err != nil {
		return err
	}
	f.data = data
	initializeCurrentGeometryDataParameters(data, f.base)
	q := &currentLegacyParticleData{loadPhase: "constructed"}
	data.legacyParticles = q
	q.active = uint16(n)
	q.arrays.Rotations = f.particles.Rotations
	if q.arrays.Rotations != nil {
		data.current.buffers |= geometryParticleRotations
		q.rotationWords = n * 4
	}
	q.arrays.Radii = make([]float32, n)
	data.current.buffers |= geometryParticleRadii
	q.arrays.Sizes = make([]float32, n)
	data.current.buffers |= geometryParticleSizes
	for j := 0; j < n; j++ {
		q.arrays.Radii[j] = 1
		q.arrays.Sizes[j] = 1
	}
	q.radiiKnown, q.sizesReadBytes = true, n*4
	q.rotating = false
	data.maskConsistency(0x0fff, 0x8000)
	q.loadPhase, data.current.loaded = "native-parameter", true
	if mesh {
		f.phase = "mesh-constructor"
		if err := data.constructLegacyParticleMeshes(issuer); err != nil {
			return err
		}
		if context == nil || context.target == nil || context.directAVCopy == nil {
			return unsupportedCurrent("native MeshData child Copy lacks its existing cloning process")
		}
		if err := q.meshes.publishNativeNode(context.target.tree); err != nil {
			return err
		}
		f.phase = "mesh-initial-range"
		sourceNode, err := p.meshes.physicalNode()
		if err != nil {
			return err
		}
		f.meshLimit, err = currentAVChildSlotCount(sourceNode)
		if err != nil {
			return err
		}
		for f.meshIndex = 0; f.meshIndex < f.meshLimit; f.meshIndex++ {
			f.phase = "mesh-source-slot"
			sourceNode, err = p.meshes.physicalNode()
			if err != nil {
				return err
			}
			count, err := currentAVChildSlotCount(sourceNode)
			if err != nil {
				return err
			}
			if f.meshIndex >= count {
				continue
			}
			tree, object, err := (CurrentAVReference{node: sourceNode}).Resolve()
			if err != nil {
				return err
			}
			child, err := tree.Child(object, f.meshIndex)
			if err != nil {
				return err
			}
			if child < 0 {
				continue
			}
			sourceChild, err := tree.AVReference(child)
			if err != nil {
				return err
			}
			f.phase = "mesh-child-v08"
			f.meshCopy, err = context.directAVCopy(sourceChild)
			if err != nil {
				return err
			}
			f.phase = "mesh-node-v84"
			if err := data.setLegacyParticleMeshAt(uint16(f.meshIndex), f.meshCopy); err != nil {
				return err
			}
			f.meshCopy = CurrentAVReference{}
		}
	}
	f.phase = "radii-copy"
	f.particles.Radii = make([]float32, n)
	for j := range f.particles.Radii {
		if !p.radiiKnown || j >= len(p.arrays.Radii) {
			return unsupportedCurrent("legacy particle copy: radius storage is uninitialized")
		}
		f.particles.Radii[j] = p.arrays.Radii[j]
		f.copiedWords[4]++
	}
	f.phase = "radii-replace"
	f.radiiDefaultDeleted = true
	q.arrays.Radii = f.particles.Radii
	f.phase = "active"
	if err := legacyParticleSetActive(data, p.active); err != nil {
		return err
	}
	f.phase = "sizes-copy"
	f.particles.Sizes = make([]float32, n)
	for j := range f.particles.Sizes {
		if j >= len(p.arrays.Sizes) || (j+1)*4 > p.sizesReadBytes {
			return unsupportedCurrent("legacy particle copy: size storage is uninitialized")
		}
		f.particles.Sizes[j] = p.arrays.Sizes[j]
		f.copiedWords[5]++
	}
	f.phase = "sizes-replace"
	f.sizesDefaultDeleted = true
	q.arrays.Sizes = f.particles.Sizes
	f.phase = "source-B4-callbacks"
	target = f.source.target
	if target == nil || target.effectLifetime == nil || target.geometry == nil || target.effectSnapshot {
		return unsupportedCurrent("legacy particle copy: source target was lost")
	}
	if err := prepareCurrentGeometryDataCollision(target); err != nil {
		return err
	}
	f.phase = "source-B4-store"
	err = setCurrentGeometryData(target, data, false)
	f.b4Stored = target.geometry.data == data
	if err != nil {
		return fmt.Errorf("native old Particle SOURCE B4: %w", err)
	}
	f.phase = "complete"
	return nil
}
