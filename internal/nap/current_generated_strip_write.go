// SPDX-License-Identifier: MIT
package nap

import "errors"

func (d *CurrentGeometryData) WriteGeneratedTriStripPositions(visit func([]NIFVec3) error) error {
	if err := d.live(); err != nil {
		return err
	}
	if !d.private || d.sourceRecord != -1 || d.current.kind != "NiTriStripsData" || d.value == nil {
		return unsupportedCurrent("static strip write requires generated physical NiTriStripsData")
	}
	if visit == nil {
		return errors.New("static strip position write has no physical operator")
	}
	v := d.value
	if !v.HasVertices || v.Vertices == nil || len(v.Vertices) < int(v.VertexCount) {
		return unsupportedCurrent("static strip position write lacks the reached physical P allocation")
	}
	if err := d.advanceColorRevision(); err != nil {
		return err
	}
	return d.writeVertices(visit)
}
