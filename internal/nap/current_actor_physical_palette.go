// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"errors"
	"strings"
)

type currentPhysicalAVPalette struct {
	life                   currentAnimationLifetime
	scene                  *plotCurrentAV
	buckets                []*currentPhysicalAVPaletteEntry
	count                  uint32
	ownsKeys, bucketsFreed bool
}

type currentPhysicalAVPaletteEntry struct {
	next                *currentPhysicalAVPaletteEntry
	key                 currentCStringRead
	name                string
	value               *plotCurrentAV
	keyFreed, nodeFreed bool
	terminalKeyReleased bool
}

func newCurrentPhysicalAVPalette(scene *plotCurrentAV) *currentPhysicalAVPalette {
	return &currentPhysicalAVPalette{
		life:  currentAnimationLifetime{kind: "NiDefaultAVObjectPalette"},
		scene: scene, buckets: make([]*currentPhysicalAVPaletteEntry, 37), ownsKeys: true,
	}
}

func (p *currentPhysicalAVPalette) retain() error {
	if p == nil {
		return nil
	}
	return p.life.retain()
}

func currentPhysicalPaletteName(name string) string {
	if end := strings.IndexByte(name, 0); end >= 0 {
		return name[:end]
	}
	return name
}

func currentPhysicalPaletteBucket(name string) int {
	return int(currentCStringHash(name) % 37)
}

func currentPhysicalPaletteCStringBucket(name currentCStringRead) (int, error) {
	var hash uint32
	for at := uint32(0); ; at++ {
		ch, err := currentCStringByte(name, at)
		if err != nil {
			return 0, err
		}
		if ch == 0 {
			return int(hash % 37), nil
		}
		hash = hash*33 + uint32(int32(int8(ch)))
	}
}

func currentPhysicalPaletteCStringEqual(incoming, stored currentCStringRead) (bool, error) {
	for at := uint32(0); ; at++ {
		a, err := currentCStringByte(incoming, at)
		if err != nil {
			return false, err
		}
		b, err := currentCStringByte(stored, at)
		if err != nil {
			return false, err
		}
		if a != b {
			return false, nil
		}
		if a == 0 {
			return true, nil
		}
	}
}

func (p *currentPhysicalAVPalette) live() error {
	if p == nil || p.life.snapshot || p.life.terminal || p.life.retired || p.bucketsFreed || len(p.buckets) != 37 {
		return unsupportedCurrent("physical AV Palette lookup has no live table")
	}
	return nil
}

func (p *currentPhysicalAVPalette) lookupRawName(name *currentRawCString) (*plotCurrentAV, error) {
	return p.lookupCString(name)
}

func (p *currentPhysicalAVPalette) lookupCString(name currentCStringRead) (*plotCurrentAV, error) {
	if err := p.live(); err != nil {
		return nil, err
	}
	bucket, err := currentPhysicalPaletteCStringBucket(name)
	if err != nil {
		return nil, err
	}
	for entry := p.buckets[bucket]; entry != nil; entry = entry.next {
		if entry.nodeFreed {
			return nil, unsupportedCurrent("physical AV Palette lookup reached a freed entry")
		}
		equal, err := currentPhysicalPaletteCStringEqual(name, entry.key)
		if err != nil {
			return nil, err
		}
		if equal {
			return entry.value, nil
		}
	}
	if p.scene == nil {
		return nil, nil
	}
	scene := p.scene
	if scene.origin == nil || scene.origin.tree == nil || scene.replaced ||
		scene.effectLifetime == nil || scene.effectLifetime.terminal {
		return nil, unsupportedCurrent("physical AV Palette scene is not a live reached object")
	}
	root, err := scene.origin.Object(scene.occurrence)
	tree := scene.origin.tree
	if err != nil || !tree.valid(root) || tree.nodes[root] != scene {
		return nil, errors.New("physical AV Palette scene lost its actual tree identity")
	}
	text, err := currentCStringText(name)
	if err != nil {
		return nil, err
	}
	object := tree.Find(root, text)
	if object < 0 {
		return nil, nil
	}
	value := tree.nodes[object]
	if err := p.setCString(name, value); err != nil {
		return nil, err
	}
	return value, nil
}

func (p *currentPhysicalAVPalette) lookupObserved(name string) (*plotCurrentAV, error) {
	if p == nil || !p.life.snapshot || p.life.terminal || p.life.retired || p.bucketsFreed || len(p.buckets) != 37 {
		return nil, unsupportedCurrent("AV Palette observation has no copied live table")
	}
	name = currentPhysicalPaletteName(name)
	for entry := p.buckets[currentPhysicalPaletteBucket(name)]; entry != nil; entry = entry.next {
		if entry.name == name {
			return entry.value, nil
		}
	}
	return nil, nil
}

