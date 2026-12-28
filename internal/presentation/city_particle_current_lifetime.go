package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type cityParticleCurrentCall struct {
	kind      string
	cursor    *cityParticleInstance
	temporary nap.CurrentAVReference
	acquired  *nap.CurrentAsset
	local     nap.CurrentAVSlot
	failure   error
}

func (g *CityParticleGroup) startCurrentCall(kind string) error {
	if g == nil || g.head == nil || g.listRetired {
		return errors.New("City effect call lacks its constructed cache sentinel")
	}
	if g.currentCall != nil {
		return errors.Join(errors.New("City effect cache retains a stopped native call"), g.currentCall.failure)
	}
	g.currentCall = &cityParticleCurrentCall{kind: kind, cursor: g.first()}
	return nil
}

func (g *CityParticleGroup) CheckCurrentCallComplete() error {
	if g == nil {
		return errors.New("City terminal lacks its physical effect cache")
	}
	if g.currentCall != nil {
		return errors.Join(errors.New("City terminal retains an unfinished effect call"), g.currentCall.failure)
	}
	return nil
}

func (g *CityParticleGroup) currentCallFailure(err error) error {
	g.currentCall.failure = err
	return err
}

func (g *CityParticleGroup) detachCurrentEntry(entry *cityParticleInstance,
	currentGroup func() (nap.CurrentAVReference, error),
) error {
	if currentGroup == nil {
		return g.currentCallFailure(errors.New("City effect detach reached unavailable group+84"))
	}
	group, err := currentGroup()
	if err != nil {
		return g.currentCallFailure(err)
	}
	out, err := group.DetachChild(entry.currentRoot)
	g.currentCall.temporary = out
	if err != nil {
		return g.currentCallFailure(err)
	}
	if !out.IsNull() {
		if err := out.Release(); err != nil {
			return g.currentCallFailure(err)
		}
	}
	g.currentCall.temporary = nap.CurrentAVReference{}
	return nil
}

func (g *CityParticleGroup) clearCurrentListStorage() {
	oldFirst := g.head.next
	g.head.next = g.head
	g.head.previous = g.head
	g.count = 0
	for entry := oldFirst; entry != g.head; {
		next := entry.next
		delete(g.byName, entry.cacheName)
		entry.currentSystems = nil
		entry.currentRoot = nap.CurrentAVReference{}
		entry.ParticleInstance = nil
		entry.frame = nil
		entry.next, entry.previous = nil, nil
		entry = next
	}
}

func (g *CityParticleGroup) ClearCurrentEffects(currentGroup func() (nap.CurrentAVReference, error)) error {
	if err := g.startCurrentCall("clear"); err != nil {
		return err
	}
	for g.currentCall.cursor != nil {
		entry := g.currentCall.cursor
		if err := g.detachCurrentEntry(entry, currentGroup); err != nil {
			return err
		}
		g.currentCall.cursor = g.next(entry)
	}
	g.clearCurrentListStorage()
	g.currentCall = nil
	return nil
}

func (g *CityParticleGroup) DestroyCurrentCache() error {
	if g == nil || g.listRetired {
		return nil
	}
	if g.head == nil {
		return errors.New("City cache terminal has no constructed sentinel")
	}
	if g.currentCall != nil {
		return errors.Join(errors.New("City cache terminal retains an unfinished native call"), g.currentCall.failure)
	}
	g.clearCurrentListStorage()
	g.head = nil
	g.listRetired = true
	return nil
}

func (g *CityParticleGroup) DrainCurrentEffects(currentGroup func() (nap.CurrentAVReference, error), update func() error) error {
	if err := g.startCurrentCall("drain"); err != nil {
		return err
	}
	removed := false
	for g.currentCall.cursor != nil {
		entry := g.currentCall.cursor
		if !entry.stopped {
			g.currentCall.cursor = g.next(entry)
			continue
		}
		var active uint32
		for index := 0; index < len(entry.currentSystems); index++ {
			count, err := entry.currentSystems[index].ParticleSystemActiveCount()
			if err != nil {
				return g.currentCallFailure(err)
			}
			active += uint32(count)
		}
		if active != 0 {
			g.currentCall.cursor = g.next(entry)
			continue
		}
		if err := g.detachCurrentEntry(entry, currentGroup); err != nil {
			return err
		}
		next := g.next(entry)
		entry.previous.next = entry.next
		entry.next.previous = entry.previous
		delete(g.byName, entry.cacheName)
		entry.currentSystems = nil
		entry.currentRoot = nap.CurrentAVReference{}
		entry.ParticleInstance = nil
		entry.frame = nil
		entry.next, entry.previous = nil, nil
		g.count--
		removed = true
		g.currentCall.cursor = next
	}
	if removed {
		if update == nil {
			return g.currentCallFailure(errors.New("City drain reached unavailable final group Update"))
		}
		if err := update(); err != nil {
			return g.currentCallFailure(err)
		}
	}
	g.currentCall = nil
	return nil
}
