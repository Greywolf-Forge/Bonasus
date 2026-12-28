//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
)

func waterCaptureColors(mirror, below string) ([2]uint32, error) {
	if mirror != fxcontract.CaptureReflection || below != fxcontract.CaptureRefraction {
		return [2]uint32{}, errors.New("Water clear requires the ordered reflection/refraction pair")
	}
	return [2]uint32{0x00ffffff, 0x00000000}, nil
}

func (p *currentWaterColdPair) recordSelectedRoles(w *Window, pub *presentation.UnitFramePublication, targets *[2]waterTarget) (out [2]sourceNormal7Production, err error) {
	if err = p.admit(w, pub, targets); err != nil {
		return out, err
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return out, err
	}
	colors, err := waterCaptureColors(p.packets[0].selection.Role, p.packets[1].selection.Role)
	if err != nil {
		return out, err
	}
	frame := r.frame
	for i := range p.packets {
		packet := &p.packets[i]
		target := packet.target
		ref := sourceRendererGroupReference{kind: sourceRendererPrivateImageGroup, window: packet.group.window, group: target.initial.group, texture: packet.group.image, renderTarget: packet.group.target}
		hold := packet.hold

		out[i], err = r.executeSourceNormal7(sourceRendererColorTarget{reference: ref, owner: target, normal7Color: &colors[i]}, packet.operations, &packet.hold)
		if err != nil {
			return out, fmt.Errorf("Water %s scoped mode7: %w", packet.selection.Role, err)
		}
		v := &out[i]
		if v.clear.packedARGB != colors[i] || !v.completed || !v.end.endCompleted ||
			v.window != w || v.renderer != r || v.frame != frame || r.frame != frame ||
			v.token != frame.token || v.nonce != frame.nonce || v.progress != p.progress ||
			v.reference != ref || v.targetOwner != target ||
			packet.hold != nil || r.currentHold != hold || hold == nil || hold.released ||
			r.currentGroup != ref || r.groupActive || !r.groupKnown || r.normal7 != nil {
			return out, errors.New("Water mode7 lost its exact frame, target or transferred hold")
		}
	}
	return out, nil
}
