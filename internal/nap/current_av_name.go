// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) PhysicalName() (string, bool, error) {
	if err := r.live(); err != nil {
		return "", false, err
	}
	return r.node.nameOwner.physicalValue(r.node.namePresent)
}

func (n *plotCurrentAV) replacePhysicalName(input currentNameInput) error {
	if n == nil || n.record == nil || n.effectSnapshot {
		return unsupportedCurrent("ObjectNET name has no physical receiver")
	}
	if _, _, err := n.nameOwner.physicalValue(n.namePresent); err != nil {
		return err
	}
	if err := n.nameOwner.manager.replace(&n.nameOwner, input); err != nil {
		return err
	}
	value, present, err := n.nameOwner.value()
	if err != nil {
		return err
	}
	if n.record.Name != value {
		record := *n.record
		record.Name = value
		n.record = &record
	}
	n.namePresent = present
	return nil
}
