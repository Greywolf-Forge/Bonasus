// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type animationAssociation struct {
	wrapper *presentation.CurrentAnimationWrapper
	source  any
}

func (context *animationAssociation) reset() {
	context.source = nil
	context.wrapper = nil
}

type animationAssociations struct {
	byActor   map[*nap.CurrentActor]*animationAssociation
	byWrapper map[*presentation.CurrentAnimationWrapper]*animationAssociation
}

func newAnimationAssociations() *animationAssociations {
	index := &animationAssociations{}
	index.byActor = make(map[*nap.CurrentActor]*animationAssociation)
	index.byWrapper = make(map[*presentation.CurrentAnimationWrapper]*animationAssociation)
	return index
}

func (index *animationAssociations) lookupActor(actor *nap.CurrentActor) (*animationAssociation, error) {
	if index == nil || index.byActor == nil {
		return nil, errors.New("animation association Actor map is unavailable")
	}
	return index.byActor[actor], nil
}

func (index *animationAssociations) storeActor(actor *nap.CurrentActor, context *animationAssociation) error {
	if index == nil || index.byActor == nil {
		return errors.New("animation association Actor map is unavailable")
	}
	index.byActor[actor] = context
	return nil
}

func (index *animationAssociations) storeWrapper(wrapper *presentation.CurrentAnimationWrapper, context *animationAssociation) error {
	if index == nil || index.byWrapper == nil {
		return errors.New("animation association wrapper map is unavailable")
	}
	index.byWrapper[wrapper] = context
	return nil
}

func (index *animationAssociations) eraseActor(actor *nap.CurrentActor) (bool, error) {
	if index == nil || index.byActor == nil {
		return false, errors.New("animation association Actor map is unavailable")
	}
	_, present := index.byActor[actor]
	delete(index.byActor, actor)
	return present, nil
}

func (index *animationAssociations) eraseWrapper(wrapper *presentation.CurrentAnimationWrapper) (bool, error) {
	if index == nil || index.byWrapper == nil {
		return false, errors.New("animation association wrapper map is unavailable")
	}
	_, present := index.byWrapper[wrapper]
	delete(index.byWrapper, wrapper)
	return present, nil
}

func (index *animationAssociations) close() {
	if index == nil {
		return
	}
	clear(index.byWrapper)
	clear(index.byActor)
	index.byActor = nil
	index.byWrapper = nil
}
