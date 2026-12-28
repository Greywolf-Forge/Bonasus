// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type UnitPathEntry struct {
	Code      int32
	Parameter float32
}

type UnitPathQueries interface {
	PathEntries(int32) ([]UnitPathEntry, error)
	PathMission(int32) (bool, error)
	CategoryBase(int32) (int32, error)
	CategoryDefault(int32) (int32, error)
	RandomFloat() (float32, error)
	IsRanged() (bool, error)
	DamageStates() (int32, error)
	DamageFraction() (float64, error)
	TextCallbackDisabled() (bool, error)
}

type UnitPathServices struct {
	Queries UnitPathQueries

	SelectFrozen func(uint16) error

	Command func(UnitTextCommand) error
}

type unitAnimationDefinition interface {
	currentKFResources
	Action(uint16) (nap.KFMSequence, bool, error)
	ActionIDs() ([]uint16, error)
}

type UnitAnimationPath struct {
	*CurrentAnimationWrapper
	current                 *nap.CurrentImport
	definition              unitAnimationDefinition
	path                    int32
	selected                uint16
	cursor                  int
	fpr                     float32
	branch                  bool
	cas, override           int32
	restartSame, additional bool
}

func NewUnitAnimationPath(actor *nap.CurrentActor, assets *nap.CurrentAssets, pageMax int32) (*UnitAnimationPath, error) {
	if actor == nil || assets == nil || actor.BorrowKFM().IsNull() {
		return nil, errors.New("Unit animation requires its physical Actor, Tool and graphics asset owner")
	}
	wrapper, err := NewCurrentAnimationWrapper(actor, assets, pageMax)
	if err != nil {
		return nil, err
	}
	return NewAnimationPathContext(wrapper)
}

func NewAnimationPathContext(wrapper *CurrentAnimationWrapper) (*UnitAnimationPath, error) {
	if wrapper == nil || wrapper.actor == nil || wrapper.assets == nil || wrapper.actor.BorrowKFM().IsNull() {
		return nil, errors.New("animation context requires its existing physical wrapper and Tool")
	}
	return animationPathContext(wrapper, wrapper.actor.BorrowKFM()), nil
}

func animationPathContext(wrapper *CurrentAnimationWrapper, definition unitAnimationDefinition) *UnitAnimationPath {
	return &UnitAnimationPath{CurrentAnimationWrapper: wrapper, definition: definition,
		path: -1, selected: nap.CurrentNoSequence, branch: true, override: -1, restartSame: true}
}

func newUnitAnimationPath(wrapper CurrentAnimationWrapper, definition unitAnimationDefinition) *UnitAnimationPath {
	return animationPathContext(&wrapper, definition)
}

func (v *UnitAnimationPath) Actor() *nap.CurrentActor {
	if v == nil || v.CurrentAnimationWrapper == nil {
		return nil
	}
	return v.actor
}

func (v *UnitAnimationPath) Rebind(next *nap.CurrentImport, root int) (bool, error) {
	if v == nil || v.CurrentAnimationWrapper == nil || v.actor == nil {
		return false, errors.New("Unit rebind has no retained Actor")
	}
	if v.failed != nil {
		return false, fmt.Errorf("Unit rebind retains a failed prefix: %w", v.failed)
	}
	bound, err := v.actor.RebindBody(next, root)
	if err != nil {
		return false, v.failure(err)
	}
	if bound {
		v.current = next
	}
	return bound, nil
}

func (v *UnitAnimationPath) DefinesSequence(id uint16) (bool, error) {
	if v == nil || v.definition == nil {
		return false, errors.New("Unit freeze lookup has no physical Tool")
	}
	_, found, err := v.definition.Action(id)
	return found, err
}

func (v *UnitAnimationPath) writable(s UnitPathServices) error {
	if v == nil || v.CurrentAnimationWrapper == nil || v.actor == nil {
		return errors.New("Unit animation has no bound CURRENT actor")
	}
	if v.failed != nil {
		return fmt.Errorf("Unit animation retains a failed source prefix: %w", v.failed)
	}
	if s.Queries == nil || s.SelectFrozen == nil {
		return errors.New("Unit animation lacks its reached SDK/frozen receiver")
	}
	return nil
}

func (v *UnitAnimationPath) Start(path int32, s UnitPathServices) error {
	if err := v.writable(s); err != nil {
		return err
	}
	if path == -1 {
		return nil
	}
	v.path, v.cursor = path, 0
	return v.failure(v.continuePath(false, s))
}
func (v *UnitAnimationPath) Continue(s UnitPathServices) error {
	if err := v.writable(s); err != nil {
		return err
	}
	return v.failure(v.continuePath(false, s))
}
func (v *UnitAnimationPath) Additional(path int32, s UnitPathServices) error {
	if err := v.writable(s); err != nil {
		return err
	}
	oldPath, oldCursor := v.path, v.cursor
	v.additional, v.path, v.cursor = true, path, 0
	if err := v.continuePath(false, s); err != nil {
		return v.failure(err)
	}
	v.path, v.cursor = oldPath, oldCursor
	return nil
}

