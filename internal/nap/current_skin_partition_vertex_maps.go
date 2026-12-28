// SPDX-License-Identifier: MIT
package nap

func currentPartitionVertexCompare(data *CurrentGeometryData, a, c uint16) (int, error) {
	vertices := data.value.Vertices
	if int(a) >= len(vertices) || int(c) >= len(vertices) {
		return 0, unsupportedCurrent("Partition vertex comparator reached missing position %d/%d", a, c)
	}
	component := func(v uint16, axis int) float32 {
		switch axis {
		case 0:
			return vertices[v].X
		case 1:
			return vertices[v].Y
		default:
			return vertices[v].Z
		}
	}
	for axis := 0; axis < 3; axis++ {
		av, cv := component(a, axis), component(c, axis)
		if av < cv {
			return -1, nil
		}
		if av > cv {
			return 1, nil
		}
	}

	return 0, nil
}

func currentPartitionVertexMaps(data *CurrentGeometryData) (sorted, inverse []uint16, err error) {
	n := int(data.value.VertexCount)
	sorted = make([]uint16, n)
	inverse = make([]uint16, n)
	for i := range sorted {
		sorted[i] = uint16(i)
	}
	compare := func(a, c uint16) (int, error) {
		return currentPartitionVertexCompare(data, a, c)
	}
	pivot := func(low, high int) (uint16, error) {
		a, middle := sorted[low], sorted[(low+high)>>1]
		order, err := compare(a, middle)
		if err != nil {
			return 0, err
		}
		last := sorted[high]
		if order < 0 {
			order, err = compare(middle, last)
			if err != nil {
				return 0, err
			}
			if order < 0 {
				return middle, nil
			}
			order, err = compare(a, last)
			if err != nil {
				return 0, err
			}
			if order < 0 {
				return last, nil
			}
			return a, nil
		}
		order, err = compare(a, last)
		if err != nil {
			return 0, err
		}
		if order < 0 {
			return a, nil
		}
		order, err = compare(middle, last)
		if err != nil {
			return 0, err
		}
		if order < 0 {
			return last, nil
		}
		return middle, nil
	}
	var sortRange func(int, int) error
	sortRange = func(low, high int) error {
		for low < high {
			selected, err := pivot(low, high)
			if err != nil {
				return err
			}
			left, right := low-1, high+1
			for {
				for {
					right--
					order, err := compare(selected, sorted[right])
					if err != nil {
						return err
					}
					if order >= 0 {
						break
					}
				}
				for {
					left++
					order, err := compare(sorted[left], selected)
					if err != nil {
						return err
					}
					if order >= 0 {
						break
					}
				}
				if left >= right {
					break
				}
				sorted[left], sorted[right] = sorted[right], sorted[left]
			}
			if right == high {
				high = right - 1
			} else {
				if err := sortRange(low, right); err != nil {
					return err
				}
				low = right + 1
			}
		}
		return nil
	}
	if err = sortRange(0, n-1); err != nil {
		return sorted, inverse, err
	}
	for i, vertex := range sorted {
		inverse[vertex] = uint16(i)
	}
	return sorted, inverse, nil
}
