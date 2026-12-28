package gfc

import "encoding/binary"

func controlUnbindStringMatches(mem controlRuntimeStringStorage, input *controlRuntimeString, sentinel, literal *controlRuntimeStringBlock) bool {
	if sentinel == nil || literal == nil {
		panic(errControlRuntimeString)
	}
	binary.LittleEndian.PutUint32(literal.bytes[:4], 5)
	first := controlRuntimeString{block: sentinel}
	input.prefixInto(mem, &first, 5, sentinel)

	var second controlRuntimeString
	second.initCopy(mem, &first, sentinel)
	first.dispose(mem, sentinel)

	matches := false
	length := second.storedLength()
	if length == binary.LittleEndian.Uint32(literal.bytes[:4]) {
		matches = second.equalRounded(literal.bytes[4:], length)
	}
	second.dispose(mem, sentinel)
	return matches
}
