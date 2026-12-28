package gfc

import "fmt"

func ScrollPixelCommand(offset, client, content [2]int32, axis int, command, count uint32) ([2]int32, error) {
	if axis < 0 || axis > 1 || client[axis] <= 0 || content[axis] < client[axis] ||
		offset[axis] < 0 || offset[axis] > content[axis]-client[axis] {
		return offset, fmt.Errorf("pixel Scroll command outside ordinary current-offset domain")
	}
	var percent int32
	switch command {
	case 1, 2:
		percent = 5
	case 3, 4:
		percent = 90
	case 7, 8:
		percent = 15
	default:
		return offset, fmt.Errorf("pixel Scroll command outside ordinary line/page/wheel domain")
	}

	return staticEditPercentCount(offset, client, content, axis, max(uint32(1), count),
		percent, command == 2 || command == 4 || command == 8)
}

func ScrollPixelResizeOffset(offset, oldContent, content, entry, final [2]int32) ([2]int32, error) {
	next := offset
	for axis := range 2 {
		if offset[axis] < 0 || oldContent[axis] < 0 || content[axis] <= 0 || entry[axis] <= 0 || final[axis] <= 0 {
			return offset, fmt.Errorf("pixel Scroll resize outside ordinary positive client domain")
		}
		if content[axis] < oldContent[axis] {
			next[axis] = min(next[axis], max(int32(0), content[axis]-entry[axis]))
		}
		next[axis] = min(next[axis], max(int32(0), content[axis]-final[axis]))
	}
	return next, nil
}
