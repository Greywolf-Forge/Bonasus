// SPDX-License-Identifier: MIT
package nap

func destroyCurrentSwitchNode(node *plotCurrentAV, state *currentAVLifetime) error {
	if node.switchState == nil {
		return unsupportedCurrent("CURRENT Switch terminal lacks its constructed derived storage")
	}
	if state.phase == "typed-destructor" {
		state.phase = "switch-storage"
	}
	if state.phase == "switch-storage" {

		node.switchState.stamps = nil

		state.phase = "node-effects"
	}
	return destroyCurrentNode(node, state)
}
