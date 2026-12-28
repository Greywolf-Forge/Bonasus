// SPDX-License-Identifier: MIT
package nap

type currentActorSelectStores struct {
	desiredReached, dirtyReached bool
	desired                      uint16
	registrations                []*currentEventRegistration
	blends                       map[*currentBlend]bool
	controllers                  map[*currentTimeController]bool
	selective                    map[*plotCurrentAV]uint16
}

func newCurrentActorSelectStores() *currentActorSelectStores {
	return &currentActorSelectStores{
		blends: make(map[*currentBlend]bool), controllers: make(map[*currentTimeController]bool),
		selective: make(map[*plotCurrentAV]uint16),
	}
}

func (a *CurrentActor) recordSelectDesired(id uint16) {
	if a != nil && a.selectStores != nil {
		a.selectStores.desiredReached, a.selectStores.desired = true, id
	}
}

func (a *CurrentActor) recordSelectDirty() {
	if a != nil && a.selectStores != nil {
		a.selectStores.dirtyReached = true
	}
}

func (a *CurrentActor) recordSelectRegistration(registration *currentEventRegistration) {
	if a != nil && a.selectStores != nil {
		a.selectStores.registrations = append(a.selectStores.registrations, registration)
		a.selectStores.dirtyReached = true
	}
}

func (a *CurrentActor) recordSelectBlend(blend *currentBlend) {
	if a != nil && a.selectStores != nil {
		a.selectStores.blends[blend] = true
	}
}

func (a *CurrentActor) recordSelectController(controller *currentTimeController) {
	if a != nil && a.selectStores != nil {
		a.selectStores.controllers[controller] = true
	}
}

func (a *CurrentActor) recordSelectSelective(node *plotCurrentAV, value uint16) {
	if a != nil && a.selectStores != nil {
		a.selectStores.selective[node] = value & 0x1e
	}
}
