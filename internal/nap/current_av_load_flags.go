// SPDX-License-Identifier: MIT
package nap

func currentAVLoadFlags(version uint32, flags uint16) (live, stream uint16) {
	if version < 0x0401000b {
		flags = (flags&0xfff8)<<1 | flags&7
	}
	if version < 0x0401000c {
		flags = (flags&0xfff7|7)<<4 | flags&0xf
	}
	if version < 0x05000001 {
		flags = (flags&0xff00)<<1 | flags&0xff
	}
	if version < 0x05000013 {
		flags = flags>>3&^1 | flags&1
	}
	if version < 0x0a000102 {
		stream = flags
		flags &= 0x3f
	}
	if version < 0x14000004 {
		flags &^= 0x40
	}
	return flags, stream
}

func currentBillboardLegacyMode(version uint32, stream uint16) uint16 {
	if version < 0x04020003 {
		stream = (stream&0xe000)<<1 | stream&0x1fff
	}
	return stream >> 8
}
