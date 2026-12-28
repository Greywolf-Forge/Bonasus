package gfc

import (
	"fmt"
	"math"
)

func StaticEditBarWheel(offset, client, content [2]int32, axis int, count uint32, wheelDelta int32) ([2]int32, error) {
	if axis < 0 || axis > 1 || client[axis] < 0 || content[axis] < 0 {
		return offset, fmt.Errorf("invalid ordinary StaticEdit bar wheel state")
	}
	if wheelDelta == 0 || count == 0 {
		return offset, nil
	}
	return staticEditBarCommand(offset, client, content, axis, count, 15, wheelDelta < 0)
}

func staticEditBarCommand(offset, client, content [2]int32, axis int, count uint32, percent int32, forward bool) ([2]int32, error) {
	return staticEditBarRangeCommand(offset, client, content, axis, count, count, percent, forward)
}

func staticEditBarRangeCommand(offset, client, content [2]int32, axis int, gateCount, count uint32, percent int32, forward bool) ([2]int32, error) {
	if axis < 0 || axis > 1 || client[axis] < 0 || content[axis] < 0 {
		return offset, fmt.Errorf("invalid ordinary StaticEdit bar command state")
	}
	maximum := max(int32(0), content[axis]-client[axis])

	current := max(int32(0), min(offset[axis], maximum))
	candidate := int64(current) - int64(gateCount)
	if forward {
		candidate = int64(current) + int64(gateCount)
	}
	candidate = max(int64(0), min(int64(maximum), candidate))
	if candidate == int64(current) {
		return offset, nil
	}
	return staticEditPercentCount(offset, client, content, axis, count, percent, forward)
}

func staticEditPercentCount(offset, client, content [2]int32, axis int, count uint32, percent int32, forward bool) ([2]int32, error) {
	if client[axis] < 0 || client[axis] > math.MaxInt32/percent || content[axis] < 0 {
		return offset, fmt.Errorf("StaticEdit percent step outside signed source arithmetic")
	}
	delta := int64(client[axis]*percent/100) * int64(count)
	if delta > math.MaxInt32 {
		return offset, fmt.Errorf("StaticEdit counted percent step exceeds signed source arithmetic")
	}
	if !forward {
		candidate := int64(offset[axis]) - delta
		if candidate < math.MinInt32 {
			return offset, fmt.Errorf("StaticEdit backward percent step exceeds signed source arithmetic")
		}
		offset[axis] = int32(max(int64(0), candidate))
		return offset, nil
	}
	maximum := content[axis] - client[axis]
	if maximum >= 0 {
		if int64(offset[axis])+delta > math.MaxInt32 {
			return offset, fmt.Errorf("StaticEdit forward percent step exceeds signed source arithmetic")
		}
		offset[axis] = min(maximum, offset[axis]+int32(delta))
	}
	return offset, nil
}
