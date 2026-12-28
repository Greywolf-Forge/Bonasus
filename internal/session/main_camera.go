// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type mainCameraReloadPorts struct {
	enabled func() (bool, error)
	reload  func(*presentation.OrdinaryZoom) error
}

func constructMainCameraReceiver(control *presentation.OrdinaryZoom, tree *nap.CurrentTree, manager *detailManager, ports mainCameraReloadPorts) error {
	return control.ConstructMainCameraReceiver(tree, mainCameraRegistryCalls(manager, ports))
}

func mainCameraRegistryCalls(manager *detailManager, ports mainCameraReloadPorts) presentation.MainCameraReceiverCalls {
	return presentation.MainCameraReceiverCalls{
		Register: func(argument nap.CurrentAVReference, callback func() error) error {
			return manager.appendReloadAVPair(detailCameraReload, argument, callback)
		},
		Unregister: func(argument nap.CurrentAVReference) error {
			return manager.removeReloadAVPair(detailCameraReload, argument)
		},
		ReloadEnabled: ports.enabled,
		Reload:        ports.reload,
	}
}
