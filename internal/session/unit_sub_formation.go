//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/terrain"
)

func (h *services) setupCurrentUnitBody(p gamecore.Provider, b *entityBinding) (err error) {
	if b.unitFields.Flags&1 != 0 {
		return nil
	}
	id, err := unitSDKIdentity(p, b.sdk)
	if err != nil {
		return err
	}
	if h.entities.bodyGeneration == ^uint64(0) {
		return errors.New("unit body generation overflow")
	}
	var previous uint64
	if b.UnitBody != nil {
		previous = b.UnitBody.Generation
		if err := b.UnitBody.runtime.retire(); err != nil {
			return err
		}
	}
	h.entities.bodyGeneration++
	body := &UnitBody{Unit: id, Serial: b.Serial, Generation: h.entities.bodyGeneration, InitialSequence: -1, MoveSequences: [3]int{-1, -1, -1}, Formation: -1}
	b.UnitBody = body
	b.Removed = false
	defer func() {

		h.entities.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitSetup, Current: body.runtime != nil, Serial: b.Serial, Generation: body.Generation, PreviousGeneration: previous, Members: len(body.Members)})
		h.entities.visualRevision++
		if body.runtime != nil {
			body.runtime.journalPublished = true
			if err != nil {
				err = h.unitPartial(b, nil, err)
			}
			if captureErr := body.runtime.capture(h, body); captureErr != nil {
				err = errors.Join(err, captureErr)
			}
		}
	}()
	if err = h.newUnitBodyRuntime(b, func() (float32, error) {
		return detailFloat(p, "EFFECT_DEFAULT_SIZE")
	}); err != nil {
		return err
	}
	q := h.unitFrameQueries(p, b, nil)
	single, err := ClientOption(p, true, 0)
	if err != nil {
		return err
	}
	body.Single = single
	size, err := q.groupSize()
	if err != nil {
		return err
	}
	body.SourceSize = int(size)
	count, err := q.groupDefinitions()
	if err != nil {
		return err
	}
	if size <= 0 || count <= 0 {
		return &nap.UnsupportedCurrent{Operation: "Unit ordinary constructor reached an empty group/size source"}
	}
	if err = h.ensureFormations(p); err != nil {
		return err
	}
	_, err = formation.GroupsWithQueries(int(size), int(count), single,
		func(group int) (int, error) { n, e := q.groupRequired(int32(group)); return int(n), e },
		func(_, _ int) (float32, error) { return q.RandomFloat() },
		func(group int) error { return h.appendUnitSub(p, b, group) })
	if err != nil {
		return err
	}
	q, err = q.currentPlot()
	if err != nil {
		return err
	}
	if q.plot == 0 {
		return errors.New("Unit constructor has no actual plot")
	}
	if err = h.positionCurrentUnitParent(q); err != nil {
		return err
	}
	if len(body.runtime.subs) > 0 {
		event := body.runtime.subs[0].defaultEvent
		facing, e := q.facing()
		if e != nil {
			return e
		}
		if err = h.layoutCurrentUnit(q, event, facing, true, false); err != nil {
			return err
		}
	}
	if err = body.runtime.tree.PrepareUnitProperties(body.runtime.parentRoot); err != nil {
		return err
	}
	if err = body.runtime.tree.RefreshLightScopes(body.runtime.parentRoot); err != nil {
		return err
	}
	mission, err := h.currentUnitMission(q)
	if err != nil {
		return err
	}
	if _, err = q.missionEvent(44); err != nil {
		return err
	}
	if err = h.unitDamage(unitSubCall{queries: q}); err != nil {
		return err
	}
	if err = h.notifyCurrentUnit(q, mission); err != nil {
		return err
	}
	body.Health, err = newUnitHealth(p)
	if err != nil {
		return err
	}
	return h.setupUnitParentHealth(q)
}

