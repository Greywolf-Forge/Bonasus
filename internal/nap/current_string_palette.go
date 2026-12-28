// SPDX-License-Identifier: MIT
package nap

type currentStringPalette struct {
	life                       currentAnimationLifetime
	record                     int
	buffer                     *currentStringPaletteBuffer
	length, used               uint32
	loaded, linked, postLinked bool
}
type currentStringPaletteBuffer struct {
	size        uint32
	bytes       []byte
	read, freed bool
}

func newCurrentStringPalette() *currentStringPalette {
	return &currentStringPalette{life: currentAnimationLifetime{kind: "NiStringPalette"}, record: -1}
}
func (p *currentStringPalette) retain() error {
	if p == nil {
		return nil
	}
	return p.life.retain()
}
func (p *currentStringPalette) release() error {
	if p == nil {
		return nil
	}
	return p.life.release(func() error {

		if p.life.phase == 0 {
			if p.buffer != nil {
				p.buffer.freed = true
			}
			p.life.phase = 1
		}
		p.life.retired = true
		return nil
	})
}
