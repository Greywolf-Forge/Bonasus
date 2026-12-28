// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) DeleteUnowned() error {
	n := r.node
	if n == nil || n.record == nil || n.replaced || n.effectSnapshot || n.effectLifetime == nil {
		return unsupportedCurrent("CURRENT AV raw deletion requires its actual physical constructor")
	}
	state := n.effectLifetime
	if state.embeddedStorage {
		return unsupportedCurrent("CURRENT AV embedded storage requires its owner's direct Destroy")
	}
	if state.references != 0 {
		return unsupportedCurrent("CURRENT AV raw deletion requires ref0, got %d", state.references)
	}
	if state.retired {
		return nil
	}
	if !state.terminal {
		if currentAVShadowMaterialPending(n) {
			return unsupportedCurrent("CURRENT AV terminal must finish the pending Unit shadow material call")
		}
		if n.unitProperties != nil && n.unitProperties.copyPending != nil {
			return unsupportedCurrent("CURRENT AV terminal must finish its pending property copy")
		}
		beginCurrentAVTerminal(n, state)
	}
	return destroyCurrentAV(n, state)
}
