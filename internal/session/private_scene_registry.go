//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/processinput"
)

type privateSceneRegistry struct {
	renderer presentation.PrivateSceneRenderer

	applicationWorld bool
	owners           []privateSceneOwner
	failure          error
	closed           bool
}

func (r *privateSceneRegistry) handles(w gfc.ScreenWidget) bool {
	return r != nil && (!r.applicationWorld || w.HasUnitPortraitInvocation() ||
		w.Kind == "ModelGraphic" && w.Model != nil && w.Model.Building != nil)
}

func (r *privateSceneRegistry) full() bool { return r != nil && !r.applicationWorld }

type privateSceneOwner interface {
	privateIdentity() presentation.PrivateSceneIdentity
	privateTerminal() bool
	privateClockAttached() bool
	Advance(float32) error
	DetachTarget() error
	Close() error
}

func (s *PrivateScene) privateIdentity() presentation.PrivateSceneIdentity { return s.spec.Identity }
func (s *PrivateScene) privateTerminal() bool                              { return s.terminal }
func (s *PrivateScene) privateClockAttached() bool {
	return !s.detached && (s.spec.unitPortrait == nil || s.unitAttached)
}

func BindProcessInput(p gamecore.Provider, input *processinput.Owner) error {
	h, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	r := h.privateScenes
	if r == nil || input == nil || h.processInput != nil && h.processInput != input {
		return errors.New("keyboard requires one common process-input owner")
	}
	h.processInput = input
	for _, owner := range r.owners {
		if model, ok := owner.(*PrivateScene); ok {
			model.input = input
		}
	}
	return nil
}

func BindPrivateScenes(p gamecore.Provider, renderer presentation.PrivateSceneRenderer) error {
	h, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	if renderer == nil || h.privateScenes != nil || h.graphicsBinding == nil || !h.graphicsBinding.bound {
		return errors.New("private scenes require one actual application graphics binding")
	}
	h.privateScenes = &privateSceneRegistry{renderer: renderer}
	return nil
}

func CreatePrivateModel(p gamecore.Provider, frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return false, err
	}
	r := h.privateScenes
	if !r.handles(w) {
		return false, nil
	}
	if r.failure != nil {
		return true, r.failure
	}
	if r.closed {
		return true, errors.New("private factory after application terminal")
	}
	id := presentation.PrivateSceneIdentity{Frame: frame, Screen: screen, Allocation: w.Allocation()}
	if r.find(id) != nil {
		return true, errors.New("private factory repeated a physical allocation")
	}
	if w.Kind == "Leaderhead" {
		_, err := newPrivateLeaderhead(p, PrivateLeaderheadSpec{
			Identity: id, Leader: w.Subject, Attitude: w.Attitude,
			Width: w.Rect.Width, Height: w.Rect.Height, Background: true,
		}, r.renderer, w.NativeLeader)
		if err != nil {
			r.failure = err
		}
		return true, err
	}
	if w.Kind == "ModelMovie" {
		movie, err := NewPrivateMovie(p, PrivateMovieSpec{
			Identity: id, NIF: w.Art, Width: w.Rect.Width, Height: w.Rect.Height,
		}, r.renderer)
		if err == nil {
			err = movie.constructWrapper()
			if err != nil {
				movie.failure = fmt.Errorf("PrivateMovie %s: %w", movie.phase, err)
				err = movie.failure
			}
		}
		if err != nil {
			r.failure = err
		}
		return true, err
	}
	spec, err := privateSceneSpec(id, w)
	if err != nil {
		r.failure = err
		return true, err
	}
	owner, err := NewPrivateScene(p, spec, r.renderer)
	if owner != nil && owner.terminal && spec.unitPortrait != nil && nap.CurrentModelFileMissing(err) {
		if err = h.emitSDKMessage("resmgr.log", fmt.Sprintf("Unit portrait unavailable: %s (%v)", spec.NIF, err), false); err == nil {
			caption := h.translations.InterfaceText().Text("MISSING_MODEL")
			err = spec.unitPortrait.RecordMissingArt(caption)
		}
		if err == nil {
			return false, nil
		}
	}
	if err != nil {
		r.failure = err
		return true, err
	}
	return true, nil
}

