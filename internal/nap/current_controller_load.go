// SPDX-License-Identifier: MIT
package nap

import "fmt"

type currentControllerFlagLoad struct {
	flags         uint16
	legacyFlags   uint16
	legacyWritten bool
}

func currentControllerLoadFlags(version uint32, wire, constructor uint16, backwards *uint8) (currentControllerFlagLoad, error) {
	result := currentControllerFlagLoad{flags: wire}
	if version == 0x0a000101 {
		if backwards == nil {
			return result, fmt.Errorf("TimeController Load 10.0.1.1 lacks its raw backwards byte")
		}
		result.flags &^= 0x10
		if *backwards != 0 {
			result.flags |= 0x10
		}
	}
	if version < 0x0a000101 {
		result.flags = (result.flags&0xfff0)<<1 | result.flags&0xf
	}
	if version < 0x0a000102 {
		result.legacyFlags = result.flags
		result.legacyWritten = true
		result.flags &= 0x1f
	}
	if version < 0x0a01006d {
		result.flags &^= 0x20
	}
	result.flags |= constructor & 0xc0
	return result, nil
}

func currentInterpControllerLoadFlags(version uint32, flags uint16, manager *uint8) (uint16, error) {
	if version < 0x0a010068 || version > 0x0a01006c {
		return flags, nil
	}
	if manager == nil {
		return flags, fmt.Errorf("InterpController Load version %08x lacks its raw manager byte", version)
	}
	flags &^= 0x20
	if *manager != 0 {
		flags |= 0x20
	}
	return flags, nil
}
