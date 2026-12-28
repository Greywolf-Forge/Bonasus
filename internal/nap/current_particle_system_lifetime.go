// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentParticleSystemMembers interface{ ReleaseParticleSystemMembers() error }
type currentParticleSystemLifetime struct{ members CurrentParticleSystemMembers }

func initializeCurrentParticleSystem(node *plotCurrentAV) error {
	if node.particleLifetime != nil {
		return errors.New("System constructor cannot reset a live payload")
	}
	if err := initializeCurrentGeometryLifetime(node); err != nil {
		return err
	}
	node.particleLifetime = &currentParticleSystemLifetime{}
	return nil
}

func (i *CurrentImport) BindParticleSystemMembers(occurrence int, data *CurrentParticleDataSlot, members CurrentParticleSystemMembers) error {
	id, err := i.Object(occurrence)
	if err != nil {
		return err
	}
	node := i.tree.nodes[id]
	if !node.particle() || node.particleLifetime == nil || node.geometry == nil || data == nil || members == nil {
		return unsupportedCurrent("System payload binding requires its actual constructor")
	}
	if node.particleLifetime.members != nil || node.geometry.particleData != nil {
		return errors.New("System payload already bound")
	}
	node.particleLifetime.members = members
	node.geometry.particleData = data
	return nil
}

func destroyCurrentParticleSystem(node *plotCurrentAV, state *currentAVLifetime) error {
	if node.particleLifetime == nil {
		return unsupportedCurrent("System terminal lacks its actual constructor")
	}
	if state.phase == "typed-destructor" {
		state.phase = "particle-modifiers"
	}
	if state.phase == "particle-modifiers" {
		if node.particleLifetime.members != nil {
			if err := node.particleLifetime.members.ReleaseParticleSystemMembers(); err != nil {
				return err
			}
		}

		state.phase = "geometry-factory"
	}
	return destroyCurrentGeometry(node, state)
}
