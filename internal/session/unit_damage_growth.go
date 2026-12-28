//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/nap"
)

func (sub *unitSubRuntime) restoreDamage(point func() ([3]float32, error), call unitSubCall) (err error) {
	if sub.failed != nil {
		return sub.failed
	}
	defer func() { sub.fail(err) }()
	if err = sub.enqueue(unitSubCommand{kind: unitTemporaryHide, hidden: false}); err != nil {
		return err
	}
	if err = sub.enqueue(unitSubCommand{kind: unitAnimationMode, mode: 5}); err != nil {
		return err
	}
	if point == nil {
		return errors.New("Unit DAMAGE restore lacks its actual CvUnit plot point")
	}
	position, err := point()
	if err != nil {
		return err
	}
	if err = sub.enqueue(unitSubCommand{kind: unitPosition, position: formation.Figure{Point: position, Yaw: 0}}); err != nil {
		return err
	}
	if err = sub.enqueue(unitSubCommand{kind: unitAnimationMode, mode: 0}); err != nil {
		return err
	}
	if sub.owner == nil || sub.owner.parent == nil {
		return errors.New("Unit DAMAGE restore lacks its physical Parent fields")
	}
	if sub.owner.parent.Flags&0x20 != 0 && sub.owner.parent.Flags&0x40 == 0 {
		return nil
	}
	if err = sub.drainQueue(call); err != nil {
		return err
	}

	sub.fields.Visible(sub.owner.parent.Flags&0x20 != 0 && sub.fields.Flags&0x200 == 0)
	return sub.temporaryHide(sub.owner.parent.Flags&0x40 != 0, call)
}

func (sub *unitSubRuntime) animationMode(mode int32, call unitSubCall) error {
	if sub.failed != nil {
		return sub.failed
	}
	switch mode {
	case 0, 1:
		if err := sub.vm.Restore(sub.services(call)); err != nil || mode == 0 {
			return err
		}
		return sub.startPath(18, false, call)
	case 2, 3:
		if err := sub.vm.Retreat(sub.services(call)); err != nil || mode == 2 {
			return err
		}
		return sub.startPath(19, false, call)
	case 4:
		return sub.vm.ClearFadeLayers(sub.services(call))
	case 5:
		if sub.vm == nil {
			return nil
		}
		if err := sub.vm.ClearAllAdditionalLayers(); err != nil {
			return err
		}
		return sub.refreshAdditionalLayers(call)
	default:
		return &nap.UnsupportedCurrent{Operation: "Unit animation mode requires its reached source receiver"}
	}
}

func (sub *unitSubRuntime) refreshAdditionalLayers(call unitSubCall) error {
	if sub.vm != nil {
		if err := sub.vm.ClearAdditionalLayers(sub.services(call)); err != nil {
			return err
		}
		paths, err := call.queries.layers()
		if err != nil {
			return err
		}
		for _, path := range paths {
			if err := sub.vm.Additional(path, sub.services(call)); err != nil {
				return err
			}
		}
	}
	return nil
}
