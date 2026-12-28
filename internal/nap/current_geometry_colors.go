// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"
)

func (d *CurrentGeometryData) MaskConsistency(keep, set uint16) error {
	if err := d.live(); err != nil {
		return err
	}
	d.maskConsistency(keep, set)
	return nil
}

func (d *CurrentGeometryData) InitializeVertexColorsZero() error {
	if err := d.live(); err != nil {
		return err
	}
	if !d.private || d.sourceRecord != -1 || d.value == nil {
		return unsupportedCurrent("zero Color initialization requires generated physical Data")
	}
	count := int(d.value.VertexCount)
	if err := d.advanceColorRevision(); err != nil {
		return err
	}
	if d.value.VertexColors == nil {
		d.value.VertexColors = make([]NIFVec4, count)
		d.current.buffers |= geometryColors
	} else if len(d.value.VertexColors) < count {
		return errors.New("generated Color buffer is shorter than its physical count")
	}
	clear(d.value.VertexColors[:count])
	d.value.HasVertexColors = true
	d.modified |= currentGeometryColors
	return nil
}

func (d *CurrentGeometryData) WriteVertexColors(visit func([]NIFVec4) error) error {
	if err := d.live(); err != nil {
		return err
	}
	if visit == nil || d.value == nil {
		return errors.New("Color write has no physical operator")
	}
	count := int(d.value.VertexCount)
	if !d.value.HasVertexColors || d.value.VertexColors == nil || len(d.value.VertexColors) < count {
		return unsupportedCurrent("Color write lacks the reached physical Color allocation")
	}
	if err := d.advanceColorRevision(); err != nil {
		return err
	}
	if !d.private && d.modified&currentGeometryColors == 0 {
		d.value.VertexColors = slices.Clone(d.value.VertexColors)
	}
	d.modified |= currentGeometryColors
	if err := visit(d.value.VertexColors[:count]); err != nil {
		return err
	}
	d.orConsistency(4)
	return nil
}

func (d *CurrentGeometryData) advanceColorRevision() error {
	d.lockRendererData()
	defer d.unlockRendererData()
	if d.colorRevision == math.MaxUint64 {
		return errors.New("Color transport revision overflow")
	}
	d.colorRevision++
	return nil
}

func (b CurrentGeometryDataDrawBorrow) AcknowledgeVertexColors(revision uint64) (bool, error) {
	if b.data == nil {
		return false, b.Admit()
	}
	d := b.data
	d.lockRendererData()
	defer d.unlockRendererData()
	if err := b.Admit(); err != nil {
		return false, err
	}
	if !d.private || d.sourceRecord != -1 {
		return false, unsupportedCurrent("Color completion requires its generated physical Data")
	}
	if revision != d.colorRevision {
		return false, nil
	}
	d.value.ConsistencyType &^= 4
	return true, nil
}
