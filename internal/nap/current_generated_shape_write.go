// SPDX-License-Identifier: MIT
package nap

import "errors"

func (d *CurrentGeometryData) WriteGeneratedTriShapePositions(visit func([]NIFVec3) error) error {
	if err := d.live(); err != nil {
		return err
	}
	if !d.private || d.sourceRecord != -1 || d.current.kind != "NiTriShapeData" || d.value == nil {
		return unsupportedCurrent("static shape write requires generated physical NiTriShapeData")
	}
	if visit == nil {
		return errors.New("static shape position write has no physical operator")
	}
	v := d.value
	if !v.HasVertices || v.Vertices == nil || len(v.Vertices) < int(v.VertexCount) {
		return unsupportedCurrent("static shape position write lacks the reached physical P allocation")
	}
	if err := d.advanceColorRevision(); err != nil {
		return err
	}
	return d.writeVertices(visit)
}
