// SPDX-License-Identifier: MIT
package nap

func (g *CurrentGlobe) physicalBytesAdmit() error {
	if g == nil || g.self != g || g.retirementAttempted || g.retired {
		return unsupportedCurrent("Globe physical byte requires its live constructor owner")
	}
	return nil
}

func (g *CurrentGlobe) PhysicalByte128() (uint8, error) {
	if err := g.physicalBytesAdmit(); err != nil {
		return 0, err
	}
	return g.byte128, nil
}

func (g *CurrentGlobe) PhysicalByteF4() (uint8, error) {
	if err := g.physicalBytesAdmit(); err != nil {
		return 0, err
	}
	return g.byteF4, nil
}
