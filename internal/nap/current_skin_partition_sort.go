// SPDX-License-Identifier: MIT
package nap

func currentPartitionWeightCompare(a, b currentPartitionInfluence) int {
	if a.weight > b.weight {
		return -1
	}
	if a.weight < b.weight {
		return 1
	}
	return 0
}

func currentPartitionSortInfluences(row []currentPartitionInfluence) {
	if len(row) < 2 {
		return
	}
	lo, hi, pending := 0, len(row)-1, 0
	var lowStack, highStack [30]int
	for {
		count := hi - lo + 1
		if count <= 8 {
			for end := hi; end > lo; end-- {
				best := lo
				for at := lo + 1; at <= end; at++ {
					if currentPartitionWeightCompare(row[at], row[best]) > 0 {
						best = at
					}
				}
				if best != end {
					row[best], row[end] = row[end], row[best]
				}
			}
		} else {
			mid := lo + count/2
			if currentPartitionWeightCompare(row[lo], row[mid]) > 0 {
				row[lo], row[mid] = row[mid], row[lo]
			}
			if currentPartitionWeightCompare(row[lo], row[hi]) > 0 {
				row[lo], row[hi] = row[hi], row[lo]
			}
			if currentPartitionWeightCompare(row[mid], row[hi]) > 0 {
				row[mid], row[hi] = row[hi], row[mid]
			}
			left, right := lo, hi
			for {
				if mid > left {
					for {
						left++
						if left >= mid || currentPartitionWeightCompare(row[left], row[mid]) > 0 {
							break
						}
					}
				}
				if mid <= left {
					for {
						left++
						if left > hi || currentPartitionWeightCompare(row[left], row[mid]) > 0 {
							break
						}
					}
				}
				for {
					right--
					if right <= mid || currentPartitionWeightCompare(row[right], row[mid]) <= 0 {
						break
					}
				}
				if left > right {
					break
				}
				if left != right {
					row[left], row[right] = row[right], row[left]
				}
				if mid == right {
					mid = left
				}
			}
			right++
			if mid < right {
				for {
					right--
					if right <= mid || currentPartitionWeightCompare(row[right], row[mid]) != 0 {
						break
					}
				}
			}
			if mid >= right {
				for {
					right--
					if right <= lo || currentPartitionWeightCompare(row[right], row[mid]) != 0 {
						break
					}
				}
			}

			if int32((right-lo)*8) >= int32((hi-left)*8) {
				if lo < right {
					lowStack[pending], highStack[pending] = lo, right
					pending++
				}
				if left < hi {
					lo = left
					continue
				}
			} else {
				if left < hi {
					lowStack[pending], highStack[pending] = left, hi
					pending++
				}
				if lo < right {
					hi = right
					continue
				}
			}
		}
		if pending == 0 {
			return
		}
		pending--
		lo, hi = lowStack[pending], highStack[pending]
	}
}

func (b *currentSkinPartitionBuild) reduceVertexInfluences(maxWeights uint8) {
	for vertex, row := range b.influences {
		if len(row) <= int(maxWeights) {
			continue
		}
		currentPartitionSortInfluences(row)
		b.influences[vertex] = row[:int(maxWeights)]
		currentNormalizePartitionInfluences(b.influences[vertex])
	}
}
