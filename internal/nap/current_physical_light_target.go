// SPDX-License-Identifier: MIT
package nap

func (i *CurrentImport) physicalLightTarget(c *currentTimeController, family string) (*CurrentLightState, error) {
	target := c.target
	if target == nil && c.propertyTarget == nil {
		return nil, nil
	}
	if target == nil || c.propertyTarget != nil || target.record == nil || target.origin == nil ||
		target.origin.tree != i.tree {
		return nil, unsupportedCurrent("physical %s reached a foreign AV target", family)
	}
	if c.life.snapshot {
		if !target.effectSnapshot || target.effectLifetime != nil {
			return nil, unsupportedCurrent("snapshot %s reached a native AV target", family)
		}
	} else if target.effectSnapshot || target.effectLifetime == nil ||
		target.effectLifetime.terminal || target.effectLifetime.retired {
		return nil, unsupportedCurrent("physical %s reached a detached or retired AV target", family)
	}
	switch target.record.Type {
	case "NiAmbientLight", "NiDirectionalLight", "NiPointLight", "NiSpotLight":
	default:
		return nil, unsupportedCurrent("physical %s target is not a NiLight", family)
	}

	member := false
	for _, node := range i.tree.nodes {
		if node == target {
			member = true
			break
		}
	}
	value := target.origin.lightValues[int32(target.source)]
	if !member || value == nil {
		return nil, unsupportedCurrent("physical %s target lost its retained light payload", family)
	}
	return value, nil
}
