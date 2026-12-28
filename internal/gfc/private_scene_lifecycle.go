package gfc

import "errors"

type PrivateModelLifecycle struct {
	PortraitAssets                func(int32) (string, string, PortraitRig, error)
	PortraitAction                func(PortraitRig, int32, int32, uint64) PortraitMotion
	Leader                        func(*Frame, uint64, ScreenWidget, LeaderCommand, int32) error
	Create, Write, Detach, Retire func(*Frame, uint64, ScreenWidget) (bool, error)
	Attach                        func(*Frame, uint64, ScreenWidget) (bool, error)
	Pointer                       func(*Frame, uint64, ScreenWidget, PrivateScenePointer) (bool, PrivateScenePointerResult, error)
	Advance                       func(*Frame, uint64, float32) error

	NoMovies func() (bool, error)
}

type privateModelLifecycle struct {
	PrivateModelLifecycle
	frame   *Frame
	failure error
	changed bool
}

func (f *Frame) PrivateTargetsRetired() bool {
	return f != nil && f.source != nil && f.modelTerminals != f.source.modelTerminals.Load()
}

func (o *Owner) BindPrivateModelLifecycle(receiver PrivateModelLifecycle) error {
	if o == nil || o.active || o.privateModels != nil || receiver.Create == nil || receiver.Write == nil || receiver.Detach == nil || receiver.Retire == nil || receiver.Advance == nil || receiver.Pointer == nil {
		return errors.New("private models require one idle GFC owner and complete SDK receivers")
	}
	frame := o.view.Load()
	if frame == nil {
		frame = &Frame{source: &frameSource{activity: o.activity}}
	}
	o.privateModels = &privateModelLifecycle{PrivateModelLifecycle: receiver, frame: frame}
	return nil
}

func (s *Screen) privateModelCall(w ScreenWidget, method uint8) error {
	_, err := s.privateModelApply(w, method)
	return err
}

func (s *Screen) privateModelApply(w ScreenWidget, method uint8) (bool, error) {
	return applyPrivateModel(s.privateModels, s.activity, s.handle, w, method)
}

func applyPrivateModel(m *privateModelLifecycle, activity *activityFeed, rootID uint64, w ScreenWidget, method uint8) (bool, error) {
	if m == nil || w.MissingUnitArt() != "" || (w.Kind != "Leaderhead" && w.Kind != "ModelMovie" && !w.HasUnitPortraitInvocation() && (w.Model == nil || w.Model.Ship != nil)) {
		return false, nil
	}
	if m.failure != nil {
		return false, activity.reject(m.failure)
	}

	if (method == 2 || method == 3) && w.UsesSDKPrivateScene() {
		m.frame.source.modelTerminals.Add(1)
	}
	fn := m.Create
	if method == 1 {
		fn = m.Write
	} else if method == 2 {
		fn = m.Detach
	} else if method == 3 {
		fn = m.Retire
	} else if method == 4 {
		fn = m.Attach
		if fn == nil {
			return false, nil
		}
	}
	applied, err := fn(m.frame, rootID, w)
	if applied {
		m.changed = true
	}
	if err != nil {
		m.failure = err
		return applied, activity.reject(err)
	}
	return applied, nil
}

func (s *Screen) privateModelCreate(w *ScreenWidget) error {
	w.sdkPrivateScene = false
	w.LeaderMotion = nil
	applied, err := s.privateModelApply(*w, 0)
	if err == nil {
		w.sdkPrivateScene = applied
		if !applied && w.Kind == "Leaderhead" && w.Subject >= 0 && s.privateModels != nil && s.privateModels.PortraitAssets != nil {
			var rig PortraitRig
			w.Art, w.MovieBackground, rig, err = s.privateModels.PortraitAssets(w.Subject)
			if err == nil && (rig.KFM != "" || rig.ForegroundKFM != "") {
				if s.privateModels.PortraitAction == nil {
					return errors.New("leader lacks an action selector")
				}

				motion := s.privateModels.PortraitAction(rig, 0, w.Attitude, 0)
				w.LeaderMotion = &motion
			}
		}
	}
	return err
}
func (s *Screen) privateModelWrite(w ScreenWidget) error { return s.privateModelCall(w, 1) }
func (s *Screen) privateModelAttach(w ScreenWidget) error {
	if w.Kind != "Leaderhead" && w.Kind != "ModelMovie" && !w.HasUnitPortraitInvocation() {
		return nil
	}
	return s.privateModelCall(w, 4)
}

func (s *Screen) privateModelDetachBranch(pos int) ([]ScreenWidget, error) {
	if s.privateModels == nil {
		return nil, nil
	}
	if err := s.activity.admit(1); err != nil {
		return nil, err
	}
	var retired []ScreenWidget
	dead := map[string]bool{}
	for i := pos; i < len(s.Widgets); i++ {
		w := s.Widgets[i]
		if i != pos && !dead[w.Parent] {
			continue
		}
		if w.Name != "" {
			dead[w.Name] = true
		}
		if err := s.privateModelCall(w, 2); err != nil {
			return retired, err
		}
		retired = append(retired, w)
	}
	return retired, nil
}

func (o *Owner) privateModelsForScreen(screen *Screen, method uint8) error {
	if o.privateModels == nil {
		return nil
	}
	if err := o.activity.admit(1); err != nil {
		return err
	}

	borrow := *screen
	borrow.activity = o.activity
	borrow.privateModels = o.privateModels
	for _, w := range screen.Widgets {
		if err := borrow.privateModelCall(w, method); err != nil {
			return err
		}
	}
	return nil
}
