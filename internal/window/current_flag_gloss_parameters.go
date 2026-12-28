//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type currentObservedUnitVectorReceiver struct {
	*nap.CurrentShaderTechnique
	rigid       *packetFlagInputs
	observation *nap.CurrentShaderGlobalObservation
	pose        *nap.Pose
}

func (r currentObservedUnitVectorReceiver) ApplyGlobalVector(index int) error {
	if r.rigid != nil {
		return r.rigid.ApplyObservedGlobalVector(r.CurrentShaderTechnique, index)
	}
	return r.CurrentShaderTechnique.ApplyObservedGlobalVector(index, r.observation, r.pose)
}

func (w *Window) publishCurrentFlagGlossParameters(pose *nap.Pose, shape *nap.RestShape,
	part *spatialPart, program *currentUnitProgram, capture *nap.CurrentLightCapture,
	globals *nap.CurrentShaderGlobalObservation, rigid *packetFlagInputs) error {
	if w == nil || (pose == nil) == (rigid == nil) || shape == nil || part == nil ||
		program == nil || program.flag == nil || !program.flag.gloss {
		return unboundCurrentFlag("Gloss parameters lack their reached material/pose owner")
	}
	if err := program.check(); err != nil {
		return err
	}
	light, err := capture.Light()
	if err != nil {
		return err
	}
	if light.Kind != nap.DynamicDirectionalLight {
		return unboundCurrentFlag("Gloss requires its actual physical Unit directional light")
	}
	if part.currentLight == nil {
		part.currentLight = &currentRigidLight{}
	}
	if _, err := part.currentLight.beginLight(light); err != nil {
		return err
	}

	worldView, world, err := flagGlossMatrices(pose, shape.Object, rigid)
	if err != nil {
		return err
	}
	profile := program.flag
	technique := profile.selection.Technique
	s := scene{w: w}
	matrixUpload := func(names []string) func([]uint32) error {
		return func(words []uint32) error {
			if len(words) != 4*len(names) {
				return unboundCurrentFlag("Gloss matrix upload lost its exact CTAB prefix")
			}
			for row, name := range names {
				var values vec4
				for component := range values {
					bits := words[4*row+component]
					if bits&0x7f800000 == 0x7f800000 {
						return unboundCurrentFlag(fmt.Sprintf("Gloss matrix %s has a nonfinite native component", name))
					}
					values[component] = math.Float32frombits(bits)
				}
				part.currentParameter(&s, name, values)
				if s.err != nil {
					return s.err
				}
			}
			return nil
		}
	}

	if err := bindCurrentUnitMatrix(technique, profile.worldViewParameter, worldView,
		&profile.worldViewTable, 7, 2, &w.unitSkinParameters.fx,
		matrixUpload([]string{"flag_worldview_x", "flag_worldview_y"})); err != nil {
		return err
	}
	if err := bindCurrentUnitMatrix(technique, profile.worldParameter, world,
		&profile.worldTable, 4, 3, &w.unitSkinParameters.fx,
		matrixUpload([]string{"flag_world_x", "flag_world_y", "flag_world_z"})); err != nil {
		return err
	}
	receiver := currentObservedUnitVectorReceiver{CurrentShaderTechnique: technique, observation: globals, pose: pose, rigid: rigid}
	for index, name := range [...]string{"unit_light_direction", "unit_light_diffuse", "unit_light_ambient"} {
		if err := bindCurrentUnitGlobalVector(receiver, profile.lightParameters[index],
			&profile.lightTables[index], uint32(9+index), &w.unitSkinParameters.fx,
			func(words []uint32) error {
				var values [3]float32
				for component, bits := range words {
					if bits&0x7f800000 == 0x7f800000 {
						return unboundCurrentFlag(fmt.Sprintf("Gloss GLOBAL %s has a nonfinite native component", name))
					}
					values[component] = math.Float32frombits(bits)
				}
				part.currentParameter(&s, name, vec3{values[0], values[1], values[2]})
				return s.err
			}); err != nil {
			return err
		}
	}

	part.currentLight.completeLight()
	return nil
}
