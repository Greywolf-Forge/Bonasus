// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentAVLifetime struct {
	radioGroup             *currentRadioGroup
	references             uint32
	terminal               bool
	retired                bool
	phase                  string
	namespace              *CurrentTree
	childIndex             int
	pendingChild           *plotCurrentAV
	sourceBaseDeferred     bool
	collisionKnownNull     bool
	collisionRetainPending bool
	controllerLinked       bool
	embeddedStorage        bool
	fxWidgetTerminal       *currentFxWidgetTerminal
}
type currentEffectLifetime = currentAVLifetime

func initializeCurrentAVLifetime(node *plotCurrentAV) {
	if node.effectLifetime == nil {
		node.effectLifetime = &currentAVLifetime{phase: "constructed", collisionKnownNull: true}
	}
}

func currentAVLifetimeOf(node *plotCurrentAV) (*currentAVLifetime, error) {
	if err := (CurrentAVReference{node: node}).live(); err != nil {
		return nil, err
	}
	if node.effectLifetime == nil {
		return nil, unsupportedCurrent("CURRENT AV has unqualified incoming strong owners")
	}
	return node.effectLifetime, nil
}

func retainCurrentAV(node *plotCurrentAV) error {
	state, err := currentAVLifetimeOf(node)
	if err != nil {
		return err
	}
	if state.terminal {
		return unsupportedCurrent("CURRENT AV retain reached a terminal prefix at %s", state.phase)
	}
	if state.references == math.MaxUint32 {
		return unsupportedCurrent("CURRENT AV DWORD reference count would overflow")
	}
	state.references++
	return nil
}

func releaseCurrentAV(node *plotCurrentAV) error {
	if node != nil && !node.effectSnapshot && node.effectLifetime != nil && node.effectLifetime.retired {
		if currentAVFxWidgetTerminalPending(node.effectLifetime) {
			return finishCurrentAVTerminal(node, node.effectLifetime)
		}
		return nil
	}
	state, err := currentAVLifetimeOf(node)
	if err != nil {
		return err
	}
	if currentAVShadowMaterialPending(node) && (state.terminal || state.references == 1) {
		return unsupportedCurrent("CURRENT AV terminal must finish the pending Unit shadow material call")
	}
	if node.unitProperties != nil && node.unitProperties.copyPending != nil && (state.terminal || state.references == 1) {
		return unsupportedCurrent("CURRENT AV terminal must finish its pending property copy")
	}
	if state.terminal {
		return finishCurrentAVTerminal(node, state)
	}
	if state.references == 0 {
		return unsupportedCurrent("CURRENT AV has no releasable strong reference at %s", state.phase)
	}
	state.references--
	if state.references != 0 {
		return nil
	}
	beginCurrentAVTerminal(node, state)
	return finishCurrentAVTerminal(node, state)
}

func beginCurrentAVTerminal(node *plotCurrentAV, state *currentAVLifetime) {
	state.terminal = true
	if geometry := node.geometry; geometry != nil && geometry.drawGate != nil {

		geometry.drawGate.phase.CompareAndSwap(currentGeometryDrawLive, currentGeometryDrawPending)
	}
	if token := node.effectProvenance; token != nil {

		token.terminal.Store(true)
	}
	if _, effect := dynamicEffectKind(node.record.Type); effect {
		state.phase = "renderer"
	} else {
		state.phase = "typed-destructor"
	}
}

func destroyCurrentAV(node *plotCurrentAV, state *currentAVLifetime) error {
	if currentAVShadowMaterialPending(node) {
		return unsupportedCurrent("CURRENT AV destructor must finish the pending Unit shadow material call")
	}
	if node.unitProperties != nil && node.unitProperties.copyPending != nil {
		return unsupportedCurrent("CURRENT AV destructor must finish its pending property copy")
	}
	if _, effect := dynamicEffectKind(node.record.Type); effect {
		if node.effectIdentity.issuer == nil {
			return unsupportedCurrent("CURRENT DynamicEffect destructor lacks its process issuer")
		}
		return destroyCurrentEffect(node, state)
	}
	if node.particle() {
		return destroyCurrentParticleSystem(node, state)
	}
	if isShaderGeometry(node.record) || node.record.Type == "NiLines" || node.legacyParticle() {
		return destroyCurrentGeometry(node, state)
	}
	if node.record.Type == "NiSwitchNode" {
		return destroyCurrentSwitchNode(node, state)
	}
	if node.record.Type == "NiLODNode" {
		return destroyCurrentLODNode(node, state)
	}
	if node.record.Type == "NiCamera" {

		if state.phase == "typed-destructor" {
			state.phase = "properties"
		}
		return destroyCurrentAVBase(node, state)
	}

	if currentFxWidgetKind(node.record.Type) {
		state.radioGroup = nil
		return destroyCurrentNode(node, state)
	}
	if !currentPlainNodeBody(node.record.Type) && node.record.Type != "NiBillboardNode" {
		return unsupportedCurrent("CURRENT %s terminal release requires its actual typed destructor", node.record.Type)
	}
	return destroyCurrentNode(node, state)
}

func currentAVNamespace(node *plotCurrentAV) *CurrentTree {
	if node.origin != nil {
		return node.origin.tree
	}
	if node.effectLifetime != nil {
		return node.effectLifetime.namespace
	}
	return nil
}

func detachCurrentAVChildAt(node *plotCurrentAV, index int) (*plotCurrentAV, error) {
	return detachCurrentAVChildWithSwitch(node, index, node.switchState)
}

