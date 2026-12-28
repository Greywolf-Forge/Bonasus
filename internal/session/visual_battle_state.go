// SPDX-License-Identifier: MIT
package session

import "errors"

type visualBattleStateCalls interface {
	queueActorMovement(*visualBattleActor, int) error
	queueActorPath(*visualBattleActor, int32) error
	retreatActor(*visualBattleActor) error
	predictedYaw(*visualBattleFigure) (float32, error)
	figureKind(*visualBattleFigure) (int32, error)
	actorDamage(*visualBattleActor, float32) error
	killActor(*visualBattleActor) error
}

func reachVisualBattleState(a *visualBattleActor, state int32, c visualBattleStateCalls) error {
	last, err := a.step.lastAction()
	if err != nil {
		return err
	}
	moving := last != 11
	attacker := a.figure.flags&1 != 0
	switch state {
	case 2:
		if moving {
			if err := c.queueActorMovement(a, 1); err != nil {
				return err
			}

			last, err = a.step.lastAction()
			if err != nil {
				return err
			}
			path := int32(13)
			if battleMeleeAction(last) {
				path = 8
			}
			if err := c.queueActorPath(a, path); err != nil {
				return err
			}
		}
		last, err = a.step.lastAction()
		if err != nil {
			return err
		}
		if last == 9 && attacker || last == 10 && !attacker {
			return c.retreatActor(a)
		}
	case 4:
		index := int(a.action)
		if index == -1 {
			index = len(a.step.actions) - 1
		}
		if index < 0 || index >= len(a.step.actions) {
			return errors.New("battle: current action index is invalid")
		}
		action := a.step.actions[index]
		acting := false
		switch action {
		case 0, 1, 4, 5:
			acting = attacker
		case 2, 3, 6, 7:
			acting = !attacker
		}
		bit := int32(0)
		if attacker {
			bit = 1
		}
		path := int32(0)
		kill := false
		skipDowngrade := false
		switch action {
		case 0:
			path = 5 + 2*bit
			kill = attacker
		case 1:
			path = 11 + bit
			if a.step.transition {
				path = 11 + 4*bit
			}
			kill = attacker
		case 2:
			path = 5 + 2*(1-bit)
			kill = !attacker
		case 3:
			path = 12 - bit
			kill = !attacker
		case 4:
			path = 6 - bit
		case 5:
			path = 11
			if a.step.transition {
				path = 14 - 3*bit
			}
		case 6:
			path = 5 + bit
		case 7:
			path = 11
			if a.step.transition {
				path = 11 + 3*bit
			}
		case 8:
			path = 8
			if a.figure.flags&8 != 0 {
				path = 13
			}
			kind, err := c.figureKind(a.figure)
			if err != nil {
				return err
			}
			if kind == 1 {
				path = 17
				skipDowngrade = true
			} else {
				kind, err = c.figureKind(a.figure)
				if err != nil {
					return err
				}
				if kind == 2 {
					path = 11
				}
			}
		case 9:
			path = 8 + 2*bit
			kill = attacker
		case 10:
			path = 8 + 2*(1-bit)
			kill = !attacker
		case 11:
			path = 39
			kill = true
			skipDowngrade = true
		default:
			return errors.New("battle: unknown action type")
		}
		if !skipDowngrade && path == 11 && a.figure.flags&8 == 0 {
			path = 8
		}
		if err := c.queueActorPath(a, path); err != nil {
			return err
		}
		if kill && a.action == int32(len(a.step.actions)-1) {
			if err := c.actorDamage(a, 1); err != nil {
				return err
			}
			return c.killActor(a)
		}
		if acting {
			return c.actorDamage(a, a.damage)
		}
	case 5:
		if moving {
			_, err := c.predictedYaw(a.figure)
			return err
		}
	case 6:
		if moving {
			return c.queueActorMovement(a, 2)
		}
	}
	return nil
}
