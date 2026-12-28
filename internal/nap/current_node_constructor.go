// SPDX-License-Identifier: MIT
package nap

func initializeCurrentNodeConstructor(node *plotCurrentAV, issuer *EffectIssuer, capacity uint16) error {
	if node == nil || node.record == nil || node.effectLifetime != nil || node.effectSnapshot ||
		node.childStorageKnown || len(node.children) != 0 || node.unitProperties != nil ||
		node.extras.physical || node.nameOwner != (currentNameOwner{}) {
		return unsupportedCurrent("fresh Node constructor requires its untouched AV header")
	}
	initializeCurrentAVLifetime(node)
	node.nameOwner = currentNameOwner{manager: issuer.currentNames()}
	node.extras = currentExtraList{physical: true}
	node.unitProperties = &currentUnitProperties{physical: true}
	if err := initializeCurrentAVChildren(node, int(capacity), 1); err != nil {
		return err
	}
	node.effectLinks, node.effectLinksObserved = currentEmptyNodeEffects, true
	return nil
}

func newCurrentPlainNode(issuer *EffectIssuer) (*plotCurrentAV, error) {
	if issuer == nil {
		return nil, unsupportedCurrent("physical Node constructor requires its process issuer")
	}
	node := newCurrentAV(issuer.ConstructionProfile())
	node.record = &NIFRecordRange{Type: "NiNode"}
	node.source, node.occurrence = -1, -1
	if err := initializeCurrentNodeConstructor(node, issuer, 0); err != nil {
		return node, err
	}
	node.unitProperties.linked = true
	return node, nil
}
