//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func ResolveDiplomacyOpening(p gamecore.Provider, request DiplomacyRequest) (DiplomacyRequest, int, bool, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return request, 0, false, err
	}
	return resolveDiplomacyOpening(sdkDiplomacyOpening{p: p, owner: h}, request)
}

type diplomacyOpeningQueries interface {
	activePlayer() (int, error)
	player(int) (unsafe.Pointer, error)
	canContact(unsafe.Pointer, int) (bool, error)
	canTrade(unsafe.Pointer, int, TradeItem) (bool, error)
	greeting(unsafe.Pointer, int) (int, error)
	playerTeam(unsafe.Pointer) (int, error)
	canDeclareWar(int, int) (bool, error)
	teamsAtWar(int, int) (bool, error)
	willing(unsafe.Pointer, int) (bool, error)
	infoType(string) (int, error)
}

func resolveDiplomacyOpening(q diplomacyOpeningQueries, request DiplomacyRequest) (resolved DiplomacyRequest, event int, accepted bool, err error) {
	resolved = request
	active, err := q.activePlayer()
	if err != nil || request.Who == active {
		return resolved, 0, false, err
	}
	active, err = q.activePlayer()
	if err != nil {
		return resolved, 0, false, err
	}
	ours, err := q.player(active)
	if err != nil {
		return resolved, 0, false, err
	}
	can, err := q.canContact(ours, request.Who)
	if err != nil || !can {
		return resolved, 0, false, err
	}
	fresh, err := q.activePlayer()
	if err != nil {
		return resolved, 0, false, err
	}
	theirs, err := q.player(request.Who)
	if err != nil {
		return resolved, 0, false, err
	}
	can, err = q.canContact(theirs, fresh)
	if err != nil || !can {
		return resolved, 0, false, err
	}
	for _, item := range request.OurOffer {
		can, err = q.canTrade(ours, request.Who, item)
		if err != nil || !can {
			return resolved, 0, false, err
		}
	}
	for _, item := range request.TheirOffer {
		fresh, err = q.activePlayer()
		if err != nil {
			return resolved, 0, false, err
		}
		theirs, err = q.player(request.Who)
		if err != nil {
			return resolved, 0, false, err
		}
		can, err = q.canTrade(theirs, fresh, item)
		if err != nil || !can {
			return resolved, 0, false, err
		}
	}
	if resolved.Comment == -1 {
		fresh, err = q.activePlayer()
		if err != nil {
			return resolved, 0, false, err
		}
		theirs, err = q.player(request.Who)
		if err != nil {
			return resolved, 0, false, err
		}
		comment, err := q.greeting(theirs, fresh)
		if err != nil {
			return resolved, 0, false, err
		}
		resolved.Comment = comment
	} else {
		joinWar, err := q.infoType("AI_DIPLOCOMMENT_JOIN_WAR")
		if err != nil {
			return resolved, 0, false, err
		}
		if resolved.Comment == joinWar {
			target, err := q.player(resolved.Data)
			if err != nil {
				return resolved, 0, false, err
			}
			targetTeam, err := q.playerTeam(target)
			if err != nil {
				return resolved, 0, false, err
			}
			ourTeam, err := q.playerTeam(ours)
			if err != nil {
				return resolved, 0, false, err
			}
			can, err = q.canDeclareWar(ourTeam, targetTeam)
			if err != nil || !can {
				return resolved, 0, false, err
			}
			ourTeam, err = q.playerTeam(ours)
			if err != nil {
				return resolved, 0, false, err
			}
			war, err := q.teamsAtWar(targetTeam, ourTeam)
			if err != nil || war {
				return resolved, 0, false, err
			}
			theirs, err = q.player(request.Who)
			if err != nil {
				return resolved, 0, false, err
			}
			otherTeam, err := q.playerTeam(theirs)
			if err != nil {
				return resolved, 0, false, err
			}
			war, err = q.teamsAtWar(targetTeam, otherTeam)
			if err != nil || !war {
				return resolved, 0, false, err
			}
		}
	}
	if resolved.AIContact {
		return resolved, 1, true, nil
	}
	theirs, err = q.player(request.Who)
	if err != nil {
		return resolved, 0, false, err
	}
	fresh, err = q.activePlayer()
	if err != nil {
		return resolved, 0, false, err
	}
	willing, err := q.willing(theirs, fresh)
	if err != nil {
		return resolved, 0, false, err
	}
	if willing {
		return resolved, 0, true, nil
	}
	comment, err := q.infoType("AI_DIPLOCOMMENT_REFUSE_TO_TALK")
	if err != nil {
		return resolved, 0, false, err
	}
	resolved.Comment = comment
	resolved.Arguments = nil
	return resolved, 2, true, nil
}
