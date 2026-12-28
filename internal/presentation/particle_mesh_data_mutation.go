// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type particleMeshRemoveFrame struct {
	capturedData                                   nap.CurrentParticleDataReference
	index, oldActive, last, generation             uint16
	phase                                          string
	baseComplete                                   bool
	pool                                           *particleMeshPool
	lastOutput                                     nap.CurrentAVReference
	lastOutputHeld, lastOutputReleaseEntered       bool
	removedOutput                                  nap.CurrentAVReference
	removedOutputHeld, removedOutputReleaseEntered bool
	removed                                        nap.CurrentAVReference
	removedHeld, removedReleaseEntered             bool
	oldOutput                                      nap.CurrentAVReference
	oldOutputHeld, oldOutputReleaseEntered         bool
	argument                                       nap.CurrentAVReference
	argumentHeld, argumentReleaseEntered           bool
}

type particleMeshRemovePrefixError struct {
	cause error
	frame *particleMeshRemoveFrame
}

func (e *particleMeshRemovePrefixError) Error() string { return e.cause.Error() }
func (e *particleMeshRemovePrefixError) Unwrap() error { return e.cause }

func meshMutationData(reference nap.CurrentParticleDataReference, phase string) (*ParticleData, error) {
	data, err := borrowCurrentParticleData(reference)
	if err != nil {
		return nil, fmt.Errorf("NiMeshPSysData %s this: %w", phase, err)
	}
	if reference.Type() != "NiMeshPSysData" {
		return nil, fmt.Errorf("NiMeshPSysData %s requires its actual MeshData class", phase)
	}
	return data, nil
}

func meshMutationNode(reference nap.CurrentParticleDataReference, phase string) (nap.CurrentAVReference, error) {
	data, err := meshMutationData(reference, phase)
	if err != nil {
		return nap.CurrentAVReference{}, err
	}
	if data.mesh == nil {
		return nap.CurrentAVReference{}, fmt.Errorf("NiMeshPSysData %s lacks reached Data+68 storage", phase)
	}
	return data.mesh.node.Borrow(), nil
}

