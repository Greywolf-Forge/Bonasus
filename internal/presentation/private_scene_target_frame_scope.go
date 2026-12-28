// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type PrivateSceneTargetFrameScope interface {
	CapturePrivateSceneAlpha() (nap.CurrentAlphaAccumulatorReference, bool, error)
}

type PrivateSceneTargetFrameSplitRenderer interface {
	BeginPrivateSceneTargetFrame(PrivateSceneTarget) (PrivateSceneTargetFrameScope, error)
	FinishPrivateSceneTargetFrame(PrivateSceneTargetFrameScope, error) error
	PrivateSceneTargetFrameActive() (bool, error)
}
