//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
)

func ApplyPrivateScenePointer(p gamecore.Provider, frame *gfc.Frame, screen uint64, widget gfc.ScreenWidget, pointer gfc.PrivateScenePointer) (applied bool, result gfc.PrivateScenePointerResult, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return false, result, err
	}
	flags, mouse, err := privateScenePointerFlags(pointer)
	if err != nil {
		return false, result, err
	}
	r := h.privateScenes
	if r == nil || r.closed {
		return false, result, errors.New("private pointer requires the application's bound SDK registry")
	}
	if r.failure != nil {
		return false, result, r.failure
	}
	id := presentation.PrivateSceneIdentity{Frame: frame, Screen: screen, Allocation: widget.Allocation()}
	physical := r.find(id)
	if leader, ok := physical.(*PrivateLeaderhead); ok {
		_, err := leader.pointer()
		if err != nil {
			r.failure = err
			return false, result, err
		}

		result.ActivationAllowed = pointer.CandidateActivation
		return true, result, nil
	}
	if movie, ok := physical.(*PrivateMovie); ok {
		if err := movie.check(); err != nil {
			r.failure = err
			return false, result, err
		}
		if !movie.constructed || !movie.wrapperComplete || movie.detached || movie.terminal || movie.failure != nil {
			return false, result, errors.New("Movie pointer lost its completed physical allocation")
		}

		result.ActivationAllowed = pointer.CandidateActivation
		return true, result, nil
	}
	owner, ok := physical.(*PrivateScene)
	if !ok || owner == nil || owner.detached || !owner.constructed {
		return false, result, errors.New("private pointer lost its completed physical allocation")
	}
	applied = true
	defer func() {
		if err != nil {
			r.failure = err
		}
	}()
	if mouse {
		result.Consumed, err = owner.Mouse(flags, pointer.X, pointer.Y)
	} else {
		err = owner.SetHovered(pointer.Kind == gfc.PrivateScenePointerEnter)
	}
	if err != nil || result.Consumed || !pointer.CandidateActivation {
		return applied, result, err
	}

	result.ActivationAllowed, err = owner.AllowClick()
	return applied, result, err
}

func privateScenePointerFlags(pointer gfc.PrivateScenePointer) (uint32, bool, error) {
	switch pointer.Kind {
	case gfc.PrivateScenePointerDown, gfc.PrivateScenePointerUp:
		if pointer.Value < 0 || pointer.Value > 2 {
			return 0, false, errors.New("private pointer has an unsupported source button ordinal")
		}
		if pointer.Kind == gfc.PrivateScenePointerDown {
			return [3]uint32{0x00002000, 0x00010000, 0x00080000}[pointer.Value], true, nil
		}
		return [3]uint32{0x00004000, 0x00020000, 0x00100000}[pointer.Value], true, nil
	case gfc.PrivateScenePointerMove:
		return 0x00001000, true, nil
	case gfc.PrivateScenePointerWheel:
		if pointer.Value < 0 {
			return 0x08000000, true, nil
		}
		return 0x04000000, true, nil
	case gfc.PrivateScenePointerEnter, gfc.PrivateScenePointerLeave:
		return 0, false, nil
	default:
		return 0, false, errors.New("private pointer has no admitted source event kind")
	}
}
