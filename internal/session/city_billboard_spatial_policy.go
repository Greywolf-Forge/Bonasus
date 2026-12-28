// SPDX-License-Identifier: MIT
package session

func evaluateCityBillboardSpatialVisible(read128 func() (byte, error), readMask func() uint32) (bool, error) {
	value, err := read128()
	if err != nil || value != 0 {
		return false, err
	}
	return readMask()&0x00080008 == 0x00080008, nil
}

type cityBillboardSpatialQueries interface {
	revealed() (bool, error)
	detailMode() (uint32, error)
	visitDetail() error
	globeF4() (byte, error)
	commonReady() (bool, error)
}

func evaluateCityBillboardSpatialReady(q cityBillboardSpatialQueries) (bool, error) {
	revealed, err := q.revealed()
	if err != nil {
		return false, err
	}
	mode, err := q.detailMode()
	if err != nil {
		return false, err
	}
	if mode == 4 {
		f4, err := q.globeF4()
		if err != nil {
			return false, err
		}
		return f4 != 0 && revealed, nil
	}

	if err := q.visitDetail(); err != nil {
		return false, err
	}
	ready, err := q.commonReady()
	if err != nil {
		return false, err
	}
	return ready && revealed, nil
}
