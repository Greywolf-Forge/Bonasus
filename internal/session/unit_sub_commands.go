//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (h *services) unitPartial(binding *entityBinding, sub *unitSubRuntime, err error) error {
	if err == nil {
		return nil
	}
	var unsupported *nap.UnsupportedCurrent
	if !errors.As(err, &unsupported) {
		return err
	}
	if binding.UnitBody == nil || binding.UnitBody.runtime == nil {
		return err
	}
	if sub != nil {
		sub.fail(err)
	} else if binding.UnitBody.runtime.failed == nil {
		binding.UnitBody.runtime.failed = err
	}
	return binding.UnitBody.runtime.capture(h, binding.UnitBody)
}

func (sub *unitSubRuntime) textCommand(command presentation.UnitTextCommand, call unitSubCall) error {
	if err := call.queries.check(); err != nil {
		return err
	}
	switch command.Kind {
	case presentation.UnitTextSound:

		return sub.soundCommand(command, call)
	case presentation.UnitTextEffect:
		return sub.effectCommand(command, call)
	default:
		return errors.New("Unit text receiver received an unknown parsed command")
	}
}

func (h *services) unitDamage(call unitSubCall) error {
	q := call.queries
	if err := q.check(); err != nil {
		return err
	}
	runtime, err := q.binding.unitSubOwner()
	if err != nil {
		return err
	}
	return runUnitDamage(q.binding.unitDamageOverride, unitDamageCalls{
		Combat: q.combatUnit,
		Timer:  q.combatTimer,
		Flags:  func() uint32 { return runtime.parent.Flags },
		Desired: func() (int32, error) {

			single, err := ClientOption(q.provider, true, 0)
			if err != nil {
				return 0, err
			}
			desired, err := q.subAlive()
			if err != nil {
				return 0, err
			}
			if desired < 0 {
				return 0, errors.New("negative actual Unit sub-count")
			}
			if single && desired != 0 {
				desired = 1
			}
			return desired, nil
		},
		Active:     runtime.damageActiveCount,
		Additional: func() error { return h.unitDamageAdditional(q) },
		Ordinary: func(desired int32, active int) error {
			return runtime.damageOrdinary(desired, active, func(sub *unitSubRuntime) error {
				childCall := unitSubCall{queries: h.unitFrameQueries(q.provider, q.binding, sub)}
				return sub.temporaryHide(true, childCall)
			}, func(sub *unitSubRuntime) error {
				childCall := unitSubCall{queries: h.unitFrameQueries(q.provider, q.binding, sub)}
				return sub.restoreDamage(func() ([3]float32, error) {
					plot, err := childCall.queries.currentPlot()
					if err != nil {
						return [3]float32{}, err
					}
					point, err := plot.plotPoint()
					if err != nil {
						return [3]float32{}, err
					}
					return point, childCall.queries.check()
				}, childCall)
			}, func() error {
				return h.notifyCurrentUnit(q, -1)
			})
		},
	})
}

func (h *services) unitDamageAdditional(q unitSubQueries) error {
	child, err := q.body.runtime.damageSingleMember()
	if err != nil {
		return err
	}
	if child.association.source == nil && child.association.wrapper == nil {
		return nil
	}
	if child.vm == nil {
		return errors.New("Unit DAMAGE selected a Sub without its physical animation path")
	}
	childCall := unitSubCall{queries: h.unitFrameQueries(q.provider, q.binding, child)}
	return child.vm.Additional(2, child.services(childCall))
}

func (runtime *unitBodyRuntime) damageOrdinary(desired int32, active int, hide, restore func(*unitSubRuntime) error, notify func() error) error {
	for _, sub := range runtime.subs {
		if sub == nil {
			return errors.New("Unit DAMAGE found a null physical Sub")
		}
		if sub.fields.Flags&0x200 != 0 {
			sub.fields.Visible(false)
			sub.fields.Hidden(true)
		}
	}
	if int(desired) < active {

		for i := len(runtime.subs) - 1; i >= 0 && int(desired) < active; i-- {
			sub := runtime.subs[i]
			if sub == nil {
				return errors.New("Unit DAMAGE found a null physical Sub")
			}
			if sub.sourceKind != 0 || sub.fields.Flags&0x200 != 0 {
				continue
			}
			sub.fields.Flags |= 0x200
			sub.fields.Visible(false)
			if hide == nil {
				return errors.New("Unit DAMAGE lacks its physical Sub hide receiver")
			}
			if err := hide(sub); err != nil {
				return err
			}
			active--
		}

		return notify()
	}
	if int(desired) > active {

		for i := 0; i < len(runtime.subs) && int(desired) != active; i++ {
			sub := runtime.subs[i]
			if sub == nil {
				return errors.New("Unit DAMAGE found a null physical Sub")
			}
			if sub.sourceKind != 0 || sub.fields.Flags&0x200 == 0 {
				continue
			}
			sub.fields.Flags &^= 0x200
			sub.fields.Visible(true)
			if restore == nil {
				return errors.New("Unit DAMAGE lacks its physical Sub restore receiver")
			}
			if err := restore(sub); err != nil {
				return err
			}
			active++
		}

		return notify()
	}
	return nil
}

func (runtime *unitBodyRuntime) damageActiveCount() (int, error) {
	count := len(runtime.subs)
	for _, sub := range runtime.subs {
		if sub == nil {
			return 0, errors.New("Unit DAMAGE found a null physical Sub")
		}
		if sub.fields.Flags&0x200 != 0 {
			count--
		}
	}
	for _, sub := range runtime.subs {
		if sub.sourceKind == 1 {
			count--
		}
	}
	for _, sub := range runtime.subs {
		if sub.sourceKind == 2 {
			count--
		}
	}
	return count, nil
}

func (runtime *unitBodyRuntime) damageSingleMember() (*unitSubRuntime, error) {
	for _, sub := range runtime.subs {
		if sub == nil {
			return nil, errors.New("Unit DAMAGE found a null physical Sub")
		}
		if sub.fields.Flags&0x200 == 0 && sub.sourceKind == 0 {
			return sub, nil
		}
	}
	return nil, errors.New("Unit DAMAGE single-member census has no ordinary physical Sub")
}
