//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "errors"

type mainGlobeToggleCalls struct {
	focused     func() (bool, error)
	detail      func() (*detailManager, error)
	minimum     func() (float32, error)
	load        detailSourceLoader
	mode        func() (uint32, error)
	currentZoom func() (float32, error)
	setZoom     func(float32) error
}

func (e *engineState) toggleGlobeSource(c mainGlobeToggleCalls) error {
	if c.focused == nil {
		return errors.New("globe toggle has no interface focus")
	}
	focused, err := c.focused()
	if err != nil || focused {
		return err
	}
	if c.detail == nil {
		return errors.New("globe toggle has no detail manager")
	}
	manager, err := c.detail()
	if err != nil {
		return err
	}

	capacity, err := manager.globeCameraDistanceAt(1, c.minimum)
	if err != nil {
		return err
	}

	sky, err := manager.lookup("DF_SKY", c.load)
	if err != nil {
		return err
	}
	keys, err := sky.keysNow()
	if err != nil {
		return err
	}
	if capacity < keys[0].At {
		return nil
	}
	if c.mode == nil {
		return errors.New("globe toggle has no current detail mode")
	}
	mode, err := c.mode()
	if err != nil {
		return err
	}
	far := mode == 8
	if !far {
		mode, err = c.mode()
		if err != nil {
			return err
		}
		far = mode == 4
	}
	setZoom := func(value float32) error {
		if c.setZoom == nil {
			return errors.New("main camera zoom is unavailable during globe toggle")
		}
		return c.setZoom(value)
	}
	if far && e.unitFrame.globeEnabled {
		if err := setZoom(e.globeReturnZoom); err != nil {
			return err
		}
		e.globeToggleRequested = false
		return nil
	}
	if c.currentZoom == nil {
		return errors.New("engine zoom is unavailable during globe toggle")
	}
	current, err := c.currentZoom()
	if err != nil {
		return err
	}
	e.globeReturnZoom = current
	if err := setZoom(1); err != nil {
		return err
	}
	e.globeToggleRequested = true
	return nil
}
