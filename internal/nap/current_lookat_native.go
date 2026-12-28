// SPDX-License-Identifier: MIT
package nap

import "errors"

func (c *nativeInlineCopy) createLookAt(source *currentTransformInterpolator) (*currentTransformInterpolator, error) {
	if c == nil || source == nil || source.lookAt == nil || source.life.terminal || source.life.snapshot {
		return nil, unsupportedCurrent("native LookAt requires its live physical source/context")
	}
	fresh := newCurrentLookAtInterpolator()
	return fresh, c.copyLookAtMembers(source, fresh)
}

func (c *nativeInlineCopy) copyLookAtMembers(source, fresh *currentTransformInterpolator) error {
	if c == nil || source == nil || fresh == nil || source.lookAt == nil || fresh.lookAt == nil {
		return errors.New("native LookAt Copy lacks its actual source/destination")
	}
	c.transformCopies[source] = fresh
	fresh.record = source.record
	old, next := source.lookAt, fresh.lookAt
	next.flags, next.aim = old.flags, old.aim

	if err := next.rawName.release(); err != nil {
		return err
	}
	next.rawName = nil
	next.observeRawName(false)
	next.state.value = old.state.value
	next.state.source = old.state.source
	for slot := range old.children {
		input := old.children[slot].value
		if input.isNull() {
			continue
		}

		local := newNativeCopyContext(c.policy, c.process)
		copied, err := local.sequenceInput(input)
		if err != nil {
			return &CurrentNativeCloneError{cause: err, context: local}
		}
		if err = local.processLookAtChild(input); err != nil {
			return &CurrentNativeCloneError{cause: err, context: local}
		}
		if err = next.children[slot].Set(copied); err != nil {
			return &CurrentNativeCloneError{cause: err, context: local}
		}

	}
	fresh.loaded = source.loaded
	return nil
}

func (c *nativeInlineCopy) processLookAtChild(input currentSourceRootReference) error {
	switch {
	case input.point3 != nil && input == (currentSourceRootReference{point3: input.point3}):
		c.processed[input.point3] = true
	case input.scalar != nil && input == (currentSourceRootReference{scalar: input.scalar}):
		c.processed[input.scalar] = true
	default:
		return unsupportedCurrent("native LookAt child Process lacks its typed receiver")
	}
	return nil
}

func (c *nativeInlineCopy) processTransformInput(source *currentTransformInterpolator) error {
	if c == nil || source == nil {
		return errors.New("native Transform Process lacks its source/context")
	}
	if source.path != nil {
		return c.processPath(source)
	}
	c.processed[source] = true
	if source.lookAt == nil {
		return nil
	}
	fresh := c.transformCopies[source]
	if fresh == nil || fresh.lookAt == nil {
		return unsupportedCurrent("native LookAt Process lacks its registered copy")
	}
	aim := source.lookAt.aim
	mapped, err := c.controllerTarget(aim)
	if err != nil {
		return err
	}
	if mapped != nil {
		aim = mapped
	}
	fresh.lookAt.aim = aim
	if c.target != nil {
		fresh.projectLookAtTarget(c.target.tree)
	}

	return nil
}
