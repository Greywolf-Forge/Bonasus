// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

type signFontText interface {
	Assign([]uint16, bool) error
	SetCompanionColor([4]float32) error
	Root() (nap.CurrentAVReference, error)
	Destroy() error
}

type signEntity struct {
	entityModelMetadata
	model             signModelRoot
	text              signFontText
	retireStep        uint8
	fields            presentation.UnitEntityFields
	alphaState        nap.CurrentEntityAlphaState
	alpha             float32
	fallback          *lsystem.DefinitionTransform
	spatial           *presentation.EntitySpatialEntry
	spatialOwner      *presentation.EntitySpatialOwner
	initialized       bool
	retiring, retired bool
	failure           error
}

func newSignEntity() signEntity {
	return signEntity{fields: presentation.NewUnitEntityFields(), alpha: 1}
}
func (s *signEntity) failed(err error) error {
	if err != nil && s.failure == nil {
		s.failure = err
	}
	return err
}

func (s *signEntity) pose(animationDisabled func() (bool, error), terrain nap.CurrentTerrainSample) error {
	if s == nil || s.retiring || s.retired {
		return errors.New("Sign POSE lost its physical owner")
	}
	if s.failure != nil {
		return s.failure
	}
	root, err := s.model.borrowRoot()
	if err != nil {
		return s.failed(err)
	}
	if err := updateUnitParentCommonModel(s.model.tree, root, &s.fields, func(object int, op nap.CurrentUpdate) error {
		ref, err := s.model.tree.AVReference(object)
		if err != nil {
			return err
		}
		return ref.Update(op.Time, op.Controllers)
	}); err != nil {
		return s.failed(err)
	}
	if s.metadata.HasNodes() {
		if animationDisabled == nil {
			return s.failed(&nap.UnsupportedCurrent{Operation: "map sign: frame update service is missing"})
		}
		disabled, err := animationDisabled()
		if err != nil {
			return s.failed(err)
		}
		if !disabled {
			var rootError error
			err := s.advanceModelMetadata(s.model.tree, func() int {
				root, err := s.model.borrowRoot()
				if err != nil && rootError == nil {
					rootError = err
				}
				return root
			}, terrain)
			if rootError != nil {
				return s.failed(rootError)
			}
			if err != nil {
				return s.failed(err)
			}
		}
	}
	return nil
}
func (s *signEntity) rootWorld() ([3]float32, error) {
	root, err := s.model.borrowRoot()
	if err != nil {
		return [3]float32{}, err
	}
	if root < 0 {
		return [3]float32{}, errors.New("Sign spatial key reached NULL model+C")
	}
	world, err := s.model.tree.World(root)
	return world.Translation, err
}

type signCommonRetirement struct {
	unregister func() error
	afterRoot  func() error
}

func (s *signEntity) retireBase(c signCommonRetirement) error {
	if s == nil || s.retired {
		return errors.New("Sign base destructor lacks a live physical allocation")
	}
	unregister := func() error {
		if s.fields.Descriptor == nil {
			return nil
		}
		if c.unregister == nil {
			return &nap.UnsupportedCurrent{Operation: "map sign: spatial unregister handler is missing"}
		}
		return c.unregister()
	}
	if err := unregister(); err != nil {
		return err
	}
	if err := s.alphaState.RetireBuffers(); err != nil {
		return err
	}
	if err := s.model.releaseModelOwner(); err != nil {
		return err
	}
	if c.afterRoot == nil {
		return &nap.UnsupportedCurrent{Operation: "map sign: UI cleanup handler is missing"}
	}
	if err := c.afterRoot(); err != nil {
		return err
	}

	if err := unregister(); err != nil {
		return err
	}
	s.metadata.RetireBuffers()
	s.fallback = nil
	return nil
}
