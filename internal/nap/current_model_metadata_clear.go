// SPDX-License-Identifier: MIT
package nap

func (m *CurrentModelMetadata) ClearCutTrees() {
	if m != nil {
		m.state.cuts = nil
	}
}

func (m *CurrentModelMetadata) ClearContourGeometry() {
	if m == nil {
		return
	}
	for i := range m.state.contours {
		if geometry := m.state.contours[i].PlotContourGeometry; geometry != nil {
			geometry.RelativeZ = nil
		}
		m.state.contours[i] = PlotContourRegistration{}
	}
	m.state.contours = nil
}

func (m *CurrentModelMetadata) ClearNodes() {
	if m != nil {
		clear(m.state.aligned)
		m.state.aligned = nil
	}
}
