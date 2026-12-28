package presentation

import "errors"

func (g *CityParticleGroup) BeginCurrentEffects() error {
	if g == nil || g.head == nil || g.listRetired || g.currentCall != nil {
		return errors.New("City refresh lacks its live physical cache")
	}
	for entry := g.first(); entry != nil; entry = g.next(entry) {
		entry.seen = false
	}
	return nil
}

func (g *CityParticleGroup) StopUnseenCurrentEffects() error {
	if g == nil || g.head == nil || g.listRetired || g.currentCall != nil {
		return errors.New("City unseen-stop lacks its live physical cache")
	}
	for entry := g.first(); entry != nil; entry = g.next(entry) {
		if entry.seen || entry.stopped {
			continue
		}
		entry.stopped = true
		if err := setCurrentCityEmission(entry, false); err != nil {
			return err
		}
	}
	return nil
}
