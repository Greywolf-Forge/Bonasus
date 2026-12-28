// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/lsystem"

func SourceCurrentCullCamera(
	camera CurrentCameraState,
	world lsystem.DefinitionTransform,
	forceLevel int32,
	forceLevelKnown bool,
) CurrentCullCamera {
	return CurrentCullCamera{
		view: CurrentShaderDrawCamera{
			Eye:              world.Translation,
			Basis:            world.Rotation,
			Frustum:          camera.Frustum,
			PerspectiveKnown: true,
			Perspective:      !camera.Orthographic,
		},
		known:      true,
		lodAdjust:  camera.LODAdjust,
		lodKnown:   true,
		forceLevel: forceLevel,
		forceKnown: forceLevelKnown,
	}
}

func (p CurrentCullProjection) CheckSourceCamera(camera CurrentCameraState, world lsystem.DefinitionTransform) error {
	if err := p.check(); err != nil {
		return err
	}
	sealed := p.descriptor.camera
	return p.CheckCamera(SourceCurrentCullCamera(camera, world, sealed.forceLevel, sealed.forceKnown))
}