func (h *services) currentUnitMission(q unitSubQueries) (int32, error) {
	waiting, err := q.waiting()
	if err != nil {
		return 0, err
	}
	if waiting && q.binding.unitFields.Flags&0x80 == 0 {
		return 5, nil
	}

	return runUnitCurrentBuild(q.buildType, q.buildMission)
}

func (h *services) unitPlacementOwner(q unitSubQueries) (*unitBodyRuntime, error) {
	if h == nil || q.host != h || !q.parent || q.binding == nil {
		return nil, errors.New("Unit placement lacks its Parent query")
	}
	if err := q.check(); err != nil {
		return nil, err
	}
	runtime, err := q.binding.unitSubOwner()
	if err != nil {
		return nil, err
	}
	if runtime.generation == 0 && (q.body != nil || h.plots.requested || h.render.live) {
		return nil, errors.New("Unit placement lacks its actual BODY/runtime")
	}
	return runtime, nil
}

func (h *services) positionCurrentUnitParent(q unitSubQueries) error {
	runtime, err := h.unitPlacementOwner(q)
	if err != nil {
		return err
	}
	y, err := q.plotPointY()
	if err != nil {
		return err
	}
	x, err := q.plotPointX()
	if err != nil {
		return err
	}
	point := [3]float32{x, y, 0}

	if runtime.generation == 0 {
		return h.positionUnitParent(q.binding, point)
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok || relief == nil {
		return errors.New("Unit parent position lacks actual terrain")
	}
	water := relief.WaterElevation()
	height, err := relief.HeightAt(point, false)
	if err != nil {
		return err
	}
	if height < water {
		height = water
	}
	point[2] = unitSubAdd(point[2], height)
	local, err := runtime.tree.Local(runtime.parentRoot)
	if err != nil {
		return err
	}
	if local.Translation != point {
		local.Translation = point
		if err := runtime.tree.SetLocal(runtime.parentRoot, local); err != nil {
			return err
		}
		runtime.parent.Flags |= 2
		if err := relocateEntitySpatial(h, q.binding.unitSpatialOwner, q.binding.unitSpatial, runtime.parent, point); err != nil {
			return err
		}
	}
	q.binding.unitParent = unitParentPosition{point: point, placed: true}
	return nil
}

func (h *services) unitFormationPlacement(q unitSubQueries, facing int32, figures int) (formation.Placement, error) {
	var place formation.Placement
	size, err := q.plotSize()
	if err != nil {
		return place, err
	}
	place.PlotSize = size
	spacing, err := q.spacing()
	if err != nil {
		return place, err
	}
	place.Spacing = spacing
	limit, err := q.selectionLimit()
	if err != nil {
		return place, err
	}
	index, err := q.selectionIndex(limit)
	if err != nil {
		return place, err
	}
	count, err := q.selectionCount()
	if err != nil {
		return place, err
	}
	place.SelectionIndex, place.SelectionCount = int(index), int(min(limit, count))

	if figures == 0 {
		return place, nil
	}
	place.Origin, err = q.plotPoint()
	if err != nil {
		return place, err
	}
	place.South, err = q.directionAngle(4)
	if err != nil {
		return place, err
	}
	place.Facing, err = q.directionAngle(facing)
	return place, err
}
func (h *services) activeCurrentSubs(q unitSubQueries) ([]*unitSubRuntime, error) {
	if err := q.check(); err != nil {
		return nil, err
	}
	runtime, err := q.binding.unitSubOwner()
	if err != nil {
		return nil, err
	}
	var active []*unitSubRuntime
	for _, sub := range runtime.subs {
		if sub == nil {
			return nil, errors.New("Unit command reached a null physical Sub")
		}
		if sub.fields.Flags&0x200 == 0 {
			active = append(active, sub)
		}
	}
	return active, nil
}
func currentPredictions(subs []*unitSubRuntime) ([]formation.Figure, error) {
	out := make([]formation.Figure, len(subs))
	for index, sub := range subs {
		v, err := sub.predicted()
		if err != nil {
			return nil, err
		}
		out[index] = v
	}
	return out, nil
}

func (h *services) layoutCurrentUnit(q unitSubQueries, event, facing int32, position, chained bool) error {
	return h.layoutCurrentUnitSource(q, event, facing, position, chained, nil)
}

func (h *services) layoutCurrentUnitSource(q unitSubQueries, event, facing int32, position, chained bool, readPlot func() (unitSubQueries, error)) error {
	if readPlot != nil {
		if err := q.check(); err != nil {
			return err
		}
		runtime, err := q.binding.unitSubOwner()
		if err != nil {
			return err
		}
		count, err := runtime.damageActiveCount()
		if err != nil || count <= 0 {
			return err
		}
		q, err = readPlot()
		if err != nil || q.plot == 0 {
			return err
		}
	}
	active, err := h.activeCurrentSubs(q)
	if err != nil {
		return err
	}
	if len(active) == 0 {
		return nil
	}
	row, name, err := h.currentUnitFormation(q, event, active)
	if err != nil {
		return err
	}
	if readPlot != nil {
		q, err = readPlot()
		if err != nil {
			return err
		}
	} else if q.plot == 0 {
		return nil
	}
	plan, err := h.currentUnitFormationTargets(q, row, active, facing, position, chained)
	if err != nil {
		return err
	}
	place, before, targets, order := plan.place, plan.before, plan.targets, plan.order
	var period [2]float32
	if !position {
		relief, ok := h.landscape.(*terrain.Relief)
		if !ok || relief == nil {
			return errors.New("Unit movement lacks actual map domain")
		}
		period, err = relief.CurrentMovementPeriod()
		if err != nil {
			return err
		}
	}
	for _, index := range order {
		sub := active[index]
		target := targets[index]
		if !position && !chained && target == before[index] {
			continue
		}
		child := h.unitFrameQueries(q.provider, q.binding, sub)
		if position {
			if err := sub.enqueue(unitSubCommand{kind: unitPosition, position: target}); err != nil {
				return err
			}
			random, err := child.RandomFloat()
			if err != nil {
				return err
			}
			if !unitSubFinite(random) || random < 0 || random > 1 {
				return errors.New("Unit position warmup draw outside source domain")
			}
			remaining := float32(pc24.Add(pc24.Mul(float64(random), 3), 1))

			if err := sub.enqueue(unitSubCommand{kind: unitWarmup, path: 0, remaining: remaining}); err != nil {
				return err
			}
			q.body.Warmups[sub.ordinal] = remaining
		} else {
			size, err := child.plotSize()
			if err != nil {
				return err
			}
			speed, err := child.animationSpeed()
			if err != nil {
				return err
			}
			actualSpeed := float32(pc24.Mul(float64(speed), float64(size)))
			if len(sub.queue) == 0 {
				random, err := child.RandomFloat()
				if err != nil {
					return err
				}
				if !unitSubFinite(random) || random < 0 || random > 1 {
					return errors.New("Unit movement delay outside source ASync domain")
				}
				if err := sub.enqueue(unitSubCommand{kind: unitDelay, duration: float32(pc24.Mul(float64(random), .5))}); err != nil {
					return err
				}
			}
			err = sub.appendFormationMove(target, actualSpeed, period, chained)
			if err != nil {
				return err
			}
			if chained {
				sub.notify(event)
			}
		}
		q.body.Members[sub.ordinal] = target
	}
	coords, err := q.plotCoordinates()
	if err != nil {
		return err
	}
	oldPlot := [2]int{q.body.X, q.body.Y}
	q.body.X, q.body.Y = coords[0], coords[1]
	q.body.PlotSize, q.body.Formation, q.body.Event, q.body.formationType = place.PlotSize, row.ID, int(event), name
	if q.body.runtime.journalPublished {
		h.entities.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitMove, Current: true, Serial: q.body.Serial, Generation: q.body.Generation, Travel: &formation.Travel{Place: position, FromPlot: oldPlot, ToPlot: coords, PlotSize: place.PlotSize, From: before, To: targets}})
	}
	h.entities.visualRevision++
	return q.body.runtime.capture(h, q.body)
}

