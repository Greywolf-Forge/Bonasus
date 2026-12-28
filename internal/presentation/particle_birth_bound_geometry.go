// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (f *particleBoundBirthFrame) positionVelocity(position, velocity *[3]float32) error {
	if _, err := f.parameters("compute emission geometry"); err != nil {
		return err
	}
	e := f.owner
	record := &e.source.Walk.Records[f.emitter]
	b := volumeBirth{kind: record.Type, process: e.process}
	var volume nap.NIFVolumeEmitter
	var frame lsystem.DefinitionTransform
	var mesh nap.NIFMeshEmitter
	var state *particleMeshCurrent
	var err error
	if record.Modifier.Mesh != nil {
		if f.plot != nil {
			return &nap.UnsupportedCurrent{Operation: "Plot Mesh v50 requires its qualified copied mesh selection/geometry"}
		}
		state = e.meshes[f.emitter]
		if state == nil || state.slots == nil || !state.linked {
			return errors.New("bound Mesh v50 lacks its physical CURRENT Link")
		}
		mesh = *record.Modifier.Mesh
		mesh.VelocityMode, mesh.EmissionMode = state.slots.velocityMode, state.slots.emissionMode
		mesh.Direction = nap.NIFVec3{X: state.slots.direction[0], Y: state.slots.direction[1], Z: state.slots.direction[2]}
	} else {
		volume = *record.Modifier.Volume
		frame, err = e.volumeFrame(f.emitter, f.plot)
		if err != nil {
			return err
		}
	}
	cursor, valid := f.random.Begin()
	if !valid {
		return &particleBoundBirthRandomConflict{cause: errors.New("bound v50 requires the established executing graphics CRT stream")}
	}
	if state != nil {
		err = b.meshPosition(&cursor, &mesh, state.slots.meshes.count, func(slot uint16) (*meshBirthGeometry, error) {
			return e.meshGeometry(state, slot)
		}, frame, position, velocity)
	} else {
		err = b.volumePosition(&cursor, &volume, frame, position, velocity)
	}
	f.draws += b.draws
	if !cursor.Commit() {
		conflict := &particleBoundBirthRandomConflict{cause: errors.New("bound v50 RNG commit lost its actual process ownership")}
		if err != nil {
			return errors.Join(err, conflict)
		}
		return conflict
	}
	return err
}
