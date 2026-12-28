// SPDX-License-Identifier: MIT
package nap

func (a *CurrentActor) Destroy() error {
	if a == nil || a.retired {
		return nil
	}
	if a.physicalCtorPhase == 0 && (a.currentActorManager == nil || !a.origin.physicalSource) {
		return unsupportedCurrent("Actor terminal requires the physical SOURCE/native ownership contract")
	}
	if a.physicalCtorPhase != 0 && (a.physicalCtorPhase != 3 || a.physicalKFM.pendingRetain) {
		return unsupportedCurrent("Actor terminal cannot unwind an interrupted +08 constructor retain")
	}
	if !a.terminal {

		m := a.currentActorManager
		if a.physicalRebind != nil || m != nil && (m.pendingAdd != nil || m.pendingRemove != nil || !m.constructTemp.value.isNull()) {
			return unsupportedCurrent("Actor terminal retains an unfinished physical caller frame; resume it before Destroy")
		}
		a.terminal = true
	}
	if a.terminalPhase == 0 {

		a.registrations = nil
		a.events = nil
		a.chainIDs, a.chainWaits = nil, nil
		a.additionalSequences = nil
		a.loaded = currentLoadedSequences{}
		a.terminalPhase = 1
	}
	if a.terminalPhase == 1 {
		if err := a.physicalReference.controller.release(); err != nil {
			return err
		}
		a.terminalPhase = 2
	}
	if a.terminalPhase == 2 {
		if err := a.physicalManager.controller.release(); err != nil {
			return err
		}
		a.terminalPhase = 3
	}
	if a.terminalPhase == 3 {

		if a.physicalBody.node != nil {
			if err := releaseCurrentAV(a.physicalBody.node); err != nil {
				return err
			}
		}
		a.terminalPhase = 4
	}
	if a.terminalPhase == 4 && a.physicalCtorPhase != 0 {

		if err := a.physicalKFM.releaseMember(); err != nil {
			return err
		}
		a.terminalPhase = 5
	}
	a.retired = true
	return nil
}
