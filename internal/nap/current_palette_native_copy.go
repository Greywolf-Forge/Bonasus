// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (c *nativeInlineCopy) directPalette(source *currentPhysicalAVPalette) (*currentPhysicalAVPalette, error) {
	if source == nil || source.life.snapshot {
		return nil, unsupportedCurrent("native Palette Copy lacks its physical source")
	}
	if err := source.live(); err != nil {
		return nil, err
	}
	fresh := newCurrentPhysicalAVPalette(nil)
	c.paletteCopies[source] = fresh
	return fresh, nil
}

func (c *nativeInlineCopy) processPalette(source *currentPhysicalAVPalette) error {
	c.processed[source] = true
	fresh := c.paletteCopies[source]
	if fresh == nil {
		return unsupportedCurrent("native Palette Process has no registered copy")
	}
	if source.scene != nil {
		scene, err := c.controllerTarget(source.scene)
		if err != nil {
			return fmt.Errorf("Palette Scene: %w", err)
		}
		if scene == nil {

			return unsupportedCurrent("palette scene has no matching clone")
		}
		fresh.scene = scene
	}
	for bucket, head := range source.buckets {
		for entry := head; entry != nil; entry = entry.next {
			if entry.value == nil {
				continue
			}
			value, err := c.controllerTarget(entry.value)
			if err != nil {
				return fmt.Errorf("Palette bucket=%d key=%q: %w", bucket, entry.name, err)
			}
			if value != nil {
				if err = fresh.setCString(entry.key, value); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func finishRawCurrentPalette(palette *currentPhysicalAVPalette) error {
	if palette == nil {
		return nil
	}
	if palette.life.snapshot || palette.life.references != 0 {
		return unsupportedCurrent("native raw Palette terminal requires its actual ref0 allocation")
	}
	palette.life.terminal = true
	return palette.release()
}
