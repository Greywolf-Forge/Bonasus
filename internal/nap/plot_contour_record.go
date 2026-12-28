// SPDX-License-Identifier: MIT
package nap

func currentPlotContourInitializer(initialize func(CurrentContourRecordInitialization) error) func(*CurrentContourRecordState) error {
	if initialize == nil {
		return nil
	}
	return func(record *CurrentContourRecordState) error {
		return initializeCurrentContourRecord(record, initialize)
	}
}

func (s *PlotMetadata) ContourRecordState(g *PlotContourGeometry) (state CurrentContourRecordState, present bool, err error) {
	if s == nil || s.phase != plotGeometryPrepared || !s.deform.active || s.deform.geometry != g {
		return state, false, unsupportedCurrent("Plot contour record requires its active initial Deform callback")
	}
	if _, _, err := s.physicalContourRow(s.deform.index); err != nil {
		return state, false, err
	}
	row := &s.contours[s.deform.index]
	if row.PlotContourGeometry != g {
		return state, false, unsupportedCurrent("Plot contour record received another registered geometry")
	}
	if row.contourRecord == nil {
		return state, false, nil
	}
	return *row.contourRecord, true, nil
}
