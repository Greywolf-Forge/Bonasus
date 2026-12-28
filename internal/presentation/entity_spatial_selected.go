// SPDX-License-Identifier: MIT
package presentation

import "errors"

func (o *EntitySpatialOwner) SelectedAt(index int) (*EntitySpatialEntry, error) {
	if o == nil || index < 0 || index >= len(o.selected) {
		return nil, errors.New("entity query is outside the actual retained selection range")
	}
	entry := o.selected[index]
	if entry == nil || entry.descriptor == nil {
		return nil, errors.New("entity query lost its actual selected descriptor")
	}
	return entry, nil
}
