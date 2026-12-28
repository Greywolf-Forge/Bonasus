// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type visualBattleRoundCalls interface {
	visualBattleActorCalls
	singleFigures() (bool, error)
	figureKind(*visualBattleFigure) (int32, error)
	parentPoint(missionUnit) ([3]float32, error)
	predictedPoint(*visualBattleFigure) ([3]float32, error)
	maximumHP(*visualBattleFigure) (int32, error)
	random() (float32, error)
	canFight(*visualBattleFigure) (bool, error)
	placeActor(*visualBattleChoreography, int, *visualBattleActor, *visualBattleActor) error
	finishChoreography(*visualBattleMission) error
}

type visualBattleRoundBuild struct {
	mission              *visualBattleMission
	calls                visualBattleRoundCalls
	ready, waiting, lost [2][]*visualBattleFigure
	current, previous    []*visualBattleChoreography
	pending              *visualBattleChoreography
	round                int
}

func (b *visualBattleRoundBuild) destroy() {
	if b.pending != nil {
		b.pending.destroy()
	}
	for _, step := range b.current {
		step.destroy()
	}
	b.pending = nil
	b.current = nil
	b.previous = nil
	b.ready = [2][]*visualBattleFigure{}
	b.waiting = [2][]*visualBattleFigure{}
	b.lost = [2][]*visualBattleFigure{}
	b.calls = nil
	b.mission = nil
}
func (b *visualBattleRoundBuild) row(index int) (*BattleRound, error) {
	if index < 0 || index >= len(b.mission.definition.Rounds) {
		return nil, errors.New("battle: round index exceeds the copied definition")
	}
	return &b.mission.definition.Rounds[index], nil
}
func (f *visualBattleFigure) side() int {
	if f.flags&1 != 0 {
		return 0
	}
	return 1
}
func (b *visualBattleRoundBuild) damage(f *visualBattleFigure) (float32, error) {
	m := b.mission
	fraction := float32(pc24.Div(float64(float32(b.round)), float64(int32(len(m.definition.Rounds)-1))))
	end, begin := float32(int32(m.definition.Damage[f.side()][2])), int32(m.definition.Damage[f.side()][0])
	remainder := pc24.Sub(1, float64(fraction))

	numerator := float32(pc24.Add(pc24.Mul(float64(end), float64(fraction)), pc24.Mul(remainder, float64(begin))))
	maximum, err := b.calls.maximumHP(f)
	if err != nil {
		return 0, err
	}
	return float32(pc24.Div(float64(numerator), float64(maximum))), nil
}
func (b *visualBattleRoundBuild) newStep() *visualBattleChoreography {
	s := newVisualBattleChoreography(b.calls)
	b.pending = s
	return s
}
func (b *visualBattleRoundBuild) addActor(s *visualBattleChoreography, f *visualBattleFigure) error {
	damage, err := b.damage(f)
	if err != nil {
		return err
	}

	a := newVisualBattleActor(s, f, damage)
	s.actors = append(s.actors, a)
	return nil
}
func (b *visualBattleRoundBuild) appendStep(s *visualBattleChoreography, transition bool) {
	s.round = b.round
	s.transition = transition
	b.current = append(b.current, s)
	b.pending = nil
}
func (b *visualBattleRoundBuild) action(s *visualBattleChoreography, value int32) error {

	changed := false
	for _, actor := range s.actors {
		if actor.figure.flags&0x10 == 0 {
			value = 10 - int32(actor.figure.flags&1)
			changed = true
			break
		}
	}
	if !changed {
		for _, actor := range s.actors {
			canFight, err := b.calls.canFight(actor.figure)
			if err != nil {
				return err
			}
			if !canFight {
				if actor.figure.flags&1 == 0 {
					if value == 6 {
						value = 4
					} else if value == 7 {
						value = 5
					}
				} else {
					if value == 4 {
						value = 6
					} else if value == 5 {
						value = 7
					}
				}
				break
			}
		}
	}
	if len(s.actions) == 0 {
		s.actions = append(s.actions, value)
	} else {
		s.actions[len(s.actions)-1] = value
	}
	return nil
}
func (b *visualBattleRoundBuild) extraAction(s *visualBattleChoreography, value int32) error {
	return prependBattleAction(s, value, b.calls.canFight)
}
func prependBattleAction(s *visualBattleChoreography, value int32, canFight func(*visualBattleFigure) (bool, error)) error {

	for _, actor := range s.actors {
		ok, err := canFight(actor.figure)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
	}
	s.actions = append(s.actions, 0)
	copy(s.actions[1:], s.actions[:len(s.actions)-1])
	s.actions[0] = value
	return nil
}
func battleRoundInteger(value float64) int32 {

	integer, fraction := math.Modf(value)
	if fraction >= 0 {
		if fraction > .5 {
			integer = pc24.Add(integer, 1)
		}
	} else if fraction < -0.5 {
		integer = pc24.Sub(integer, 1)
	}
	return int32(integer)
}
func (b *visualBattleRoundBuild) chooseAction() (int32, error) {
	m := b.mission
	draw, err := b.calls.random()
	if err != nil {
		return 0, err
	}
	index := battleRoundInteger(pc24.Mul(float64(draw), float64(float32(m.waves-1))))
	if index >= 0 && index <= m.killed[0]-1 {
		m.waves--
		m.killed[0]--
		row, err := b.row(b.round)
		if err != nil {
			return 0, err
		}
		if row.Ranged {
			return 1, nil
		}
		return 0, nil
	}
	if index >= m.killed[0] && index <= m.killed[0]+m.killed[1]-1 {
		m.waves--
		m.killed[1]--
		row, err := b.row(b.round)
		if err != nil {
			return 0, err
		}
		if row.Ranged {
			return 3, nil
		}
		return 2, nil
	}
	m.waves--
	draw, err = b.calls.random()
	if err != nil {
		return 0, err
	}
	row, err := b.row(b.round)
	if err != nil {
		return 0, err
	}
	result := int32(4)
	if row.Ranged {
		result = 5
	}
	if draw <= .5 {
		result += 2
	}
	return result, nil
}
func reverseBattleTail(v []*visualBattleFigure) {
	for a, z := 1, len(v)-1; a < z; a, z = a+1, z-1 {
		v[a], v[z] = v[z], v[a]
	}
}
func popBattleFigure(v *[]*visualBattleFigure) (*visualBattleFigure, error) {
	if len(*v) == 0 {
		return nil, errors.New("battle: source figure list is empty")
	}
	n := len(*v) - 1
	f := (*v)[n]
	*v = (*v)[:n]
	return f, nil
}
func (b *visualBattleRoundBuild) initializeCurrent() error {
	for _, step := range b.current {
		if err := step.initialize(b.calls); err != nil {
			return err
		}
	}
	return nil
}
func (b *visualBattleRoundBuild) transferCurrent() {
	for _, step := range b.current {
		b.mission.steps = append(b.mission.steps, step)
	}
	b.previous = append(b.previous[:0], b.current...)
	b.current = nil
}
func (m *visualBattleMission) buildRoundChoreography(calls visualBattleRoundCalls) error {
	b := &visualBattleRoundBuild{mission: m, calls: calls}
	m.roundBuild = b
	single, err := calls.singleFigures()
	if err != nil {
		return err
	}
	if single {
		for index := len(m.definition.Rounds) - 1; index >= 0; index-- {
			row := &m.definition.Rounds[index]
			if row.Wave > 0 {
				row.Wave = 1
			}
			for side := 0; side < 2; side++ {
				if row.Alive[side] < 1 {
					row.Killed[side] = 1
				} else {
					row.Killed[side] = 0
					row.Alive[side] = 1
				}
			}
		}
	}
	m.steps = nil
	next, err := b.row(1)
	if err != nil {
		return err
	}
	transition := !next.Ranged
	m.killed = [2]int32{}
	row, err := b.row(0)
	if err != nil {
		return err
	}
	m.killed[0] += int32(row.Killed[0])
	row, err = b.row(0)
	if err != nil {
		return err
	}
	m.killed[1] += int32(row.Killed[1])
	row, err = b.row(0)
	if err != nil {
		return err
	}
	m.waves += int32(row.Wave)
	for _, figure := range m.figures {
		if figure == nil {
			return errors.New("battle: owned definition is null")
		}
		side := figure.side()
		kind, err := calls.figureKind(figure)
		if err != nil {
			return err
		}
		if kind != 0 {
			b.waiting[side] = append(b.waiting[side], figure)
			continue
		}
		b.ready[side] = append(b.ready[side], figure)
		opponent, err := calls.parentPoint(m.units[1-side])
		if err != nil {
			return err
		}
		point, err := calls.predictedPoint(figure)
		if err != nil {
			return err
		}
		x := pc24.Sub(float64(point[0]), float64(opponent[0]))
		y := pc24.Sub(float64(point[1]), float64(opponent[1]))
		z := pc24.Sub(float64(point[2]), float64(opponent[2]))
		figure.time = float32(pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(z, z), pc24.Mul(y, y)), pc24.Mul(x, x))))
	}
	for side := 0; side < 2; side++ {
		if err := visualBattleFigureOrder(b.ready[side]).sortRange(0, len(b.ready[side]), len(b.ready[side])); err != nil {
			return err
		}
		row, err = b.row(0)
		if err != nil {
			return err
		}
		wave := row.Wave
		if wave < len(b.ready[side]) {
			if wave < 0 {
				return errors.New("battle: wave boundary is negative")
			}
			b.waiting[side] = append(b.waiting[side], b.ready[side][wave:]...)
			b.ready[side] = b.ready[side][:wave]
		}
	}
	reverseBattleTail(b.ready[0])
	for len(b.ready[0]) != 0 {
		step := b.newStep()
		var previous *visualBattleFigure
		for side := 0; side < 2; side++ {
			if len(b.ready[side]) == 0 {
				return errors.New("battle: first wave has no opposing figure")
			}
			figure := b.ready[side][0]
			b.ready[side] = b.ready[side][1:]
			figure.flags |= 2
			if err := b.addActor(step, figure); err != nil {
				return err
			}
			if previous != nil {
				previous.paired = figure
				figure.paired = previous
			}
			previous = figure
		}
		action, err := b.chooseAction()
		if err != nil {
			return err
		}
		if err = b.action(step, action); err != nil {
			return err
		}
		step.round = 0
		step.transition = transition
		draw, err := calls.random()
		if err != nil {
			return err
		}
		if draw <= math.Float32frombits(0x3f59999a) {
			last, err := step.lastAction()
			if err != nil {
				return err
			}
			draw, err = calls.random()
			if err != nil {
				return err
			}
			value := int32(5)
			if last == 0 || last == 2 || last == 4 || last == 6 {
				value = 4
			}
			if draw < .5 {
				value += 2
			}
			if err = b.extraAction(step, value); err != nil {
				return err
			}
		}
		b.appendStep(step, transition)
	}
	for side := 0; side < 2; side++ {
		for len(b.waiting[side]) != 0 {
			step := b.newStep()
			figure, _ := popBattleFigure(&b.waiting[side])
			figure.paired = nil
			figure.flags &^= 2
			if err := b.addActor(step, figure); err != nil {
				return err
			}
			if err = b.action(step, 8); err != nil {
				return err
			}
			b.appendStep(step, transition)
		}
	}
	if err = b.initializeCurrent(); err != nil {
		return err
	}
	b.transferCurrent()
	final, err := b.row(len(m.definition.Rounds) - 1)
	if err != nil {
		return err
	}
	sentinel := *final
	sentinel.Killed = [2]int{}
	m.definition.Rounds = append(m.definition.Rounds, sentinel)
	for b.round = 1; b.round < len(m.definition.Rounds); b.round++ {
		if err := b.nextRound(); err != nil {
			return err
		}
	}
	if err = battleMissionLogPass(m); err != nil {
		return err
	}
	if err = calls.finishChoreography(m); err != nil {
		return err
	}
	if err = battleMissionLogPass(m); err != nil {
		return err
	}
	b.destroy()
	m.roundBuild = nil
	return nil
}

