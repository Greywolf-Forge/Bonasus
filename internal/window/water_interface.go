//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/presentation"
	"errors"
)

func (b *WorldBackdrop) RequireInterfaceOnlyWater(l *Land, pub *presentation.UnitFramePublication) error {
	if b == nil || l == nil || l.fullWater == nil || pub == nil || !pub.Frame.RenderInterfaceOnly || pub.Frame.CaptureWorld ||
		pub.Reflection != nil || pub.Refraction != nil || pub.Water == nil || pub.WaterSunDiffuse == nil || l.appliedUnits.publication != pub ||
		l.unitFrameIncarnation != pub.Frame.Incarnation || l.unitFrameOrdinal != pub.Frame.Ordinal {
		return errors.New("interface-only Water lacks its exact applied frame without spatial selection")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	if l.window.mappedLand != l || l.root == nil || b.capture.waiting() || b.capture.armed {
		return errors.New("interface-only Water still has an outstanding world target")
	}
	s := scene{w: l.window}
	if b.source != nil {

		if b.incarnation != pub.Frame.Incarnation || b.port == nil || !b.capture.complete || s.integer(b.port, "get_update_mode") != 1 {
			return errors.New("interface-only Water requires a completed one-shot backdrop")
		}
		if b.source == l {
			return s.err
		}
	}
	if s.integer(l.root, "is_visible") != 0 {
		return errors.New("interface-only Water found a visible landscape")
	}
	return s.err
}
