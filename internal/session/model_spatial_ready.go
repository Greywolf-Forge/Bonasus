// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func unitSpatialReady(fields *presentation.UnitEntityFields, readDD func() (byte, error)) (bool, error) {
	flags := fields.Flags
	if flags&0x20 != 0 && flags&0x40 == 0 {
		return true, nil
	}
	if readDD == nil {
		return false, &nap.UnsupportedCurrent{Operation: "model v54 lacks its actual Engine+DD owner"}
	}
	value, err := readDD()
	if err != nil {
		return false, err
	}
	return value == 0, nil
}
