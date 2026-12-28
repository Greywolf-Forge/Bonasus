// SPDX-License-Identifier: MIT
package presentation

type PrivateSceneTargetFrameInitializer interface {
	InitializePrivateSceneTargetFrame(PrivateSceneTarget) error
}
