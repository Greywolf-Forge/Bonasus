//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"
	"math"
	"strings"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/silvestris"
)

type waterGroundVersion struct{ identity byte }

type waterGroundInputs struct {
	position, scale vec3
	yaw             float32
	clip            currentSourcePrimitiveClip
	half, fog       bool
	mapping         bool
	baseRows        [2]vec3
	opacity         float32
	uv              [2][4]float32
}

func (p *spatialPart) invalidateWaterGround() {
	if p.groundVersion != nil {
		p.groundVersion = new(waterGroundVersion)
	}
}

func waterGroundPlacement(size image.Point, plot float32) (vec3, vec3, error) {
	x, z := -float32(size.X)*.5*plot, -float32(size.Y)*.5*plot
	if size.X <= 0 || size.Y <= 0 || !(plot > 0) || math.IsInf(float64(x), 0) || math.IsInf(float64(z), 0) {
		return vec3{}, vec3{}, errors.New("Water ground has no finite applied map space")
	}
	return vec3{x, 0, z}, vec3{plot, plot, plot}, nil
}

func (t *waterTarget) trimGround(w *Window, keep int) error {
	if keep < 0 || keep > len(t.ground) || len(t.ground) > 0 && t.scene.owner != w {
		return errors.New("Water diffuse lost the target owner")
	}
	for len(t.ground) > keep {
		i := len(t.ground) - 1
		done := false
		err := w.withNativeCall(func() { w.releaseCurrentPart(&t.ground[i]); done = true })
		if done {
			t.ground = t.ground[:i]
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *Land) lowerWaterDiffuse(packet *currentWaterRolePacket, c currentDrawContext) error {
	pub, selection, target := packet.publication, packet.selection, packet.target
	if pub == nil || selection == nil || selection != pub.Refraction || selection.Role != fxcontract.CaptureRefraction ||
		selection.View.Camera != pub.Frame.Camera || l.mapped == nil || l.mapped.frame == nil || *l.mapped.frame != pub.Frame.Camera ||
		c.window != l.window || c.target != target.scene.borrow || c.sourceClip == nil || c.sourceClip.plane != selection.View.ClipPlane {
		return errors.New("Water diffuse requires the same applied refraction view")
	}
	if err := c.check(); err != nil {
		return err
	}
	if len(packet.imageRanges) != len(selection.Images) {
		return errors.New("Water diffuse lost its reached image ranges")
	}
	for i := range packet.imageRanges {
		packet.imageRanges[i].groundOrder.ordinary = l.source.TerrainBodyClass(2) == 2
	}
	emit := func(image int, src *spatialPart, pos, scale vec3) error {
		if err := packet.appendWaterDiffuse(c, src, pos, scale); err != nil {
			return err
		}
		packet.imageRanges[image].diffuse++
		return nil
	}

	var shifted []waterDiffuseOccurrence
	err := l.visitWaterDiffuse(pub, selection, func(image int, src *spatialPart, pos, scale vec3) error {
		i := len(packet.diffuse)
		if shifted == nil && (!silvestris.X2() || i >= len(target.ground) ||
			target.ground[i].groundVersion == src.groundVersion) {
			return emit(image, src, pos, scale)
		}
		shifted = append(shifted, waterDiffuseOccurrence{image, src, pos, scale})
		return nil
	})
	if len(shifted) != 0 {
		target.alignWaterGround(len(packet.diffuse), shifted)
		for _, v := range shifted {
			if e := emit(v.image, v.src, v.pos, v.scale); e != nil {
				return e
			}
		}
	}
	if err != nil {
		return err
	}
	if err := l.lowerWaterHalfTiles(packet, c); err != nil {
		return err
	}
	return target.trimGround(l.window, len(packet.diffuse)+len(packet.halfTiles))
}

type waterDiffuseOccurrence struct {
	image      int
	src        *spatialPart
	pos, scale vec3
}

func (t *waterTarget) alignWaterGround(first int, next []waterDiffuseOccurrence) {

	if extra := first + len(next) - len(t.ground); extra > 0 {
		t.ground = append(t.ground, make([]spatialPart, extra)...)
	}
	slots := t.ground[first:]
	type key struct {
		version  *waterGroundVersion
		position vec3
	}
	wanted := make(map[key]int, len(next))
	for i, v := range next {
		if token := v.src.groundVersion; token != nil {
			wanted[key{token, v.pos}] = i
		}
	}
	for i := range slots {
		for {
			old := &slots[i]
			if old.groundVersion == nil || old.groundApplied == nil || old.groundApplied.half {
				break
			}
			k := key{old.groundVersion, old.groundApplied.position}
			j, ok := wanted[k]
			if !ok {
				break
			}
			delete(wanted, k)
			if i == j {
				break
			}
			slots[i], slots[j] = slots[j], slots[i]
		}
	}
}

func (packet *currentWaterRolePacket) appendWaterDiffuse(c currentDrawContext, src *spatialPart, pos, scale vec3) error {
	if len(packet.halfTiles) > 0 {
		return errors.New("Water diffuse cannot overwrite the HalfTile range")
	}
	return packet.appendWaterGround(c, src, pos, scale, 0, false)
}

func (packet *currentWaterRolePacket) appendWaterGround(c currentDrawContext, src *spatialPart, pos, scale vec3, yaw float32, half bool) error {
	w, t := c.window, packet.target
	if c.sourceClip == nil || t == nil || t.scene.borrow != c.target || c.target.profile != sourceDisplayMIXTypedADD || !c.target.domain || c.space.kind != currentDrawSourceWorld {
		return errors.New("Water diffuse lost the actual clipped target")
	}
	if err := c.checkOperands(); err != nil {
		return err
	}
	if src == nil || src.mesh == nil || src.node == nil || src.material == nil || !strings.Contains(src.currentColorCode, "varying float source_primitive_clip_distance;") {
		return errors.New("Water diffuse requires a clipped canonical landscape material")
	}
	i := len(packet.diffuse) + len(packet.halfTiles)
	if i == len(t.ground) {
		t.ground = append(t.ground, spatialPart{})
	}
	dst := &t.ground[i]
	s := scene{w: w}

	if dst.node == nil {
		if err := c.check(); err != nil {
			return err
		}
		dst.node = s.add(c.parent, "MeshInstance3D")
		if s.err != nil {
			return s.err
		}
		if _, err := w.prepareSpatialPartTarget(dst, c.target); err != nil {
			return err
		}
	} else {
		if dst.displayTarget != c.target || dst.mesh != nil {
			return errors.New("Water diffuse slot changed its physical owner")
		}
		parent, err := w.checkSpatialPartTarget(dst, dst.displayPending)
		if err != nil {
			return err
		}
		if parent != c.parent {
			return errors.New("Water diffuse slot changed its retained parent")
		}
	}

	reuse := src.groundVersion != nil && dst.groundVersion == src.groundVersion
	visible, retained := false, false
	if reuse {
		var err error
		if visible, retained, err = w.validateGroundPass(src, dst); err != nil {
			return err
		}
	} else {
		dst.groundVersion = nil
		if err := w.copySpatialMaterialPass(src, dst, c.parent); err != nil {
			return err
		}
	}
	if dst.material == nil || dst.material == src.material {
		return errors.New("Water diffuse aliases its ordinary writer")
	}
	inputs := waterGroundInputs{position: pos, scale: scale, yaw: yaw, clip: *c.sourceClip, half: half}
	var binding *currentProjectedTextureBinding
	if half {
		var err error

		if m := src.mapping; m != nil {
			if !m.initialized {
				return errors.New("HalfTile has no applied BASE transform")
			}
			if m.retained {
				for i := range inputs.baseRows {
					row := m.rows[3*i : 3*i+3]
					inputs.baseRows[i] = vec3{math.Float32frombits(row[0]), math.Float32frombits(row[1]), math.Float32frombits(row[2])}
				}
			} else {
				inputs.baseRows[0], inputs.baseRows[1], err = uvRows(m.transform)
				if err != nil {
					return err
				}
			}
			inputs.mapping = true
		}
		inputs.opacity = src.alpha
		binding, err = waterHalfFog(c.space, src)
		if err != nil {
			return err
		}
		if binding != nil {
			inputs.fog = true
			inputs.uv = binding.uv
		}
	}
	if !reuse || dst.groundApplied == nil || *dst.groundApplied != inputs {

		retained = false
		dst.groundVersion = nil
		s.set(dst.node, "set_position", pos)
		s.set(dst.node, "set_scale", scale)
		s.set(dst.node, "set_rotation", vec3{0, yaw, 0})
		if half {
			if inputs.mapping {
				s.set(dst.material, "set_shader_parameter", "source_uv_x", inputs.baseRows[0])
				s.set(dst.material, "set_shader_parameter", "source_uv_y", inputs.baseRows[1])
			}
			if strings.Contains(src.currentColorCode, "uniform float opacity=") {
				s.set(dst.material, "set_shader_parameter", "opacity", float64(inputs.opacity))
			}
			if err := publishWaterHalfFog(&s, dst, binding); err != nil {
				return err
			}
		}
		c.sourceClip.publish(&s, dst)
	}
	if !visible {
		s.set(dst.node, "set_visible", true)
	}
	if s.err != nil {
		return s.err
	}
	dst.visible = true

	if retained && !half {
		dst.sourceDraw.stencil = [11]uint32{}
		if w.measureAssets {
			w.unitDrawWork.SourceNativeCompletedParts++
		}
	} else if err := w.freezeCurrentSourcePart(dst, [11]uint32{}, true); err != nil {
		return err
	}
	if dst.groundApplied == nil {
		dst.groundApplied = new(waterGroundInputs)
	}
	*dst.groundApplied = inputs
	dst.groundVersion = src.groundVersion
	if half {
		packet.halfTiles = append(packet.halfTiles, dst.sourceDraw)
	} else {
		packet.diffuse = append(packet.diffuse, dst.sourceDraw)
	}
	return nil
}