func (p *currentPhysicalAVPalette) releaseKey(entry *currentPhysicalAVPaletteEntry) error {
	if !p.ownsKeys {
		return nil
	}
	raw, ok := entry.key.(*currentRawCString)
	if !ok {
		return unsupportedCurrent("owned AV Palette key lacks its actual raw allocation")
	}
	if err := raw.release(); err != nil {
		return err
	}
	entry.keyFreed = true
	return nil
}

func (p *currentPhysicalAVPalette) copyKey(entry *currentPhysicalAVPaletteEntry, name currentCStringRead, value *plotCurrentAV) error {
	if p.ownsKeys {
		if name == nil {
			return unsupportedCurrent("owned AV Palette copy has no physical input pointer")
		}
		n, err := name.strlen()
		if err != nil {
			return err
		}
		raw := newCurrentRawCString(n + 1)
		entry.key, entry.keyFreed = raw, false
		if err := copyCurrentRawCStringBounded(raw, n+1, name); err != nil {
			entry.observeKey()
			return err
		}
	} else {
		entry.key, entry.keyFreed = name, false
	}
	entry.observeKey()
	entry.value = value
	return nil
}

func observedPaletteName(data []byte) string {
	if end := bytes.IndexByte(data, 0); end >= 0 {
		data = data[:end]
	}
	return string(data)
}

func currentPaletteCStringObservation(value currentCStringRead) string {
	switch key := value.(type) {
	case *currentRawCString:
		if key != nil && !key.freed {
			return observedPaletteName(key.known)
		}
	case currentStringPaletteCString:
		if key.buffer != nil && !key.buffer.freed {
			limit := uint64(key.buffer.size)
			if known := uint64(len(key.buffer.bytes)); known < limit {
				limit = known
			}
			if uint64(key.offset) < limit {
				return observedPaletteName(key.buffer.bytes[key.offset:limit])
			}
		}
	}
	return ""
}

func (entry *currentPhysicalAVPaletteEntry) observeKey() {
	entry.name = currentPaletteCStringObservation(entry.key)
}

func (entry *currentPhysicalAVPaletteEntry) releaseNode() {
	entry.value, entry.key = nil, nil
	entry.nodeFreed = true
}

func (p *currentPhysicalAVPalette) setCString(name currentCStringRead, value *plotCurrentAV) error {
	if err := p.live(); err != nil {
		return err
	}
	bucket, err := currentPhysicalPaletteCStringBucket(name)
	if err != nil {
		return err
	}
	slot := &p.buckets[bucket]
	for *slot != nil {
		entry := *slot
		if entry.nodeFreed {
			return unsupportedCurrent("physical AV Palette Set reached a freed entry")
		}
		equal, err := currentPhysicalPaletteCStringEqual(name, entry.key)
		if err != nil {
			return err
		}
		if equal {
			if value == nil {
				*slot = entry.next
				if err := p.releaseKey(entry); err != nil {
					return err
				}
				entry.releaseNode()
				p.count--
				return nil
			}
			if err := p.releaseKey(entry); err != nil {
				return err
			}
			return p.copyKey(entry, name, value)
		}
		slot = &entry.next
	}
	if value == nil {
		return nil
	}
	entry := new(currentPhysicalAVPaletteEntry)
	if err := p.copyKey(entry, name, value); err != nil {
		return err
	}
	entry.next = p.buckets[bucket]
	p.buckets[bucket] = entry
	p.count++
	return nil
}

func (p *currentPhysicalAVPalette) release() error {
	if p == nil {
		return nil
	}
	return p.life.release(func() error {

		if p.life.phase == 0 {
			if p.ownsKeys {
				for _, head := range p.buckets {
					for entry := head; entry != nil; {
						next := entry.next
						if !entry.terminalKeyReleased {
							if err := p.releaseKey(entry); err != nil {
								return err
							}
							entry.terminalKeyReleased = true
						}
						entry = next
					}
				}
			}
			p.life.phase = 1
		}
		if p.life.phase == 1 {

			for index := range p.buckets {
				for p.buckets[index] != nil {
					entry := p.buckets[index]
					p.buckets[index] = entry.next
					entry.releaseNode()
				}
			}
			p.count = 0
			p.life.phase = 2
		}
		p.bucketsFreed = true
		p.life.phase = 3
		p.life.retired = true
		return nil
	})
}
