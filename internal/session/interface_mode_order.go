// SPDX-License-Identifier: MIT
package session

import "errors"

type interfaceModeCalls struct {
	finishLayer func() error
	modeInfo    func(int32) (bool, error)
	gotoPlot    func(bool) error
	dirty       func(int32) error
}

func setInterfaceModeSource(mode *int32, requested int32, c interfaceModeCalls) error {
	if mode == nil {
		return errors.New("interface mode is unavailable")
	}
	current := *mode
	if current == requested {
		if current == 0 {
			return nil
		}
		requested = 0
	}
	if current == 4 {
		if err := c.finishLayer(); err != nil {
			return err
		}
	}
	*mode = requested
	tracking, err := c.modeInfo(requested)
	if err != nil {
		return err
	}
	if err := c.gotoPlot(tracking); err != nil {
		return err
	}
	for _, bit := range [...]int32{12, 16, 8, 19, 26} {
		if err := c.dirty(bit); err != nil {
			return err
		}
	}
	return nil
}
