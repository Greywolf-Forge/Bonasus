package formation

type UnitJournalObservation struct {
	Ordinal                                uint64
	Op                                     UnitOperation
	Serial, Generation, PreviousGeneration uint64
	Current                                bool
	Members                                int
	Mission                                *UnitMissionObservation `json:",omitempty"`
}

func observeUnitJournalEvent(at uint64, event UnitEvent) UnitJournalObservation {
	row := UnitJournalObservation{
		Ordinal: at, Op: event.Op, Serial: event.Serial,
		Generation: event.Generation, PreviousGeneration: event.PreviousGeneration,
		Current: event.Current, Members: event.Members,
	}
	if event.Mission != nil {
		mission := *event.Mission
		if mission.Definition != nil {
			definition := mission.Definition.Clone()
			mission.Definition = &definition
		}
		row.Mission = &mission
	}
	return row
}
