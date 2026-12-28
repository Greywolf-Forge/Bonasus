// SPDX-License-Identifier: MIT
package presentation

func (z *OrdinaryZoom) NearestMainCameraPoint(point [3]float32, query func([3]float32, func() ([3]float32, error)) ([3]float32, error)) ([3]float32, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return point, err
	}
	if !m.sourceBirth || !m.initialized {
		return point, mainCameraUnsupported("nearest map image: main camera is uninitialized")
	}
	if z.look.copyCurrent {
		return point, nil
	}
	if query == nil {
		return point, mainCameraUnsupported("nearest map image: terrain query is missing")
	}
	return query(point, func() ([3]float32, error) {
		if _, err := z.mainCameraLive(); err != nil {
			return [3]float32{}, err
		}
		return z.current.Target, nil
	})
}