func (v *UnitAnimationPath) continuePath(selectedStop bool, s UnitPathServices) error {
	if v.path == -1 {
		return nil
	}
	for {
		entries, err := s.Queries.PathEntries(v.path)
		if err != nil {
			return err
		}
		if v.cursor < 0 || v.cursor > len(entries) {
			return errors.New("Unit animation cursor is outside current SDK vector")
		}
		iterations := 0
		for v.cursor < len(entries) {
			entry := entries[v.cursor]
			advance := true
			if entry.Code >= 1001 && entry.Code <= 1013 {
				advance, err = v.execute(entry, len(entries), s)
				if err != nil {
					return err
				}
			} else {
				if selectedStop {
					return nil
				}
				id, err := v.resolve(entry.Code, s)
				if err != nil {
					return err
				}
				if id != nap.CurrentNoSequence {
					if err := s.SelectFrozen(id); err != nil {
						return err
					}
					switch {
					case v.additional:

						if _, err := v.actor.ActivateAdditionalSequence(id, nap.CurrentActivation{Priority: 1, Weight: 1}); err != nil {
							return err
						}
					case v.actor.State().Current == id && v.restartSame:
						if err := v.request(id); err != nil {
							return err
						}
						mission, err := s.Queries.PathMission(v.path)
						if err != nil {
							return err
						}
						if mission {
							if err := v.actor.ResetSequenceOffset(id); err != nil {
								return err
							}
						}
						v.actor.MarkCallbacksDirty()
						selectedStop = true
					default:
						layer, err := v.layer(id, []int32{9, 16}, true, s)
						if err != nil {
							return err
						}
						if layer {
							if _, err := v.actor.ActivateAdditionalSequence(id, nap.CurrentActivation{Priority: 2, Weight: 1}); err != nil {
								return err
							}
						} else {
							if err := v.request(id); err != nil {
								return err
							}
							v.selected = id
						}
						selectedStop = true
					}
				}
			}
			if advance {
				v.cursor++
			}
			iterations++
			if iterations > 500 {
				return nil
			}
		}
		if !v.additional {
			mission, err := s.Queries.PathMission(v.path)
			if err != nil {
				return err
			}
			if !mission {
				v.cursor = 0

				if len(entries) == 0 {
					return errors.New("Unit animation reached an empty recursive non-mission path")
				}
				continue
			}
		}
		v.additional = false
		return nil
	}
}

func (v *UnitAnimationPath) setCAS(value int32) { v.cas = max(0, value%32) }
func unitPathFinite(value float64) bool         { return !math.IsNaN(value) && !math.IsInf(value, 0) }
func unitRoundHalfToZero(value float64) float64 {
	integral, fraction := math.Modf(value)
	if fraction > .5 {
		return integral + 1
	}
	if fraction < -.5 {
		return integral - 1
	}
	return integral
}
func (v *UnitAnimationPath) execute(e UnitPathEntry, size int, s UnitPathServices) (bool, error) {
	if !unitPathFinite(float64(e.Parameter)) {
		return false, errors.New("nonfinite SDK AnimationPath operand")
	}
	setFPR := func(value float32) error {
		if !unitPathFinite(float64(value)) {
			return errors.New("nonfinite AnimationPath FPR")
		}
		v.fpr = min(1, max(0, value))
		return nil
	}
	switch e.Code {
	case 1001:
		value, err := s.Queries.RandomFloat()
		if err != nil {
			return false, err
		}
		return true, setFPR(value)
	case 1002:
		return true, setFPR(e.Parameter)
	case 1003:
		epsilon := float64(math.Float32frombits(0x3ba3d70a))
		p := float64(e.Parameter)
		v.branch = !(pc24.Sub(p, epsilon) < 0 && pc24.Add(p, epsilon) > 0)
	case 1004:
		return true, setFPR(float32(pc24.Add(float64(e.Parameter), float64(v.fpr))))
	case 1005:
		v.branch = v.fpr > e.Parameter
	case 1006:
		v.branch = v.fpr < e.Parameter
	case 1007:
		return true, setFPR(float32(pc24.Mul(float64(v.cas+1), .03125)))
	case 1008:
		remainder := v.fpr
		if remainder == 1 {
			remainder = 0
		}
		v.setCAS(int32(pc24.Mul(float64(remainder), 31)))
	case 1009:
		if !v.branch {
			return true, nil
		}
		delta := unitRoundHalfToZero(float64(e.Parameter))
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return false, errors.New("AnimationPath SKIP exceeds source signed pointer displacement")
		}
		next := int64(v.cursor) + int64(delta)
		if next < 0 || next >= int64(size) {
			v.cursor = 0
		} else {
			v.cursor = int(next)
		}
		return false, nil
	case 1010:
		v.setCAS(v.cas + 1)
	case 1011:
		ranged, err := s.Queries.IsRanged()
		if err != nil {
			return false, err
		}
		v.branch = ranged
	case 1012:

		ids := v.actor.State().AdditionalSequences
		for i := len(ids) - 1; i >= 0; i-- {
			damage, err := v.layer(ids[i], []int32{2}, false, s)
			if err != nil {
				return false, err
			}
			if damage {
				if _, err := v.actor.StopAdditionalSequence(ids[i], 0); err != nil {
					return false, err
				}
				if err := v.unload(ids[i], false); err != nil {
					return false, err
				}
			}
		}
	case 1013:
		v.branch = false
		states, err := s.Queries.DamageStates()
		if err != nil {
			return false, err
		}
		if states <= 0 {
			return true, nil
		}
		fraction, err := s.Queries.DamageFraction()
		if err != nil {
			return false, err
		}
		rounded := unitRoundHalfToZero(pc24.Mul(float64(states-1), fraction))
		if !unitPathFinite(rounded) || rounded < math.MinInt32 || rounded > math.MaxUint32 {
			return false, errors.New("AnimationPath damage CAS exceeds qualified FISTP low32 range")
		}
		v.setCAS(int32(uint32(int64(rounded))))
		v.branch = true
	}
	return true, nil
}