func detachCurrentAVChildWithSwitch(node *plotCurrentAV, index int, sw *currentSwitch) (*plotCurrentAV, error) {
	if currentAVShadowMaterialPending(node) {
		return nil, unsupportedCurrent("CURRENT child removal must finish the pending Unit shadow material call")
	}
	if index < 0 || index >= len(node.children) || node.children[index] < 0 {
		return nil, nil
	}
	tree := currentAVNamespace(node)
	if tree == nil || !tree.valid(node.children[index]) {
		return nil, errors.New("CURRENT Node child slot has no physical namespace")
	}
	child := tree.nodes[node.children[index]]
	if err := retainCurrentAV(child); err != nil {
		return nil, err
	}
	return detachCurrentAVRetainedChildAt(node, index, child, sw)
}

func detachCurrentAVRetainedChildAt(node *plotCurrentAV, index int, child *plotCurrentAV, sw *currentSwitch) (*plotCurrentAV, error) {
	child.parent = -1

	captured, err := currentAVChild(node, node.children[index])
	if err != nil {
		return nil, err
	}
	if captured != nil {
		if err := retainCurrentAV(captured); err != nil {
			return nil, err
		}
	}
	stored, err := currentAVChild(node, node.children[index])
	if err != nil {
		return nil, err
	}
	if stored != nil {
		if err := releaseCurrentAV(stored); err != nil {
			return nil, err
		}
	}
	node.children[index] = -1
	if captured != nil && node.childStorageKnown {
		node.childCount--
	}
	if sw != nil {
		sw.stamps[index] = 0
	}
	if index == len(node.children)-1 {
		node.children = node.children[:index]
		if sw != nil {
			sw.stamps = sw.stamps[:index]
		}
	}
	removedOutput := captured
	if removedOutput != nil {
		if err := retainCurrentAV(removedOutput); err != nil {
			return nil, err
		}
	}
	if captured != nil {
		if err := releaseCurrentAV(captured); err != nil {
			return nil, err
		}
	}

	if removedOutput != nil {
		if err := releaseCurrentAV(removedOutput); err != nil {
			return nil, err
		}
	}
	output := child
	if err := retainCurrentAV(output); err != nil {
		return nil, err
	}
	if err := releaseCurrentAV(child); err != nil {
		return nil, err
	}
	return output, nil
}

func destroyCurrentNode(node *plotCurrentAV, state *currentAVLifetime) error {
	if state.phase == "typed-destructor" {
		state.phase = "node-effects"
	}

	if state.phase == "node-effects" {
		if len(node.capturedLights) != 0 {
			return unsupportedCurrent("CURRENT Node terminal captured effect list is not a live pointer list")
		}
		if err := clearCurrentNodeEffectLinks(node, func(ref CurrentEffectReference) error {
			if ref.node == nil || ref.observation != nil {
				return unsupportedCurrent("CURRENT Node terminal effect pointer is not physical")
			}
			return detachCurrentEffectTarget(ref, node)
		}); err != nil {
			return err
		}
		state.phase = "node-children"
	}
	if state.phase == "node-children" {
		if state.pendingChild != nil {
			if err := releaseCurrentAV(state.pendingChild); err != nil {
				return err
			}
			state.pendingChild = nil
			state.childIndex++
		}
		for state.childIndex < len(node.children) {
			child, err := detachCurrentAVChildWithSwitch(node, state.childIndex, nil)
			if err != nil {
				return err
			}
			if child != nil {
				state.pendingChild = child
				if err := releaseCurrentAV(child); err != nil {
					return err
				}
				state.pendingChild = nil
			}
			state.childIndex++
		}

		state.phase = "properties"
	}
	return destroyCurrentAVBase(node, state)
}

func destroyCurrentAVBase(node *plotCurrentAV, state *currentAVLifetime) error {
	if state.phase == "properties" {
		if err := releaseCurrentAVProperties(node); err != nil {
			return err
		}
		state.phase = "collision"
	}
	if state.phase == "collision" {

		if err := finishCurrentAVCollisionRetain(node); err != nil {
			return err
		}
		if node.collision != nil {
			if err := node.collision.release(); err != nil {
				return err
			}
		} else if !state.collisionKnownNull {
			return unsupportedCurrent("CURRENT AV terminal collision owner at AV+A8 is not qualified")
		}
		state.phase = "name"
	}
	if state.phase == "name" {
		if err := node.replacePhysicalName(currentNameLiteral("", false)); err != nil {
			return err
		}
		state.phase = "extra-data"
	}
	if state.phase == "extra-data" {
		if err := node.extras.releasePhysical(); err != nil {
			return err
		}
		state.phase = "controller"
	}
	if state.phase == "controller" {
		if node.controller != nil {
			if !state.controllerLinked {
				return unsupportedCurrent("CURRENT ObjectNET controller head has no qualified owning store")
			}
			if err := node.controller.release(); err != nil {
				return err
			}
			state.phase, state.retired = "retired", true
			return nil
		}

		for _, field := range node.record.References {
			if !state.sourceBaseDeferred && field.Value >= 0 && ((field.Role == "controller" && !state.controllerLinked) || (field.Role == "extra-next" && !node.extras.physical)) {
				return unsupportedCurrent("CURRENT AV terminal %s owner is not qualified", field.Role)
			}
		}
		state.phase, state.retired = "retired", true
	}
	return nil
}
