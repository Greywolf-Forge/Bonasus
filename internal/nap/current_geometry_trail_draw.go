// SPDX-License-Identifier: MIT
package nap

func (b CurrentGeometryDataDrawBorrow) admitTrailStreams() error {
	if err := b.Admit(); err != nil {
		return err
	}
	d := b.data
	if !d.private || d.sourceRecord != -1 || d.current.kind != "NiTriShapeData" || d.value == nil {
		return unsupportedCurrent("trail renderer requires its private physical triangle Data")
	}
	v := d.value
	n := int(v.VertexCount)
	if n == 0 || !v.HasVertices || len(v.Vertices) < n || v.HasNormals || v.Normals != nil ||
		!v.HasVertexColors || len(v.VertexColors) < n || v.DataFlags&0x3f != 1 || v.DataFlags&0xf000 != 0 ||
		len(v.UVSets) != 1 || len(v.UVSets[0]) < n {
		return unsupportedCurrent("trail renderer lost its physical P/COLOR0/UV0 and NULL normals")
	}
	return nil
}

func (b CurrentGeometryDataDrawBorrow) BeginTrailType2() error {
	if b.data == nil {
		return b.Admit()
	}
	d := b.data
	d.lockRendererData()
	defer d.unlockRendererData()
	if err := b.admitTrailStreams(); err != nil {
		return err
	}
	if d.resident != nil {
		return unsupportedCurrent("trail cold header already has Data+3C")
	}
	d.value.ConsistencyType = (d.value.ConsistencyType & 0x0fff) | 0x8000
	return nil
}

func (b CurrentGeometryDataDrawBorrow) FinishTrailType2Attach(resident GeometryResident) error {
	if b.data == nil {
		return b.Admit()
	}
	d := b.data
	d.lockRendererData()
	defer d.unlockRendererData()
	if err := b.admitTrailStreams(); err != nil {
		return err
	}
	if resident == nil || d.resident != resident || !d.current.rendererType2 {
		return unsupportedCurrent("trail dirty prefix lacks its reached Type2 descriptor")
	}
	d.value.ConsistencyType |= 0x0fff
	return nil
}

func (b CurrentGeometryDataDrawBorrow) AcknowledgeTrailStreams(revision uint64) (bool, error) {
	if b.data == nil {
		return false, b.Admit()
	}
	d := b.data
	d.lockRendererData()
	defer d.unlockRendererData()
	if err := b.admitTrailStreams(); err != nil {
		return false, err
	}
	if d.resident == nil || !d.current.rendererType2 {
		return false, unsupportedCurrent("trail completion lacks its reached Type2 descriptor")
	}
	if revision != d.colorRevision {
		return false, nil
	}
	d.value.ConsistencyType &= 0xf000
	return true, nil
}
