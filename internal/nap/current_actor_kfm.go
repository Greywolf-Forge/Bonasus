// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (i *CurrentImport) BindCurrentKFM(source *CurrentKFMSource, basePath string) (actor *CurrentActor, firstRebindAccepted bool, err error) {
	root := -1
	if i != nil {
		root = i.root
	}
	return i.BindCurrentKFMAt(root, source, basePath)
}

func (i *CurrentImport) BindCurrentKFMAt(root int, source *CurrentKFMSource, basePath string) (actor *CurrentActor, firstRebindAccepted bool, err error) {
	if source == nil || source.pending != nil {
		return nil, false, unsupportedCurrent("physical Actor factory requires a completed KFM caller output")
	}
	return i.BindCurrentKFMReferenceAt(root, source.BorrowKFM(), basePath)
}

func (i *CurrentImport) BindCurrentKFMReference(reference CurrentKFMReference, basePath string) (actor *CurrentActor, firstRebindAccepted bool, err error) {
	root := -1
	if i != nil {
		root = i.root
	}
	return i.BindCurrentKFMReferenceAt(root, reference, basePath)
}

func (i *CurrentImport) BindCurrentKFMReferenceAt(root int, reference CurrentKFMReference, basePath string) (actor *CurrentActor, firstRebindAccepted bool, err error) {
	if reference.IsNull() {

		return nil, false, unsupportedCurrent("actor creation requires a KFM")
	}
	if i != nil && i.actor != nil {
		return nil, false, errors.New("CURRENT import already owns an actor")
	}
	if err := reference.tool.setBasePath(basePath, true); err != nil {
		return nil, false, err
	}

	actor, err = newCurrentActorWithKFM(reference)
	actor.physicalKFMOrigin = i
	if i != nil && i.tree != nil {
		i.actor = actor
		i.tree.actors = append(i.tree.actors, actor)
	}
	if err != nil {
		return actor, false, err
	}
	firstRebindAccepted, err = actor.RebindBody(i, root)
	return actor, firstRebindAccepted, err
}

func newCurrentActorWithKFM(reference CurrentKFMReference) (*CurrentActor, error) {

	a := &CurrentActor{physicalActor: true, physicalCtorPhase: 1}
	if err := a.physicalKFM.Set(reference); err != nil {
		return a, err
	}
	a.physicalCtorPhase = 2
	if reference.tool != nil {
		a.definition = reference.tool.definition
	}
	if err := a.Reset(); err != nil {
		return a, err
	}
	a.physicalCtorPhase = 3
	return a, nil
}

func (a *CurrentActor) BorrowKFM() CurrentKFMReference {
	if a == nil {
		return CurrentKFMReference{}
	}
	return a.physicalKFM.Borrow()
}

func (a *CurrentActor) requireKFMAction(id uint16) error {
	if a.physicalCtorPhase != 0 {
		_, found, err := a.physicalKFM.Borrow().Action(id)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("%w %d", ErrAbsentAction, id)
		}
		return nil
	}
	if a.definition != nil {
		_, err := a.definition.Action(id)
		return err
	}
	return nil
}

func (a *CurrentActor) firstPhysicalKFMRebind(next *CurrentImport, root, master int) (bool, error) {
	if !next.physicalSource {
		return false, unsupportedCurrent("physical KFM Actor requires a SOURCE/native body")
	}
	if err := validatePhysicalActorBody(next, root, master); err != nil {
		return false, err
	}
	m := a.currentActorManager
	if m == nil {

		if err := a.Reset(); err != nil {
			return false, err
		}
		m = a.newCurrentManager(next, root, master)
		a.currentActorManager = m
		next.actor, next.managed = a, m.currentControllerBank
		if a.physicalKFMOrigin == nil {
			a.physicalKFMOrigin = next
			next.tree.actors = append(next.tree.actors, a)
		}
	} else if m.origin != next || m.body != root || m.master != master {
		return false, unsupportedCurrent("physical KFM Actor retains another interrupted first Rebind")
	}
	if err := a.constructPhysicalActor(); err != nil {
		return false, err
	}
	return true, nil
}

func (a *CurrentActor) requirePhysicalKFMBody() error {
	if a != nil && a.physicalCtorPhase != 0 && (a.physicalCtorPhase != 3 || a.physicalConstruction != 4) {
		return unsupportedCurrent("physical KFM Actor execution requires its completed first Rebind")
	}
	return nil
}