func (h *services) placeCurrentUnit(b *entityBinding, x, y int, moving bool) error {
	p := activeClient.Load().provider
	q := h.unitFrameQueries(p, b, nil)
	var err error
	q, err = q.plotAt(x, y)
	if err != nil {
		return err
	}
	return h.placeCurrentUnitPlot(q, moving, func() error { return h.placeCurrentUnit(b, x, y, false) })
}

func (h *services) placeCurrentUnitPlot(q unitSubQueries, moving bool, fallback func() error) error {
	if err := h.positionCurrentUnitParent(q); err != nil {
		return err
	}
	var err error
	if moving {
		q, err = q.currentGroup()
		if err != nil {
			return err
		}
		limit, err := q.selectionLimit()
		if err != nil {
			return err
		}
		index, err := q.groupIndex(limit)
		if err != nil {
			return err
		}
		selected := q.binding.unitFields.Flags&0x80 != 0
		if !(index == 0 || selected && index >= 0 && index < limit) {

			if fallback == nil {
				return errors.New("unit: formation update is missing")
			}
			return fallback()
		}
	}
	active, err := h.activeCurrentSubs(q)
	if err != nil {
		return err
	}
	if len(active) == 0 {
		return nil
	}
	event := active[0].defaultEvent
	if moving {
		invisible, err := q.invisible()
		if err != nil {
			return err
		}
		if !invisible {
			if err := q.binding.setUnitHidden(false); err != nil {
				return err
			}
		}
		event, err = q.missionEvent(42)
		if err != nil {
			return err
		}
	}
	facing, err := q.facing()
	if err != nil {
		return err
	}
	return h.layoutCurrentUnit(q, event, facing, !moving, moving)
}

