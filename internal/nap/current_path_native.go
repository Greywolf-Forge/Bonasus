// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func (c *nativeInlineCopy) createPath(source *currentTransformInterpolator) (*currentTransformInterpolator, error) {
	if c == nil || source == nil || source.path == nil || source.life.terminal || source.life.snapshot {
		return nil, unsupportedCurrent("native Path requires its live physical source/context")
	}
	fresh := newCurrentPathInterpolator()
	return fresh, c.copyPathMembers(source, fresh)
}

func (c *nativeInlineCopy) copyPathMembers(source, fresh *currentTransformInterpolator) error {
	if c == nil || source == nil || fresh == nil || source.path == nil || fresh.path == nil {
		return errors.New("native Path Copy lacks its actual source/destination")
	}
	if source == fresh || source.life.terminal || source.life.snapshot || fresh.life.terminal || fresh.life.snapshot {
		return unsupportedCurrent("native Path Copy requires distinct live physical allocations")
	}
	c.transformCopies[source] = fresh
	fresh.record = source.record
	return copyPathSuffix(source, fresh)
}

func copyPathSuffix(source, fresh *currentTransformInterpolator) error {
	old, next := source.path, fresh.path
	next.flags = old.flags
	if old.path.data != nil {
		ref, err := old.path.Borrow().CopyNative()
		if err != nil {
			return err
		}
		if err = next.path.Set(ref); err != nil {
			return err
		}
	}

	if old.percent.data != nil {
		ref, err := old.percent.Borrow().CopyNative()
		if err != nil {
			return err
		}
		if err = next.percent.Set(ref); err != nil {
			return err
		}
	}
	next.flags = next.flags&^4 | old.flags&4
	next.flags = next.flags&^8 | old.flags&8
	next.bankDirection = old.bankDirection
	next.flags = next.flags&^0x10 | old.flags&0x10
	if next.flags&0x10 != 0 && next.flags&1 != 0 {
		value, err := fresh.pathLength()
		if err != nil {
			return err
		}
		next.totalLength = float32(value)
		next.flags &^= 1
	}
	next.flags = next.flags&^0x20 | old.flags&0x20
	next.maxBankAngle = old.maxBankAngle
	next.smoothing = old.smoothing
	next.followAxis = old.followAxis
	next.flags = next.flags&^0x40 | old.flags&0x40
	next.flags = next.flags&^2 | old.flags&2
	if old.cache != nil {
		var count uint32
		if data := old.path.data; data != nil {
			if data.life.terminal || data.life.snapshot {
				return unsupportedCurrent("native Path cache reached unavailable Data count")
			}
			if uint64(len(data.track.Keys)) > math.MaxUint32 {
				return unsupportedCurrent("native Path key count exceeds its physical DWORD")
			}
			count = uint32(len(data.track.Keys))
		}

		allocationBytes := count * uint32(4)
		next.cache = &currentPathLengthCache{values: make([]float32, int(allocationBytes/4))}
		cache := old.cache
		if len(next.cache.values) != 0 {
			if cache == nil || cache.freed {
				return unsupportedCurrent("native Path cache copy reached unavailable SOURCE buffer")
			}

			copied := copy(next.cache.values, cache.values)
			if copied != len(next.cache.values) {
				return unsupportedCurrent("native Path cache copy reached missing SOURCE DWORD")
			}
		}
	}
	next.totalLength = old.totalLength

	fresh.loaded = source.loaded
	return nil
}

func (c *nativeInlineCopy) processPath(source *currentTransformInterpolator) error {
	if c == nil || source == nil || source.path == nil || source.life.terminal || source.life.snapshot {
		return unsupportedCurrent("native Path Process lacks its live physical source/context")
	}
	c.processed[source] = true
	if data := source.path.path.data; data != nil {
		if err := c.processPathData(data); err != nil {
			return err
		}
	}
	if data := source.path.percent.data; data != nil {
		if err := c.processPathData(data); err != nil {
			return err
		}
	}
	return nil
}

func (c *nativeInlineCopy) processPathData(data *currentKeyData) error {
	if data.life.terminal || data.life.snapshot {
		return unsupportedCurrent("native Path Process reached unavailable SOURCE Data")
	}
	if data.life.kind != "NiPosData" && data.life.kind != "NiFloatData" {
		return unsupportedCurrent("native Path Process reached an unqualified Data.v28")
	}
	c.processed[data] = true
	return nil
}