func WritePrivateModel(p gamecore.Provider, frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return false, err
	}
	r := h.privateScenes
	if !r.handles(w) {
		return false, nil
	}
	if r.failure != nil {
		return true, r.failure
	}
	owner, ok := r.find(presentation.PrivateSceneIdentity{Frame: frame, Screen: screen, Allocation: w.Allocation()}).(*PrivateScene)
	if !ok || owner == nil || w.Model == nil {
		return true, errors.New("private writer lost its actual allocation")
	}
	if len(w.Model.Attachments) != 0 || w.Model.Texture != "" {
		r.failure = &nap.UnsupportedCurrent{Operation: "private attachment/texture writer has not reached a qualified physical receiver"}
		return true, r.failure
	}
	return true, owner.SetRate(w.Model.Rate)
}

func DetachPrivateModel(p gamecore.Provider, frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return false, err
	}
	r := h.privateScenes
	if !r.handles(w) {
		return false, nil
	}
	owner := r.find(presentation.PrivateSceneIdentity{Frame: frame, Screen: screen, Allocation: w.Allocation()})
	if owner == nil {
		return true, errors.New("private model vector lost its allocation")
	}
	if err := owner.DetachTarget(); err != nil {
		r.failure = err
		return true, err
	}
	return true, nil
}

func RetirePrivateModel(p gamecore.Provider, frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return false, err
	}
	r := h.privateScenes
	if !r.handles(w) {
		return false, nil
	}
	id := presentation.PrivateSceneIdentity{Frame: frame, Screen: screen, Allocation: w.Allocation()}
	owner := r.find(id)
	if owner == nil {
		return true, errors.New("private terminal lost its actual allocation")
	}
	if err := owner.Close(); err != nil {
		r.failure = err
		return true, err
	}
	if err := r.remove(owner); err != nil {
		r.failure = err
		return true, err
	}
	return true, nil
}

func (r *privateSceneRegistry) remove(owner privateSceneOwner) error {
	for i, current := range r.owners {
		if current == owner {
			copy(r.owners[i:], r.owners[i+1:])
			r.owners[len(r.owners)-1] = nil
			r.owners = r.owners[:len(r.owners)-1]
			return nil
		}
	}
	return errors.New("private model lost its registered owner")
}

func (r *privateSceneRegistry) find(id presentation.PrivateSceneIdentity) privateSceneOwner {
	for _, owner := range r.owners {
		if !owner.privateTerminal() && owner.privateIdentity().Same(id) {
			return owner
		}
	}
	return nil
}

func privateSceneSpec(id presentation.PrivateSceneIdentity, w gfc.ScreenWidget) (PrivateSceneSpec, error) {
	if w.Kind == "UnitPortrait" {
		return privateUnitPortraitSpec(id, w)
	}
	m := w.Model
	if m == nil {
		return PrivateSceneSpec{}, errors.New("private model has no reached construction source")
	}
	s := PrivateSceneSpec{Identity: id, NIF: w.Art, Action: 1, Show: 3, CameraMode: 1, Width: w.Rect.Width, Height: w.Rect.Height,
		Environment: m.Environment, Scale: w.ModelParams[2]}
	if len(m.Attachments) != 0 || m.Texture != "" {
		return s, &nap.UnsupportedCurrent{Operation: "private model attachment/texture writer needs its actual physical owner"}
	}
	if b := m.Building; b != nil {
		s.NIF, s.KFM, s.Show, s.CameraMode, s.NoRotate = b.NIF, b.KFM, int32(b.Domain), 3, b.NoRotate
		s.Scale = float32(pc24.Mul(pc24.Mul(float64(b.Scale), float64(b.InterfaceScale)), float64(w.ModelParams[2])))
	}
	if info := m.Info; info != nil {
		s.NIF, s.KFM, s.Show, s.CameraMode = info.NIF, info.KFM, 0, 3
		if w.ModelBackground {
			s.Show = int32(info.Show)
		}
		s.Scale = float32(pc24.Mul(pc24.Mul(float64(info.Scale), float64(info.InterfaceScale)), float64(w.ModelParams[2])))
	}
	if math.IsNaN(float64(s.Scale)) || math.IsInf(float64(s.Scale), 0) {
		return s, errors.New("private scene has nonfinite source scale")
	}
	return s, nil
}

