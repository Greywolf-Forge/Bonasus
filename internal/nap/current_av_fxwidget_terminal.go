// SPDX-License-Identifier: MIT
package nap

type CurrentFxWidgetTerminalOwner interface {
	FinishFxWidgetRelease(av CurrentAVReference) error
}

type currentFxWidgetTerminal struct {
	owner     CurrentFxWidgetTerminalOwner
	entered   bool
	executing bool
	complete  bool
}

func (r CurrentAVReference) BindFxWidgetTerminal(owner CurrentFxWidgetTerminalOwner) error {
	state, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return err
	}
	if owner == nil || r.node.record.Type != "NiNode" || r.node.origin != nil ||
		state.embeddedStorage || state.references != 0 || state.terminal ||
		state.phase != "constructed" || state.fxWidgetTerminal != nil {
		return unsupportedCurrent("CURRENT FxWidget terminal binding requires its unbound generated raw-ref0 NiNode constructor")
	}
	state.fxWidgetTerminal = &currentFxWidgetTerminal{owner: owner}
	return nil
}

func currentAVFxWidgetTerminalPending(state *currentAVLifetime) bool {
	return state != nil && state.fxWidgetTerminal != nil && state.fxWidgetTerminal.entered && !state.fxWidgetTerminal.complete
}

func finishCurrentAVTerminal(node *plotCurrentAV, state *currentAVLifetime) error {
	if state.fxWidgetTerminal == nil {
		return destroyCurrentAV(node, state)
	}
	call := state.fxWidgetTerminal
	if call.complete {
		return nil
	}
	if !state.terminal || state.references != 0 {
		return unsupportedCurrent("CURRENT FxWidget terminal has not reached the last owner")
	}
	if call.executing {
		return unsupportedCurrent("CURRENT FxWidget deleting owner is already executing")
	}

	if currentAVShadowMaterialPending(node) {
		return unsupportedCurrent("CURRENT AV destructor must finish the pending Unit shadow material call")
	}
	if node.unitProperties != nil && node.unitProperties.copyPending != nil {
		return unsupportedCurrent("CURRENT AV destructor must finish its pending property copy")
	}
	call.entered, call.executing = true, true
	defer func() { call.executing = false }()
	if err := call.owner.FinishFxWidgetRelease(CurrentAVReference{node: node}); err != nil {
		return err
	}
	if !state.retired {
		return unsupportedCurrent("CURRENT FxWidget owner returned before its inherited NiNode terminal")
	}
	call.complete = true
	return nil
}
