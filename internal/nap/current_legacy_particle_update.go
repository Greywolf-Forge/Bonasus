// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

func (i *CurrentImport) samplePhysicalLegacyParticleController(id int32, at float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiParticleSystemController" {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}
	return true, ref.controller.updateLegacyParticles(at, i.tree.clock, i.tree.effects)
}

func (c *currentTimeController) legacyParticleUpdateReceiver() error {
	if c == nil || c.life.kind != "NiParticleSystemController" || c.life.terminal || c.life.snapshot && !legacyParticleExecutes(c.target) ||
		!c.loaded || !c.linked || c.state == nil || c.legacyParticle == nil ||
		c.legacyParticle.memberRetainPending != 0 || c.legacyParticle.nextRetainPending {
		return unsupportedCurrent("old ParticleSystemController Update requires its live loaded/linked receiver")
	}
	return nil
}

func legacyParticleExecutes(target *plotCurrentAV) bool {
	return target != nil && target.effectSnapshot && target.geometryObserved != nil &&
		target.geometryObserved.legacyParticles.updatable()
}

func legacyParticleUpdateData(target *plotCurrentAV) (*CurrentGeometryData, error) {
	if legacyParticleExecutes(target) {
		return target.geometryObserved, nil
	}
	life, err := currentAVLifetimeOf(target)
	if err != nil {
		return nil, err
	}
	if life.terminal || target.geometry == nil {
		return nil, unsupportedCurrent("old ParticleSystemController reached a terminal or non-Geometry Target")
	}
	data := target.geometry.data
	if data != nil {
		if err := data.live(); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func legacyParticleDataReceiver(d *CurrentGeometryData) (*currentLegacyParticleData, error) {
	if d != nil && d.snapshot && d.value != nil && d.legacyParticles.updatable() {
		return d.legacyParticles, nil
	}
	if err := d.live(); err != nil {
		return nil, err
	}
	if d.value == nil || d.legacyParticles == nil || !d.current.loaded || !currentLegacyParticleDataKind(d.current.kind) {
		return nil, unsupportedCurrent("old particle operation requires its complete physical NiParticlesData")
	}
	return d.legacyParticles, nil
}

func legacyParticleSetActive(d *CurrentGeometryData, active uint16) error {
	p, err := legacyParticleDataReceiver(d)
	if err != nil {
		return err
	}
	if p.meshes != nil {
		return d.setLegacyParticleMeshesActive(active)
	}
	p.active = min(active, d.value.VertexCount)
	return nil
}

func (c *currentTimeController) updateLegacyParticles(caller float32, cache *InlineTimeCache, issuer *EffectIssuer) error {
	if err := c.legacyParticleUpdateReceiver(); err != nil {
		return err
	}
	_, changed, err := c.state.checkTime(c.clock, caller, cache)
	if err != nil || !changed {
		return err
	}
	p := c.legacyParticle
	if c.state.scaled < math.Float32frombits(p.runtime34) && p.values.Reset != 0 {
		p.values.NumValid = 0
		d, err := legacyParticleUpdateData(c.target)
		if err != nil {
			return err
		}
		if err := legacyParticleSetActive(d, 0); err != nil {
			return err
		}
		p.runtimeDC = 1
	}
	if p.modifiers[0] != nil {
		return unsupportedCurrent("legacy particle controller: unsupported emitter modifier callback")
	}
	if p.runtimeDC != 0 {
		local := p.values.EmitStart
		p.runtime34 = math.Float32bits(local)
		for currentX87Sub(float64(c.state.scaled), float64(local)) > float64(math.Float32frombits(0x38d1b717)) {
			if err := c.stepLegacyParticles(local, issuer); err != nil {
				return err
			}
			next := float32(currentX87Add(float64(local), float64(math.Float32frombits(0x3d088889))))
			if next == local {
				return unsupportedCurrent("old ParticleSystemController warm-up reached a non-advancing float32 cursor")
			}
			local = next
		}
	}

	if err := c.stepLegacyParticles(c.state.scaled, issuer); err != nil {
		return err
	}
	d, err := legacyParticleUpdateData(c.target)
	if err != nil {
		return err
	}
	if d == nil || d.value == nil {
		return unsupportedCurrent("legacy particle controller: data is null")
	}
	d.orConsistency(7)
	return nil
}

func (c *currentTimeController) legacyParticleEmission(at float32) (uint16, float32) {
	p, v := c.legacyParticle, &c.legacyParticle.values
	rate := float64(v.BirthRate)
	if v.UseBirthRate == 0 {
		duration := currentX87Sub(float64(c.clock.Stop), float64(c.clock.Start))
		if duration <= float64(v.Lifetime) {
			rate = pc24.X87Div(float64(v.NumParticles), currentX87Sub(float64(v.EmitStop), float64(v.EmitStart)))
		} else {
			rate = pc24.X87Div(float64(v.NumParticles), float64(v.Lifetime))
		}
	}
	count, next := uint16(0), at
	previous := math.Float32frombits(p.runtimeE0)
	if at >= v.EmitStart {
		begin := v.EmitStart
		if begin < previous {
			begin = previous
		}
		end := at
		if at > v.EmitStop {
			end = v.EmitStop
		}
		if end > begin {
			count = birthWord(currentX87Mul(currentX87Sub(float64(end), float64(begin)), rate))
			next = float32(currentX87Add(pc24.X87Div(float64(count), rate), float64(previous)))
		}
	}
	return count, next
}

func (c *currentTimeController) stepLegacyParticles(at float32, issuer *EffectIssuer) error {
	p := c.legacyParticle
	target := c.target
	data, err := legacyParticleUpdateData(target)
	if err != nil {
		return err
	}
	if p.runtimeDC != 0 {
		p.runtime34, p.runtimeE0 = math.Float32bits(at), math.Float32bits(at)
	}
	offset := float32(0)
	if at < math.Float32frombits(p.runtime34) {
		offset = float32(currentX87Mul(currentX87Sub(float64(c.clock.Stop), float64(c.clock.Start)), float64(c.clock.Frequency)))
		if p.values.Reset != 0 {
			p.runtimeE0, p.runtime34 = 0, 0
			if err := legacyParticleSetActive(data, 0); err != nil {
				return err
			}
			p.values.NumValid = 0
		} else {
			p.runtime34 = math.Float32bits(float32(currentX87Sub(float64(math.Float32frombits(p.runtime34)), float64(offset))))
		}
	}
	p.runtimeB4 = 0
	if p.values.NumValid != 0 {
		p.runtimeB4 = 1
		if p.allocated {
			index := 0
			for {
				if index >= len(p.rows) {
					return unsupportedCurrent("legacy particle controller: description index exceeds available rows")
				}
				if err := c.stepLegacyParticle(at, offset, &p.rows[index], data, false); err != nil {
					return err
				}
				if p.runtimeB4 >= p.values.NumValid {
					break
				}
				index = int(p.runtimeB4)
				p.runtimeB4++
			}
		}
	}
	count, nextE0 := c.legacyParticleEmission(at)
	rotation, translation, err := c.legacyParticleEmitterFrame(target, issuer)
	if err != nil {
		return err
	}

	var random *graphicscrt.Stream
	if tree := currentAVNamespace(target); tree != nil {
		random = tree.graphicsRandom
	}
	for count != 0 {
		count--
		if uint32(p.values.NumValid)+1 >= uint32(p.values.NumParticles) {
			break
		}
		row, err := c.birthLegacyParticle(at, math.Float32frombits(p.runtimeE0), rotation, translation, issuer, random)
		if err != nil {
			return err
		}

		if err := c.stepLegacyParticle(at, 0, row, data, true); err != nil {
			return err
		}
	}
	p.runtimeE0 = math.Float32bits(nextE0)
	boundData, err := legacyParticleUpdateData(target)
	if err != nil {
		return err
	}
	if boundData == nil || boundData.value == nil {
		return unsupportedCurrent("legacy particle controller: bound target is null")
	}
	if p.values.StaticTargetBound == 0 {
		input, err := legacyParticleDataReceiver(data)
		if err != nil {
			return err
		}
		n := int(input.active)
		if n == 0 {

			boundData.value.Bounds = NIFBoundingSphere{Center: issuer.ConstructionProfile().AVOrigin}
			boundData.boundsUnknown = false
		} else {
			if data.value.Vertices == nil || n > len(data.value.Vertices) {
				return unsupportedCurrent("old ParticleSystemController active Bound reached unavailable captured vertices")
			}
			vertices := make([][3]float32, n)
			for j, v := range data.value.Vertices[:n] {
				vertices[j] = [3]float32{v.X, v.Y, v.Z}
			}
			b := lsystem.FitSceneVertexBound(vertices)
			boundData.value.Bounds = NIFBoundingSphere{Center: NIFVec3{b.Center[0], b.Center[1], b.Center[2]}, Radius: b.Radius}
			boundData.boundsUnknown = false
		}
	} else {
		boundData.value.Bounds.Radius = p.boundRadius
		boundData.value.Bounds.Center = NIFVec3{
			X: float32(currentX87Add(float64(translation.X), float64(p.boundCenter.X))),
			Y: float32(currentX87Add(float64(translation.Y), float64(p.boundCenter.Y))),
			Z: float32(currentX87Add(float64(translation.Z), float64(p.boundCenter.Z))),
		}
		boundData.boundsUnknown = false
	}
	p.runtime34, p.runtimeDC = math.Float32bits(at), 0
	return nil
}

func legacyParticleFrameTerminal(node *plotCurrentAV) (bool, error) {
	if node.effectSnapshot && node.effectLifetime == nil {
		return false, nil
	}
	life, err := currentAVLifetimeOf(node)
	if err != nil {
		return false, err
	}
	return life.terminal, nil
}

func (c *currentTimeController) legacyParticleEmitterFrame(target *plotCurrentAV, issuer *EffectIssuer) ([9]float32, NIFVec3, error) {
	if issuer == nil || issuer.next.Load() < 1 {
		return [9]float32{}, NIFVec3{}, unsupportedCurrent("legacy particle controller: transform defaults are missing")
	}
	profile := issuer.ConstructionProfile()
	rotation, translation := profile.TextureMatrix, profile.AVOrigin
	emitter := c.legacyParticle.emitter
	if emitter == nil {
		return rotation, translation, nil
	}
	tree := currentAVNamespace(target)
	if tree == nil || !tree.valid(target.parent) {
		return rotation, translation, unsupportedCurrent("legacy particle controller: emitter target has no parent")
	}
	parent := tree.nodes[target.parent]
	if terminal, err := legacyParticleFrameTerminal(parent); err != nil {
		return rotation, translation, err
	} else if terminal {
		return rotation, translation, unsupportedCurrent("old ParticleSystemController reached terminal Target.Parent")
	}
	product := currentTextureMatrixProduct(parent.world.Rotation, target.local.Rotation)
	if terminal, err := legacyParticleFrameTerminal(emitter); err != nil {
		return rotation, translation, err
	} else if terminal {
		return rotation, translation, unsupportedCurrent("old ParticleSystemController reached terminal borrowed Emitter")
	}
	transpose := func(r [9]float32) [9]float32 {
		return [9]float32{r[0], r[3], r[6], r[1], r[4], r[7], r[2], r[5], r[8]}
	}
	rotation = currentTextureMatrixProduct(transpose(product), emitter.world.Rotation)
	delta := NIFVec3{
		X: float32(currentX87Sub(float64(emitter.world.Translation[0]), float64(parent.world.Translation[0]))),
		Y: float32(currentX87Sub(float64(emitter.world.Translation[1]), float64(parent.world.Translation[1]))),
		Z: float32(currentX87Sub(float64(emitter.world.Translation[2]), float64(parent.world.Translation[2]))),
	}
	left := currentTextureMatrixVector(transpose(target.local.Rotation), NIFVec3{target.local.Translation[0], target.local.Translation[1], target.local.Translation[2]})
	right := currentTextureMatrixVector(transpose(product), delta)
	translation = NIFVec3{
		X: float32(currentX87Sub(float64(right.X), float64(left.X))),
		Y: float32(currentX87Sub(float64(right.Y), float64(left.Y))),
		Z: float32(currentX87Sub(float64(right.Z), float64(left.Z))),
	}
	return rotation, translation, nil
}
