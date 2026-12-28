// SPDX-License-Identifier: MIT
package nap

import "errors"

func (c *nativeInlineCopy) processObjectNET(key any, extras *currentExtraList, head *currentTimeController) error {
	c.processed[key] = true
	for n := 0; n < len(extras.slots); n++ {
		value := extras.slots[n]
		if value == nil {
			return unsupportedCurrent("native ObjectNET Process reached NULL ExtraData")
		}

		if extras.physical && value.current == nil {
			return unsupportedCurrent("native ExtraData Process lacks its physical source")
		}
		c.processed[value] = true
	}
	if head != nil {
		return c.processController(head)
	}
	return nil
}

func (c *nativeInlineCopy) processAV(source *plotCurrentAV) error {
	if source == nil {
		return errors.New("native AV Process has no source")
	}
	if err := c.processObjectNET(source, &source.extras, source.controller); err != nil {
		return err
	}
	if source.unitProperties != nil {
		for _, ref := range source.unitProperties.local {
			property := ref.physicalProperty()
			if property == nil {
				if source.unitProperties.physical && ref != (currentUnitPropertyRef{}) {
					return unsupportedCurrent("native property Process reached an unknown payload")
				}
				continue
			}
			if c.processed[property] {
				continue
			}
			if c.properties[property] == nil {
				return unsupportedCurrent("native property Process has no reached copy")
			}
			if err := c.processObjectNET(property, &property.extras, property.controller); err != nil {
				return err
			}
		}
	}
	if source.collision != nil {
		if err := source.collision.physical(); err != nil {
			return err
		}
		if c.collisionCopies[source.collision] == nil {
			return unsupportedCurrent("native collision Process has no reached copy")
		}
		c.processed[source.collision] = true
	}
	return nil
}

func (c *nativeInlineCopy) processController(source *currentTimeController) error {
	if source == nil {
		return nil
	}
	if c.processing[source] {
		return unsupportedCurrent("native controller Process reached a cyclic Next")
	}
	c.processing[source] = true
	defer delete(c.processing, source)
	c.processed[source] = true
	if source.next != nil {
		if err := c.processController(source.next); err != nil {
			return err
		}
	}
	if source.legacyLookAt != nil {
		return c.processLegacyLookAtController(source)
	}
	if source.legacyPath != nil {
		for _, data := range []*currentKeyData{source.legacyPath.path.path.data, source.legacyPath.path.percent.data} {
			if data != nil {
				if err := c.processPathData(data); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if source.legacyParticle != nil {
		return c.processLegacyParticleController(source)
	}
	if source.boneLOD != nil {
		return c.processBoneLOD(source)
	}
	if source.manager != nil {
		return c.processManager(source.manager)
	}
	if source.multi != nil {
		return c.processMultiTarget(source)
	}
	if source.input != nil {
		if err := c.processTransformInput(source.input); err != nil {
			return err
		}
	}
	if source.scalar != nil {
		c.processed[source.scalar] = true
	}
	if source.point3 != nil {
		c.processed[source.point3] = true
	}
	if source.singleBlend != nil {
		if err := c.processPhysicalBlend(source.singleBlend); err != nil {
			return err
		}
	}
	if source.floatExtra != nil {
		fresh := c.controllerCopies[source]
		if fresh == nil || fresh.floatExtra == nil {
			return unsupportedCurrent("native FloatExtra Process lacks its registered controller copy")
		}
		if (source.target != nil || source.propertyTarget != nil) &&
			(fresh.target != nil || fresh.propertyTarget != nil) {

			next := currentSourceRootReference{controller: fresh}
			old := source.floatExtra.extra.value
			if old.extra != nil {
				if mapped := c.extras[old.extra]; mapped != nil {
					next = currentSourceRootReference{extra: mapped}
				}
			} else if old.controller != nil {
				if mapped := c.controllerCopies[old.controller]; mapped != nil {
					next = currentSourceRootReference{controller: mapped}
				}
			} else if !old.isNull() {
				return unsupportedCurrent("native FloatExtra Process requires its reached typed clone-map key")
			}
			if err := fresh.floatExtra.extra.Set(next); err != nil {
				return err
			}
		}
	}
	if isCurrentPhysicalNamedController(source.life.kind) {
		fresh := c.controllerCopies[source]
		if fresh == nil {
			return unsupportedCurrent("native named controller Process lacks its registered copy")
		}
		if source.target != nil && fresh.target != nil {

			var cached *currentParticleModifierRef
			raw := fresh
			if source.named.cached != nil {
				resolver, ok := c.target.runtime.(CurrentNativeParticleModifierLookup)
				if !ok {
					return unsupportedCurrent("native named controller lacks the actual Modifier clone-map receiver")
				}
				record, found, err := resolver.NativeParticleModifierCopy(source.named.cached.owner, source.named.cached.record)
				if err != nil {
					return err
				}
				if found {
					owner, ok := c.target.runtime.(CurrentParticleModifierLookup)
					if !ok {
						return unsupportedCurrent("native Modifier copy has no physical runtime namespace")
					}
					cached = &currentParticleModifierRef{owner: owner, record: record}
					raw = nil
				}
			}

			fresh.named.cached, fresh.named.cachedController = cached, raw
		}
	}
	if source.life.kind == "NiPSysEmitterCtlr" {
		if source.visibility != nil {
			c.processed[source.visibility] = true
		}
		if source.visibilityBlend != nil {
			if err := c.processPhysicalBlend(source.visibilityBlend); err != nil {
				return err
			}
		}
	}
	return nil
}