func (h *services) notifyCurrentUnit(q unitSubQueries, mission int32) error {
	_, err := h.observeCurrentNotify(q, mission)
	return err
}
func (h *services) observeCurrentNotify(q unitSubQueries, mission int32) (out unitNotifyObservation, err error) {
	if err = q.check(); err != nil {
		return out, err
	}
	if q.body != nil && q.body.runtime != nil && q.body.runtime.failed != nil {
		return out, q.body.runtime.failed
	}
	if mission == -1 {
		actual, e := h.currentUnitMission(q)
		if e != nil {
			return out, e
		}
		if actual == -1 {
			return out, errors.New("Unit CURRENT resolved an absent recursive mission")
		}
		return h.observeCurrentNotify(q, actual)
	}
	return runUnitNotify(mission, func(mission int32) (int32, error) {
		if mission == 33 {
			build, err := q.buildType()
			if err != nil {
				return 0, err
			}
			return q.buildEvent(build)
		}
		return q.missionEvent(mission)
	}, unitNotifyDefaultCalls{
		NotifySub: func(index int, event int32) (bool, error) {

			runtime, err := q.binding.unitSubOwner()
			if err != nil {
				return false, err
			}
			if index >= len(runtime.subs) {
				return false, nil
			}
			sub := runtime.subs[index]
			if sub == nil {
				return false, errors.New("Unit Notify reached an absent physical Sub")
			}
			sub.notify(event)
			return true, nil
		},
		Facing: q.facing,
		Layout: func(event, facing int32) error {
			plot, err := q.currentPlot()
			if err != nil {
				return err
			}
			return h.layoutCurrentUnit(plot, event, facing, false, false)
		},
	}, func(mission, event int32) error {
		switch mission {
		case 37:
			return h.beginCurrentUnitCombat(q, event)
		case 38:
			return h.endCurrentUnitCombat(q)
		case 44:
			return h.unitDamage(unitSubCall{queries: q})
		case 45, 46:
			return h.notifyCurrentSelection(q, mission)
		default:
			return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Unit Notify reached mission %d", mission)}
		}
	})
}

