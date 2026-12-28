package gfc

type controlSecondaryState struct {
	region0, region1C, region38 controlRegion
}

type controlSecondaryStateStorage interface {
	FreeSecondaryState(*controlSecondaryState)
}

func (s *controlSecondaryState) disposeRegions(mem controlRegionStorage) {
	s.region38.disposeStorage(mem)
	s.region1C.disposeStorage(mem)
	s.region0.disposeStorage(mem)
}

func clearControlSecondaryState(regionMem controlRegionStorage, outerMem controlSecondaryStateStorage, field **controlSecondaryState) {
	captured := *field
	if captured == nil {
		return
	}
	captured.disposeRegions(regionMem)
	outerMem.FreeSecondaryState(captured)
	*field = nil
}