func AdvancePrivateModelScreen(p gamecore.Provider, frame *gfc.Frame, screen uint64, seconds float32) error {
	h, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	r := h.privateScenes
	if r == nil {
		return nil
	}
	if r.failure != nil {
		return r.failure
	}
	for index := 0; index < len(r.owners); index++ {
		owner := r.owners[index]
		id := owner.privateIdentity()
		if owner.privateTerminal() || !owner.privateClockAttached() || id.Screen != screen || !id.Frame.SameOwner(frame) {
			continue
		}
		if err := owner.Advance(seconds); err != nil {
			r.failure = fmt.Errorf("private screen %d allocation %d: %w", screen, id.Allocation, err)
			return r.failure
		}
	}
	return nil
}

func ClosePrivateScenes(p gamecore.Provider) error {
	h, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	r := h.privateScenes
	if r == nil || r.closed {
		return nil
	}
	for _, owner := range r.owners {
		if err := owner.Close(); err != nil {
			return err
		}
	}
	r.closed = true
	return nil
}

func ObservePrivateModel(p gamecore.Provider, id presentation.PrivateSceneIdentity) (PrivateSceneState, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return PrivateSceneState{}, err
	}
	if h.privateScenes == nil {
		return PrivateSceneState{}, errors.New("private model has no bound SDK registry")
	}
	owner, ok := h.privateScenes.find(id).(*PrivateScene)
	if !ok || owner == nil {
		return PrivateSceneState{}, errors.New("private model allocation is not live")
	}
	return owner.State()
}

func AttachPrivateModel(p gamecore.Provider, frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
	if w.Kind != "Leaderhead" && w.Kind != "ModelMovie" && !w.HasUnitPortraitInvocation() {
		return false, nil
	}
	h, err := preMenuOwner(p)
	if err != nil {
		return false, err
	}
	r := h.privateScenes
	if !r.handles(w) {
		return false, nil
	}
	if r.failure != nil {
		return true, r.failure
	}
	owner := r.find(presentation.PrivateSceneIdentity{Frame: frame, Screen: screen, Allocation: w.Allocation()})
	var attached *bool
	var afterAttach func() error
	switch concrete := owner.(type) {
	case *PrivateScene:
		if w.HasUnitPortraitInvocation() && concrete.spec.unitPortrait == w.Portrait.Invocation && concrete.constructed && !concrete.detached && !concrete.unitAttached {
			attached = &concrete.unitAttached
			afterAttach = concrete.attachUnitPortrait
		}
	case *PrivateLeaderhead:
		if w.Kind == "Leaderhead" && concrete.constructed && !concrete.detached && !concrete.attached {
			attached = &concrete.attached
		}
	case *PrivateMovie:
		if w.Kind == "ModelMovie" && concrete.constructed && concrete.wrapperComplete && !concrete.detached && !concrete.attached {
			attached = &concrete.attached
		}
	}
	if attached == nil {
		return true, errors.New("private Screen+58 attach lost its completed concrete allocation")
	}

	for i, current := range r.owners {
		if current == owner {
			copy(r.owners[i:], r.owners[i+1:])
			r.owners[len(r.owners)-1] = owner
			break
		}
	}
	*attached = true
	if afterAttach != nil {
		if err := afterAttach(); err != nil {
			r.failure = err
			return true, err
		}
	}
	return true, nil
}

func ObservePrivateLeaderhead(p gamecore.Provider, id presentation.PrivateSceneIdentity) (PrivateLeaderheadState, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return PrivateLeaderheadState{}, err
	}
	if h.privateScenes == nil {
		return PrivateLeaderheadState{}, errors.New("private leader has no bound SDK registry")
	}
	owner, ok := h.privateScenes.find(id).(*PrivateLeaderhead)
	if !ok {
		return PrivateLeaderheadState{}, errors.New("private leader allocation is not live")
	}
	return owner.State()
}