func (p *ParticleData) removeCurrentMeshParticle(index uint16) (returned error) {
	frame := &particleMeshRemoveFrame{capturedData: p.current, index: index, phase: "mesh removal get data"}
	defer func() {
		if returned != nil {
			returned = &particleMeshRemovePrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := meshMutationData(frame.capturedData, frame.phase)
	if err != nil {
		return err
	}
	if data != p {
		return errors.New("mesh particle: removal target differs from the bound data")
	}
	frame.oldActive = data.Active
	frame.phase = "mesh removal read generation"
	if int(index) >= len(data.Descriptions) {
		return errors.New("mesh particle: missing generation description")
	}
	frame.generation = data.Descriptions[index].Generation
	frame.last = frame.oldActive - 1
	frame.phase = "mesh removal remove base"
	if err := data.removeParticleBase(index); err != nil {
		return err
	}
	frame.baseComplete = true
	frame.phase = "mesh removal get node"
	node, err := meshMutationNode(frame.capturedData, frame.phase)
	if err != nil {
		return err
	}
	if index == frame.last {
		frame.phase = "mesh removal detach at index"
		frame.removedOutput, err = node.DetachChildAt(frame.last)
		if err != nil {
			return err
		}
		frame.removedOutputHeld = !frame.removedOutput.IsNull()
	} else {
		frame.phase = "mesh removal detach last"
		frame.lastOutput, err = node.DetachChildAt(frame.last)
		if err != nil {
			return err
		}
		frame.lastOutputHeld = !frame.lastOutput.IsNull()
		frame.phase = "mesh removal reload node"
		node, err = meshMutationNode(frame.capturedData, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "mesh removal detach replaced"
		frame.removedOutput, err = node.DetachChildAt(index)
		if err != nil {
			return err
		}
		frame.removedOutputHeld = !frame.removedOutput.IsNull()
	}
	frame.removed = frame.removedOutput
	if !frame.removed.IsNull() {
		frame.phase = "mesh removal select removed"
		if index != frame.last {
			frame.phase = "mesh removal retain removed"
		}
		if err := frame.removed.Retain(); err != nil {
			return err
		}
		frame.removedHeld = true
	}
	if frame.removedOutputHeld {
		frame.phase = "mesh removal select release"
		if index != frame.last {
			frame.phase = "mesh removal release removed output"
		}
		frame.removedOutputReleaseEntered = true
		if err := frame.removedOutput.Release(); err != nil {
			return err
		}
		frame.removedOutputHeld = false
	}
	if index != frame.last {
		frame.phase = "mesh removal get replacement node"
		node, err = meshMutationNode(frame.capturedData, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "mesh removal install replacement"
		frame.oldOutput, err = node.SetChildAt(index, frame.lastOutput)
		if err != nil {
			return err
		}
		frame.oldOutputHeld = !frame.oldOutput.IsNull()
		if frame.oldOutputHeld {
			frame.phase = "mesh removal release previous"
			frame.oldOutputReleaseEntered = true
			if err := frame.oldOutput.Release(); err != nil {
				return err
			}
			frame.oldOutputHeld = false
		}
		if frame.lastOutputHeld {
			frame.phase = "mesh removal release tail"
			frame.lastOutputReleaseEntered = true
			if err := frame.lastOutput.Release(); err != nil {
				return err
			}
			frame.lastOutputHeld = false
		}
		frame.lastOutput = nap.CurrentAVReference{}
	}
	frame.argument = frame.removed
	if !frame.argument.IsNull() {
		frame.phase = "mesh removal retain pool entry"
		if err := frame.argument.Retain(); err != nil {
			return err
		}
		frame.argumentHeld = true
	}
	frame.phase = "mesh removal return to pool"
	if err := frame.returnToPool(); err != nil {
		return err
	}
	if frame.removedHeld {
		frame.phase = "mesh removal release removed"
		frame.removedReleaseEntered = true
		if err := frame.removed.Release(); err != nil {
			return err
		}
		frame.removedHeld = false
	}
	frame.phase = "mesh removal finish"
	return nil
}

func (frame *particleMeshRemoveFrame) returnToPool() error {
	frame.phase = "mesh recycle get data"
	data, err := meshMutationData(frame.capturedData, frame.phase)
	if err != nil {
		return err
	}
	if data.mesh == nil {
		return errors.New("mesh particle: pool header is missing")
	}
	index := uint32(frame.generation)
	releasePhase := "mesh recycle select release"
	if index < uint32(data.mesh.pools.size) {
		frame.phase = "mesh recycle check index"
		if uint64(index) >= uint64(len(data.mesh.pools.slots)) {
			return errors.New("mesh particle: pool slot is unavailable")
		}
		frame.pool = data.mesh.pools.slots[index]
		if frame.pool != nil {
			frame.phase = "mesh recycle reload data"

			data, err = meshMutationData(frame.capturedData, frame.phase)
			if err != nil {
				return err
			}
			if data.mesh == nil || uint64(index) >= uint64(len(data.mesh.pools.slots)) {
				return errors.New("mesh particle: pool storage lost after reload")
			}
			checkedPool := data.mesh.pools.slots[index]
			frame.phase = "mesh recycle get pool"
			if checkedPool == nil {
				return errors.New("mesh particle: reloaded pool is null")
			}
			size := checkedPool.nodes.size
			frame.phase = "mesh recycle check capacity"
			if len(checkedPool.nodes.slots) > math.MaxUint16 {
				return errors.New("mesh particle: pool capacity is missing")
			}
			if uint32(size) < uint32(len(checkedPool.nodes.slots)) {
				frame.phase = "mesh recycle store node"

				if err := frame.pool.nodes.set(uint32(frame.pool.nodes.size), frame.argument, particleOwnedAVRefs()); err != nil {
					return err
				}
			}
			releasePhase = "mesh recycle release node"
		}
	}
	if frame.argumentHeld {
		frame.phase = releasePhase
		frame.argumentReleaseEntered = true
		if err := frame.argument.Release(); err != nil {
			return err
		}
		frame.argumentHeld = false
	}
	return nil
}

type particleMeshPublishFrame struct {
	capturedData nap.CurrentParticleDataReference
	cursor       uint16
	phase        string
}

type particleMeshPublishPrefixError struct {
	cause error
	frame *particleMeshPublishFrame
}

func (e *particleMeshPublishPrefixError) Error() string { return e.cause.Error() }
func (e *particleMeshPublishPrefixError) Unwrap() error { return e.cause }

func (p *ParticleData) publishCurrentMeshParticles() (returned error) {
	frame := &particleMeshPublishFrame{capturedData: p.current, phase: "mesh publication get data"}
	defer func() {
		if returned != nil {
			returned = &particleMeshPublishPrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := meshMutationData(frame.capturedData, frame.phase)
	if err != nil {
		return err
	}
	if data != p {
		return errors.New("mesh particle: publication target differs from the bound data")
	}
	added := data.Added
	frame.cursor = data.Base
	end := uint32(frame.cursor) + uint32(added)
	for uint32(frame.cursor) < end {
		frame.phase = "mesh publication get node"
		node, err := meshMutationNode(frame.capturedData, frame.phase)
		if err != nil {
			return err
		}
		tree, object, err := node.Resolve()
		if err != nil {
			return err
		}
		frame.phase = "mesh publication count slots"
		size, err := tree.ChildSlotCount(object)
		if err != nil {
			return err
		}
		if int(frame.cursor) < size {
			frame.phase = "mesh publication read child"
			child, err := tree.Child(object, int(frame.cursor))
			if err != nil {
				return err
			}
			if child >= 0 {
				frame.phase = "mesh publication show child"
				if err := tree.Hide(child, false); err != nil {
					return err
				}
			}
		}
		frame.phase = "mesh publication refresh data"
		data, err = meshMutationData(frame.capturedData, frame.phase)
		if err != nil {
			return err
		}
		end = uint32(data.Base) + uint32(data.Added)
		frame.cursor++
		frame.phase = "mesh publication advance"
		if frame.cursor == 0 && uint32(frame.cursor) < end {
			return errors.New("mesh particle: child visibility loop counter overflow")
		}
	}
	frame.phase = "mesh publication publish base"
	return data.publishParticleBase()
}
