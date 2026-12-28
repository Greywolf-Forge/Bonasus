// SPDX-License-Identifier: MIT
package nap

func (s *PlotMetadata) ClearForPlotRebuild() {
	if s == nil {
		return
	}
	clear(s.aligned)
	s.aligned = nil
	for i := range s.contours {
		if geometry := s.contours[i].PlotContourGeometry; geometry != nil {
			geometry.RelativeZ = nil
		}
		s.contours[i] = PlotContourRegistration{}
	}
	s.contours = nil
	s.cuts = nil
}
