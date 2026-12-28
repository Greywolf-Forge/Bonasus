// SPDX-License-Identifier: MIT
package nap

import "math"

type currentSourceTransformKeySaveFrame struct {
	present   bool
	freed     *uint8
	mask      uint8
	component string
}

func (f currentSourceTransformKeySaveFrame) readGuard() error {
	if !f.present || f.freed == nil {
		return unsupportedCurrent("SOURCE Transform %s Save lacks its captured allocation", f.component)
	}
	if *f.freed&f.mask != 0 {
		return unsupportedCurrent("SOURCE Transform %s Save read reached its retired captured allocation", f.component)
	}
	return nil
}

func currentTransformSaveReceiver(d *currentTransformData) error {
	if d == nil || d.life.snapshot || d.life.terminal || d.life.retired {
		return unsupportedCurrent("SOURCE Transform Data Save header read lacks its live physical receiver")
	}
	return nil
}

func currentSaveRotationCount(d *currentTransformData) uint32 {
	if d.value.Rotation.Mode == 4 {
		return 1
	}
	return uint32(len(d.value.Rotation.Keys))
}

func currentTransformSaveCount(d *currentTransformData, slot int) (uint32, error) {
	if err := currentTransformSaveReceiver(d); err != nil {
		return 0, err
	}
	track := &d.value.Rotation
	if slot == 1 {
		track = &d.value.Translation
	} else if slot == 2 {
		track = &d.value.Scale
	}
	if uint64(len(track.Keys)) > math.MaxUint32 {
		return 0, unsupportedCurrent("SOURCE Transform key Save exceeds its DWORD count")
	}
	if slot == 0 {
		return currentSaveRotationCount(d), nil
	}
	return uint32(len(track.Keys)), nil
}

func (s *currentSourceStream) saveTransformKeys(d *currentTransformData) error {
	if err := currentTransformSaveReceiver(d); err != nil {
		return err
	}
	tracks := [...]*KFTrack{&d.value.Rotation, &d.value.Translation, &d.value.Scale}
	names := [...]string{"rotation", "translation", "scale"}
	dimensions := [...]int{4, 3, 1}
	for slot, track := range tracks {
		count, err := currentTransformSaveCount(d, slot)
		if err != nil {
			return err
		}
		if err := s.saveU32(count); err != nil {
			return err
		}
		count, err = currentTransformSaveCount(d, slot)
		if err != nil {
			return err
		}
		if count == 0 {
			continue
		}
		if err := s.saveU32(track.Mode); err != nil {
			return err
		}
		count, err = currentTransformSaveCount(d, slot)
		if err != nil {
			return err
		}
		keys := track.Keys
		frame := currentSourceTransformKeySaveFrame{
			present: d.present&(1<<slot) != 0,
			freed:   &d.freed, mask: 1 << slot, component: names[slot],
		}
		mode := track.Mode
		if slot == 0 && mode == 4 {

			if count == 0 {
				continue
			}
			if count != 1 {
				return unsupportedCurrent("SOURCE XYZ Save requires its one captured physical block")
			}
			if err := s.saveTransformXYZKeys(&d.value.Euler, &d.xyzFreed, frame); err != nil {
				return err
			}
		} else {
			if count != uint32(len(keys)) {
				return unsupportedCurrent("SOURCE Transform Save lost its captured key count")
			}
			if err := s.saveKeyArrayWithReadGuard(keys, mode, dimensions[slot], frame.readGuard); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *currentSourceStream) saveTransformXYZKeys(axes *[3]KFTrack, freed *uint8, block currentSourceTransformKeySaveFrame) error {
	for axis := range axes {
		if err := block.readGuard(); err != nil {
			return err
		}
		track := &axes[axis]
		if uint64(len(track.Keys)) > math.MaxUint32 {
			return unsupportedCurrent("SOURCE XYZ axis Save exceeds its DWORD count")
		}
		if err := s.saveU32(uint32(len(track.Keys))); err != nil {
			return err
		}
		if err := block.readGuard(); err != nil {
			return err
		}
		if len(track.Keys) == 0 {
			continue
		}
		if err := s.saveU32(track.Mode); err != nil {
			return err
		}
		if err := block.readGuard(); err != nil {
			return err
		}
		if uint64(len(track.Keys)) > math.MaxUint32 {
			return unsupportedCurrent("SOURCE XYZ axis Save exceeds its DWORD count")
		}
		keys := track.Keys
		child := currentSourceTransformKeySaveFrame{
			present: len(keys) != 0, freed: freed,
			mask: 1 << axis, component: "XYZ axis",
		}
		mode := track.Mode
		if err := s.saveKeyArrayWithReadGuard(keys, mode, 1, child.readGuard); err != nil {
			return err
		}
	}
	return nil
}