func (h *services) notifyCurrentSelection(q unitSubQueries, mission int32) error {
	fields := &q.binding.unitFields
	if mission == 46 {
		if fields.Flags&0x100 == 0 {
			return nil
		}
		contains, err := h.unitMissionContains(q)
		if err != nil {
			return err
		}
		if contains {
			return nil
		}
		fields.Flags &^= 0x100
	}

	if q.body == nil || q.body.runtime == nil {
		return q.check()
	}
	active, err := h.activeCurrentSubs(q)
	if err != nil {
		return err
	}
	if len(active) == 0 {
		return nil
	}
	if mission == 45 {
		limit, err := q.selectionLimit()
		if err != nil {
			return err
		}
		index, err := q.selectionIndex(limit)
		if err != nil {
			return err
		}
		count, err := q.selectionCount()
		if err != nil {
			return err
		}
		bounded := min(limit, count)
		if index < 0 || index >= bounded || bounded <= 1 {
			return nil
		}
		contains, err := h.unitMissionContains(q)
		if err != nil {
			return err
		}
		if contains {
			return nil
		}
	}
	event := active[0].defaultEvent
	facing, err := q.facing()
	if err != nil {
		return err
	}
	q, err = q.currentPlot()
	if err != nil {
		return err
	}
	if err := h.layoutCurrentUnit(q, event, facing, false, false); err != nil {
		return err
	}
	if mission == 45 {
		fields.Flags |= 0x100
	}
	return nil
}

func (h *services) executeCurrentUnit(q unitSubQueries, seconds float32, combat bool) error {
	if err := q.check(); err != nil {
		return err
	}
	if q.body.runtime.failed != nil {
		return q.body.runtime.failed
	}
	comparison := seconds
	if !combat {
		pad, err := q.animationPad()
		if err != nil {
			return err
		}
		comparison = float32(pc24.Add(float64(pad), float64(seconds)))
	}
	speed, err := q.animationSpeed()
	if err != nil {
		return err
	}
	if !unitSubFinite(speed) || speed <= 0 || !unitSubFinite(comparison) {
		return errors.New("Unit ExecuteMove has invalid actual speed/time")
	}
	var maximum float32
	for _, sub := range q.body.runtime.subs {
		maximum = max(maximum, sub.queueDuration())
	}
	adjust := pc24.Div(float64(maximum), float64(speed)) > float64(comparison)
	for _, sub := range q.body.runtime.subs {

		if err := sub.retireMotionBlur(); err != nil {
			return sub.fail(err)
		}
		actual := max(seconds, math.Float32frombits(0x3c23d70a))
		child := h.unitFrameQueries(q.provider, q.binding, sub)
		quick, err := child.quickMoves()
		if err != nil {
			return err
		}
		if !adjust && !quick {
			continue
		}
		if quick {
			actual = float32(pc24.Mul(float64(actual), float64(math.Float32frombits(0x3ecccccd))))
		}
		if err := sub.rescaleQueue(actual); err != nil {
			return err
		}
		if sub.root < 0 {
			continue
		}
		blur := &unitMotionBlur{sub: sub}
		sub.drawSpecialB8 = blur
		bound, err := sub.owner.tree.Bound(sub.root)
		if err != nil {
			return sub.fail(err)
		}
		plotSize, err := child.plotSize()
		if err != nil {
			return sub.fail(err)
		}
		width, err := motionBlurWidth(bound.Radius, plotSize)
		if err != nil {
			return sub.fail(err)
		}
		if err = blur.build(unitSubCall{queries: child}, width); err != nil {
			return sub.fail(err)
		}
		present, err := blur.present()
		if err != nil {
			return sub.fail(err)
		}
		if !present {
			if err = sub.retireMotionBlur(); err != nil {
				return sub.fail(err)
			}
		}
	}
	return q.body.runtime.capture(h, q.body)
}
