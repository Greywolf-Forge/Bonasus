// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) PhysicalFlags() (uint16, error) {
	life, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return 0, err
	}
	if life.terminal {
		return 0, unsupportedCurrent("physical AV flags reached a terminal receiver")
	}
	return r.node.flags, nil
}

func (r CurrentPropertyStateReference) AlphaProperty() (CurrentPropertyReference, error) {
	if r.state == nil || r.state.terminal || r.state.retired {
		return CurrentPropertyReference{}, unsupportedCurrent("physical Alpha read reached unreadable PropertyState+08")
	}
	return CurrentPropertyReference{ref: r.state.slots[0].ref}, nil
}
