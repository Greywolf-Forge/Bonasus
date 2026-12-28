//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "unit_frame_queries.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
)

func (h *services) unitPresentationTimeScale(p gamecore.Provider) (float32, error) {
	if err := Check(p); err != nil {
		return 0, err
	}
	if activeClient.Load().host != h || !h.unitFrame.initialized {
		return 0, errors.New("presentation scale has no live application Host")
	}
	network, err := frameNetwork(p)
	if err != nil {
		return 0, err
	}
	return h.unitFrame.readPresentationScale(network), nil
}

func frameNetwork(p gamecore.Provider) (bool, error) {
	var network C.int
	var failure C.x5_failure
	if C.x5_frame_network_v1(p.Handle, p.Base, &network, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return false, err
	}
	return network != 0, nil
}

func SetApplicationMenu(p gamecore.Provider, active bool) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if !h.unitFrame.initialized {
		return errors.New("main menu has no application frame owner")
	}
	h.unitFrame.menuActive = active
	return nil
}
