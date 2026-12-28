package gfc

import "fmt"

func StaticEditPageStep(offset, client, content [2]int32, axis int, forward bool) ([2]int32, error) {
	if axis < 0 || axis > 1 || client[axis] < 0 || content[axis] < 0 {
		return offset, fmt.Errorf("invalid ordinary StaticEdit page state")
	}
	return staticEditBarRangeCommand(offset, client, content, axis, uint32(client[axis]), 1, 90, forward)
}
