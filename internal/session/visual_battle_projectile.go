//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func projectileBattleSub(f *visualBattleFigure) (visualBattleSubReceiver, error) {
	if f == nil {
		return visualBattleSubReceiver{}, errors.New("battle: projectile figure is null")
	}
	r, ok := f.sub.(visualBattleSubReceiver)
	if !ok || r.sub == nil {
		return visualBattleSubReceiver{}, errors.New("battle: projectile lost its unit figure")
	}
	return r, nil
}

func (m *visualBattleMission) projectilePair(source *unitSubRuntime, sourceQuery unitSubQueries) (*visualBattleFigure, int32, bool, error) {
	for _, state := range [...]int32{1, 2, 0} {
		for _, item := range m.steps {
			step, ok := item.(*visualBattleChoreography)
			if !ok || step == nil {
				return nil, 0, false, errors.New("battle: projectile lost its animation step")
			}
			if step.state != state {
				continue
			}
			foundSource := false
			var other *visualBattleFigure
			for _, actor := range step.actors {
				if actor == nil {
					return nil, 0, false, errors.New("battle: projectile actor is null")
				}
				candidate, err := projectileBattleSub(actor.figure)
				if err != nil {
					return nil, 0, false, err
				}
				if candidate.sub == source {
					foundSource = true
					continue
				}
				q, err := candidate.query()
				if err != nil {
					return nil, 0, false, err
				}

				team, err := q.projectileVisualTeam()
				if err != nil {
					return nil, 0, false, err
				}
				sourceTeam, err := sourceQuery.projectileVisualTeam()
				if err != nil {
					return nil, 0, false, err
				}
				if team != sourceTeam {
					other = actor.figure
				}
			}
			if foundSource && other != nil {
				action, err := step.lastAction()
				return other, action, true, err
			}
		}
	}
	return nil, 0, false, nil
}

func (m *visualBattleMission) projectileTarget(e *ordinaryEffectInstance, source *unitSubRuntime) error {
	r, ok := m.calls.(visualBattleReceiver)
	if !ok || source == nil || source.owner == nil || source.owner.host != r.host {
		return errors.New("battle: projectile has no battle or unit")
	}
	q := r.host.unitFrameQueries(r.provider, source.owner.binding, source)
	if err := q.check(); err != nil {
		return err
	}
	other, action, paired, err := m.projectilePair(source, q)
	if err != nil {
		return err
	}

	var figure *visualBattleFigure
	for _, item := range m.figures {
		candidate, err := projectileBattleSub(item)
		if err != nil {
			return err
		}
		if candidate.sub == source {
			figure = item
			break
		}
	}
	if figure == nil {
		return errors.New("battle: projectile source figure is missing")
	}
	if paired && ((action == 0 || action == 1) && figure.flags&1 == 0 ||
		(action == 2 || action == 3) && figure.flags&1 != 0) {
		return m.projectileHitTarget(e, other, q)
	}

	var fallback missionUnit
	if !paired {
		fallback = m.units[int(figure.flags&1)]
	}
	e.projectile.fadeTail = false
	first, err := r.random()
	if err != nil {
		return err
	}
	angle := pc24.Mul(float64(first), float64(math.Float32frombits(0x40c90fdb)))
	sin, cos := pc24.CosThenSin(angle)
	second, err := r.random()
	if err != nil {
		return err
	}
	size, err := q.plotSize()
	if err != nil {
		return err
	}
	radius := pc24.Mul(pc24.Mul(float64(size), float64(second)), .5)
	offset := [3]float32{
		float32(pc24.Mul(float64(cos), radius)),
		float32(pc24.Mul(float64(sin), radius)),
		float32(pc24.Mul(0, radius)),
	}
	model, err := e.model.projectileLocal()
	if err != nil {
		return err
	}
	self, err := source.currentLocal()
	if err != nil {
		return err
	}
	var target [3]float32
	if paired {
		receiver, err := projectileBattleSub(other)
		if err != nil {
			return err
		}
		local, err := receiver.sub.currentLocal()
		if err != nil {
			return err
		}
		target = local.Translation
	} else {
		selected, err := r.query(fallback)
		if err != nil {
			return err
		}
		selected, err = selected.currentPlot()
		if err != nil {
			return err
		}
		target, err = selected.plotPoint()
		if err != nil {
			return err
		}
	}
	direction, err := battleWrapDelta(q, battleDifference(target, self.Translation))
	if err != nil {
		return err
	}
	direction, _ = presentation.NormalizeEntityDirectionPC24(direction)
	size, err = q.plotSize()
	if err != nil {
		return err
	}
	e.projectile.target = projectileScatterTarget(model.Translation, direction, offset, size)
	return nil
}

func (m *visualBattleMission) projectileHitTarget(e *ordinaryEffectInstance, figure *visualBattleFigure, sourceQuery unitSubQueries) error {
	e.projectile.fadeTail = true
	receiver, err := projectileBattleSub(figure)
	if err != nil {
		return err
	}
	q, err := receiver.query()
	if err != nil {
		return err
	}
	name, err := q.projectileAttachName()
	if err != nil {
		return err
	}
	sub := receiver.sub
	var node nap.CurrentAVReference
	if sub.root >= 0 {
		selected := sub.root
		if name != "" {
			found, err := sub.owner.tree.FindUnitShadowAttachNode(sub.root, name)
			if err != nil {
				return err
			}
			if found >= 0 {
				selected = found
			}
		}
		node, err = sub.owner.tree.AVReference(selected)
		if err != nil {
			return err
		}
	}
	if err := e.projectile.node.Set(node); err != nil {
		return err
	}
	local, err := sub.currentLocal()
	if err != nil {
		return err
	}
	point := local.Translation
	if sub.root >= 0 {
		root, err := sub.owner.tree.AVReference(sub.root)
		if err != nil {
			return err
		}
		point[2], err = root.ReadWorldBoundComponent(2)
		if err != nil {
			return err
		}
	}
	model, err := e.model.projectileLocal()
	if err != nil {
		return err
	}
	wrapped, err := battleWrapDelta(sourceQuery, battleDifference(point, model.Translation))
	if err != nil {
		return err
	}

	for i := range point {
		point[i] = float32(pc24.Add(float64(wrapped[i]), float64(model.Translation[i])))
	}
	e.projectile.target = point
	return nil
}