func (b *visualBattleRoundBuild) nextRound() error {
	m := b.mission
	row, err := b.row(b.round)
	if err != nil {
		return err
	}
	m.killed[0] += int32(row.Killed[0])
	row, err = b.row(b.round)
	if err != nil {
		return err
	}
	m.killed[1] += int32(row.Killed[1])
	row, err = b.row(b.round)
	if err != nil {
		return err
	}
	m.waves += int32(row.Wave)
	transition := false
	if b.round != len(m.definition.Rounds)-1 {
		row, err = b.row(b.round)
		if err != nil {
			return err
		}
		if row.Ranged {
			next, err := b.row(b.round + 1)
			if err != nil {
				return err
			}
			transition = !next.Ranged
		}
	}
	for _, prior := range b.previous {
		for _, actor := range prior.actors {
			figure := actor.figure
			figure.reserved = nil
			side := figure.side()
			action, err := prior.lastAction()
			if err != nil {
				return err
			}
			switch action {
			case 0, 1:
				if side == 1 {
					b.ready[1] = append(b.ready[1], figure)
				} else {
					b.lost[action] = append(b.lost[action], figure)
				}
			case 2, 3:
				if side == 0 {
					b.ready[0] = append(b.ready[0], figure)
				} else {
					b.lost[action-2] = append(b.lost[action-2], figure)
				}
			case 4, 6:
				if side == 0 {
					step := b.newStep()
					for _, previous := range prior.actors {
						if err := b.addActor(step, previous.figure); err != nil {
							return err
						}
					}
					action, err = b.chooseAction()
					if err != nil {
						return err
					}
					if err = b.action(step, action); err != nil {
						return err
					}
					b.appendStep(step, transition)
				}
			case 5, 7:
				for _, other := range prior.actors {
					if other.figure != figure {
						figure.reserved = other.figure
						break
					}
				}
				if side == 1 {
					continue
				}
				row, err = b.row(b.round)
				if err != nil {
					return err
				}
				if row.Ranged {
					b.ready[side] = append(b.ready[side], figure)
					continue
				}
				row, err = b.row(b.round)
				if err != nil {
					return err
				}
				if len(b.ready[side]) < row.Wave {
					b.ready[side] = append(b.ready[side], figure)
				} else {

					b.waiting[side] = append(b.waiting[side], figure)
					if figure.reserved != nil {
						b.waiting[side] = append(b.waiting[side], figure.reserved)
					}
				}
			case 8:
				if figure.flags&2 != 0 {
					b.ready[side] = append(b.ready[side], figure)
				} else {
					b.waiting[side] = append(b.waiting[side], figure)
				}
			}
		}
	}
	if m.mode == 1 {
		reverseBattleTail(b.ready[0])
	}
	for side := 0; side < 2; side++ {
		other := 1 - side
		for len(b.ready[side]) != 0 {
			step := b.newStep()
			figure, _ := popBattleFigure(&b.ready[side])
			if err = b.addActor(step, figure); err != nil {
				return err
			}
			if err = b.action(step, 8); err != nil {
				return err
			}
			pair := figure.reserved
			if pair == nil {
				at := -1
				for index, candidate := range b.waiting[other] {
					kind, err := b.calls.figureKind(candidate)
					if err != nil {
						return err
					}
					if kind == 0 {
						at = index
					}
				}
				if at >= 0 {
					pair = b.waiting[other][at]
					b.waiting[other] = append(b.waiting[other][:at], b.waiting[other][at+1:]...)
				} else if len(b.ready[other]) != 0 {
					pair, _ = popBattleFigure(&b.ready[other])
				}
			}
			if pair != nil {
				if err = b.addActor(step, pair); err != nil {
					return err
				}
				action, err := b.chooseAction()
				if err != nil {
					return err
				}
				if err = b.action(step, action); err != nil {
					return err
				}
			}
			b.appendStep(step, transition)
		}
	}
	if b.round == len(m.definition.Rounds)-1 {
		for side := 0; side < 2; side++ {
			row, err = b.row(b.round)
			if err != nil {
				return err
			}
			if row.Alive[side] != 0 {
				continue
			}
			for len(b.waiting[side]) != 0 {
				step := b.newStep()
				figure, _ := popBattleFigure(&b.waiting[side])
				figure.paired = nil
				if err = b.addActor(step, figure); err != nil {
					return err
				}
				kind, err := b.calls.figureKind(figure)
				if err != nil {
					return err
				}
				action := int32(8)
				if kind == 1 || kind == 2 {
					action = 11
				}
				if err = b.action(step, action); err != nil {
					return err
				}
				b.appendStep(step, false)
			}
		}
	}
	for side := 0; side < 2; side++ {
		for len(b.waiting[side]) != 0 {
			step := b.newStep()
			figure, _ := popBattleFigure(&b.waiting[side])
			figure.paired = nil
			if err = b.addActor(step, figure); err != nil {
				return err
			}
			if err = b.action(step, 8); err != nil {
				return err
			}
			b.appendStep(step, transition)
		}
	}
	for side := 0; side < 2; side++ {
		for len(b.lost[side]) != 0 {
			figure, _ := popBattleFigure(&b.lost[side])
			figure.paired = nil
		}
	}
	for _, step := range b.current {
		for _, prior := range b.previous {
			depends := false

			for _, actor := range step.actors {
				kind, err := b.calls.figureKind(actor.figure)
				if err != nil {
					return err
				}
				if kind == 1 {
					depends = true
					break
				}
				kind, err = b.calls.figureKind(actor.figure)
				if err != nil {
					return err
				}
				if kind == 2 {
					depends = true
					break
				}
				for _, old := range prior.actors {
					if actor.figure == old.figure {
						depends = true
						break
					}
				}
				if depends {
					break
				}
			}
			if depends {
				step.dependencies = append(step.dependencies, prior)
			}
		}
	}
	if err = b.initializeCurrent(); err != nil {
		return err
	}
	b.transferCurrent()
	return nil
}
func (s *visualBattleChoreography) initialize(calls visualBattleRoundCalls) error {

	for _, dependency := range s.dependencies {
		for _, actor := range s.actors {
			for _, old := range dependency.actors {
				if old.figure == actor.figure {
					actor.previous = old
					break
				}
			}
		}
	}
	for phase := 0; phase < 3; phase++ {
		for _, actor := range s.actors {
			if err := calls.placeActor(s, phase, actor, actor.previous); err != nil {
				return err
			}
		}
	}
	maximum := float32(-1)
	for _, actor := range s.actors {
		duration := float32(actor.period(0, 0))
		if maximum < duration {
			maximum = duration
		}
	}
	for _, actor := range s.actors {
		difference := pc24.Sub(float64(maximum), actor.period(0, 0))
		if difference > 0 {
			actor.delays[0] = 0
			actor.delays[1] = float32(difference)
		}
	}
	return nil
}
