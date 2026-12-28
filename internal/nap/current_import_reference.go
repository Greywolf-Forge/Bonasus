// SPDX-License-Identifier: MIT
package nap

import "errors"

func (i *CurrentImport) RecordOccurrence(record int) (int, error) {
	if i == nil || i.tree == nil {
		return -1, errors.New("CURRENT occurrence lookup has no import")
	}
	object, err := i.RecordObject(record)
	if err != nil {
		return -1, err
	}
	if !i.tree.valid(object) {
		return -1, errors.New("CURRENT record lost its retained AV")
	}
	n := i.tree.nodes[object]
	if n.origin != i || n.occurrence < 0 || n.occurrence >= len(i.occurrences) || i.occurrences[n.occurrence] != object {
		return -1, errors.New("CURRENT record has an inconsistent import namespace")
	}
	return n.occurrence, nil
}
