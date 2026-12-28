// SPDX-License-Identifier: MIT
package window

func softwareIndices(live []int32, source []uint16, vertices int) (indices []int32, same, valid bool) {
	same = len(live) == len(source)
	for i, v := range source {
		if int(v) >= vertices {
			return nil, false, false
		}
		if same && live[i] != int32(v) {
			same = false
		}
	}
	if same {
		return live, true, true
	}
	indices = make([]int32, len(source))
	for i, v := range source {
		indices[i] = int32(v)
	}
	return indices, false, true
}
