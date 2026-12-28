// SPDX-License-Identifier: MIT
package nap

func (n *currentNamedModifier) observeRawName(_ bool) {
	n.name, n.namePresent = "", n.rawName != nil
	if p := n.rawName; p != nil && !p.freed {
		n.name = sourceCString(string(p.known))
	}
}

func (c *currentTimeController) liveNamedModifier() error {
	if c == nil || !isCurrentPhysicalNamedController(c.life.kind) || !c.named.physical ||
		c.life.terminal || c.life.retired || c.life.snapshot {
		return unsupportedCurrent("named Modifier has no live physical controller")
	}
	return nil
}

type currentNamedModifierNameLocation struct{ controller *currentTimeController }

func (l currentNamedModifierNameLocation) read() (*currentRawCString, error) {
	if err := l.controller.liveNamedModifier(); err != nil {
		return nil, err
	}
	return l.controller.named.rawName, nil
}
func (l currentNamedModifierNameLocation) write(value *currentRawCString) error {
	if err := l.controller.liveNamedModifier(); err != nil {
		return err
	}
	l.controller.named.rawName = value
	return nil
}

func loadCurrentNamedModifierName(r *kfReader, source *nifRecordReader, c *currentTimeController) (string, error) {
	if r == nil || source == nil || source.cursor == nil || source.sourceStream == nil || c == nil {
		return "", unsupportedCurrent("named Modifier Load lacks its actual SOURCE cursor/receiver")
	}
	if r.err != nil {
		return "", r.err
	}
	source.cursor.offset = r.offset
	fields := nifFields{r: source}
	value := fields.rawCStringAt(currentNamedModifierNameLocation{controller: c}, c.named.observeRawName)
	r.offset, r.err = source.cursor.offset, fields.err
	return value, r.err
}

func (c *currentTimeController) setPhysicalNamedName(source *currentRawCString) error {
	if err := c.liveNamedModifier(); err != nil {
		return err
	}
	n := &c.named
	defer n.observeRawName(false)
	if err := n.rawName.release(); err != nil {
		return err
	}
	size, err := source.strlen()
	if err != nil {
		return err
	}
	capacity := size + 1
	n.rawName = newCurrentRawCString(capacity)
	return copyCurrentRawCStringBounded(n.rawName, capacity, source)
}

func (c *currentTimeController) physicalNamedIdentifier() (*currentRawCString, error) {
	if err := c.liveNamedModifier(); err != nil {
		return nil, err
	}
	return c.named.rawName, nil
}

func (c *currentTimeController) matchPhysicalNamedIdentifier(readDescriptor func() (currentCStringRead, bool, error)) (bool, error) {
	identifier, err := c.physicalNamedIdentifier()
	if err != nil {
		return false, err
	}
	if readDescriptor == nil {
		return false, unsupportedCurrent("named identifier lacks its actual descriptor reader")
	}
	requested, present, err := readDescriptor()
	if err != nil {
		return false, err
	}
	if (identifier != nil) != present {
		return false, nil
	}
	if !present {
		return true, nil
	}
	return currentPhysicalPaletteCStringEqual(identifier, requested)
}

func (m *currentActorManager) bindPhysicalNamedSingle(s *currentActorSequence, j int, c *currentTimeController, object int, frame *currentPhysicalSequenceBinding, descriptorCString func(*currentSequenceDescriptor, int) (currentCStringRead, bool, error), freshClip bool) error {
	descriptor := &s.physical.descriptors[j]
	channel, present, err := descriptorCString(descriptor, 4)
	if err != nil {
		return err
	}
	if freshClip {
		s.clip.blockNames[j][4] = currentPaletteCStringObservation(channel)
	}
	read := func(d *currentSequenceDescriptor, field int) (string, bool, error) {
		if d != descriptor || field != 4 {
			return "", false, unsupportedCurrent("named Single requested another physical descriptor")
		}
		if !present {
			return "", false, nil
		}
		value, err := currentCStringText(channel)
		return value, true, err
	}
	return m.bindPhysicalSingle(s, j, c, object, frame, read)
}
