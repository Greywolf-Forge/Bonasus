// SPDX-License-Identifier: MIT
package nap

func (d *CurrentGeometryData) setBound(value NIFBoundingSphere) {
	d.value.Bounds = value
	d.boundsUnknown = false
}
func (d *CurrentGeometryData) setConsistency(value uint16) { d.maskConsistency(0, value) }
