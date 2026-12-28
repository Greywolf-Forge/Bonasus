// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

func (i *CurrentImport) visitCurrentInlineOwners(visit func(int32, int) error) error {
	if i == nil || i.tree == nil || i.rig == nil {
		return errors.New("CURRENT owner binding has no import")
	}
	records := i.rig.geometry.Walk.Records
	for occurrence, object := range i.occurrences {
		if !i.tree.valid(object) {
			return errors.New("CURRENT owner binding has invalid AV")
		}
		node := i.tree.nodes[object]
		if node.origin != i || node.source < 0 || node.source >= len(records) {
			return errors.New("CURRENT owner binding has foreign source")
		}
		record := &records[node.source]
		for index := len(record.References) - 1; index >= 0; index-- {
			ref := record.References[index]
			if ref.Value >= 0 && strings.HasPrefix(ref.Role, "property[") {
				if int(ref.Value) >= len(records) {
					return errors.New("CURRENT property outside record table")
				}
				if err := visit(ref.Value, occurrence); err != nil {
					return err
				}
			}
		}
		if err := visit(int32(node.source), occurrence); err != nil {
			return err
		}
	}
	return nil
}
