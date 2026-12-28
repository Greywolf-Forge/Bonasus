// SPDX-License-Identifier: MIT
package lsystem

import "fmt"

func (d *Definition) PlotCropArea(required []Reference, count func() (int32, error), yield func(int32) (int32, error)) (int32, error) {
	var area uint32
	for _, ref := range required {
		if ref.Node < 0 || ref.Node >= len(d.Nodes) || ref.Ordinal < 0 || ref.Ordinal >= len(d.Nodes[ref.Node].Art) {
			return 0, fmt.Errorf("plot crop reference outside active definition: %v", ref)
		}
		attrs := d.Nodes[ref.Node].Art[ref.Ordinal].Attributes
		direct, err := CityScalarInt(attrs, "iCropArea", 0)
		if err != nil {
			return 0, err
		}
		multiplier, err := CityScalarInt(attrs, "iCropAreaMultiplier", 0)
		if err != nil {
			return 0, err
		}
		if direct != 0 || multiplier == 0 {
			area += uint32(direct)
			continue
		}
		var sum uint32
		for i := int32(0); ; i++ {
			n, err := count()
			if err != nil {
				return 0, err
			}
			if i >= n {
				break
			}
			v, err := yield(i)
			if err != nil {
				return 0, err
			}
			sum += uint32(v)
		}
		product := sum * uint32(multiplier)

		if offset := d.PlotGrowth.CropAreaOffset; offset != 0 {
			if int32(product) < offset {
				product = 0
			} else {
				product -= uint32(offset)
			}
		}
		area += product
	}
	return int32(area), nil
}
