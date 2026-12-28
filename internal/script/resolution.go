//go:build bts319 && linux && amd64 && cgo

package script

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/userprofile"
)

type displayStage uint8

const (
	displayIdle displayStage = iota
	displayApplying
	displayPublishing
	displayVisible
	displayRestoring
)

type profileDisplay struct {
	canvas            bool
	exchange          *presentation.ExtentExchange
	modes             []presentation.Mode
	active, candidate int
	serial            uint64
	stage             displayStage
}

func (r *Runtime) BindResolutionExchange(ex *presentation.ExtentExchange) error {
	if e := r.ready(); e != nil {
		return e
	}
	if ex == nil || ex.Requests == nil || ex.Results == nil {
		return errors.New("incomplete resolution exchange")
	}
	h := &r.profileHost.display
	if h.stage != displayIdle && h.exchange != ex {
		return errors.New("moving active display decision to another window")
	}
	h.exchange = ex
	return nil
}

func (h *profileHost) bindModes(d *presentation.Display, saved int) error {
	if h.display.stage != displayIdle {
		return errors.New("profile rebind during a resolution decision")
	}
	if !slices.Equal(h.display.modes, d.Modes) {
		h.display.modes = slices.Clone(d.Modes)
	}
	h.display.active = saved

	if h.display.exchange != nil {
		h.display.active = max(0, slices.Index(d.Modes, d.ViewportMode()))
	}
	return nil
}

func (h *profileHost) requestMode(i int) {
	d := &h.display
	m := d.modes[i]
	h.profile.Width, h.profile.Height = int32(m.Width), int32(m.Height)
	d.exchange.Requests.Post(presentation.ExtentRequest{Serial: d.serial, Width: m.Width, Height: m.Height})
}

func (h *profileHost) setResolution(index int64) (bool, error) {
	d := &h.display
	if index < 0 || index >= int64(len(d.modes)) {
		return false, fmt.Errorf("resolution ordinal %d outside active catalog", index)
	}
	if int(index) == d.active {
		return false, nil
	}
	if d.exchange == nil || h.runtime.tabs == nil {
		return false, errors.New("resolution requires a mapped presentation window")
	}
	if d.stage != displayIdle {
		return false, errors.New("a resolution decision is pending")
	}
	d.serial++
	d.candidate = int(index)
	d.stage = displayApplying
	h.requestMode(d.candidate)
	return true, nil
}

func (r *Runtime) UseLiveProfile(path string) *userprofile.Profile {
	if r.profileHost == nil {
		return nil
	}
	p := r.profileHost.profile
	if p != nil && p.Selection.MatchesPath(path) {
		return p
	}
	return nil
}

func (r *Runtime) refreshResolutionOptions() error {
	result, e := r.invokeSDK("CvOptionsScreenCallbackInterface", "refresh", nil, session.VoidCall)
	if e == nil && !result.Called {
		return errors.New("active Options has no resolution refresh callback")
	}
	return e
}

func (r *Runtime) AdvanceResolution() error {
	h := r.profileHost
	d := &h.display
	if d.exchange == nil {
		return nil
	}
	for _, result := range d.exchange.Results.Take() {
		req := result.Request
		if req.Serial != d.serial || (d.stage != displayApplying && d.stage != displayRestoring) {
			continue
		}
		row := d.candidate
		if d.stage == displayRestoring {
			row = d.active
		}
		m := d.modes[row]
		if req.Width != m.Width || req.Height != m.Height {
			continue
		}
		if result.Err != nil {
			if d.stage == displayRestoring {
				return fmt.Errorf("restore previous display mode: %w", result.Err)
			}
			d.stage = displayRestoring
			h.requestMode(d.active)
			if e := r.refreshResolutionOptions(); e != nil {
				return e
			}
			continue
		}
		if e := r.SetScreenSize(req.Width, req.Height); e != nil {
			return e
		}
		if e := r.uiCall(func() error {
			return r.tabs.RebuildMainScreen(func() error {
				call, e := r.invokeSDK("CvScreensInterface", "showMainInterface", nil, session.VoidCall)
				if e != nil {
					return e
				}
				if !call.Called {
					return errors.New("active world has no Main interface callback")
				}
				return session.InvalidateInterface(r.provider)
			})
		}); e != nil {
			return e
		}

		if e := r.UpdateMainMinimapSection(); e != nil {
			return e
		}
		if d.stage == displayRestoring {
			d.stage = displayIdle
			continue
		}
		var strings [3]string
		for i, key := range []string{"TXT_KEY_OPTIONS_CONFIRM_RESOLUTION", "TXT_KEY_POPUP_YES", "TXT_KEY_POPUP_NO"} {
			var e error
			if r.textCatalog != nil {
				strings[i], e = r.textCatalog.Format(key, nil)
			} else {
				strings[i], e = session.ApplicationText(r.provider, key)
			}
			if e != nil {
				return e
			}
		}
		if e := r.tabs.SetResolutionForm(d.serial, [2]int32{int32(req.Width), int32(req.Height)}, strings); e != nil {
			return e
		}
		d.stage = displayPublishing
	}

	return nil
}

func (r *Runtime) decideResolution(keep bool) error {
	h := r.profileHost
	d := &h.display
	if e := r.tabs.SetResolutionForm(0, [2]int32{}, [3]string{}); e != nil {
		return e
	}
	if keep {
		d.active = d.candidate
		d.stage = displayIdle
		if e := session.DirtyMinimapSection(r.provider); e != nil {
			return e
		}
	} else {
		d.stage = displayRestoring
		h.requestMode(d.active)
	}
	return r.refreshResolutionOptions()
}

func (r *Runtime) ResolutionInput(i gfc.Input) (bool, error) {
	d := &r.profileHost.display
	if shown := i.FormShown; shown != nil {
		if shown.Failed {
			if shown.Serial == d.serial && (d.stage == displayPublishing || d.stage == displayVisible) {
				return true, r.decideResolution(false)
			}
			return true, nil
		}
		if shown.Expired {
			if shown.Serial == d.serial && d.stage == displayVisible {
				return true, r.decideResolution(false)
			}
			return true, nil
		}
		if shown.Serial == d.serial && d.stage == displayPublishing && !shown.At.IsZero() {
			d.stage = displayVisible
		}
		return true, nil
	}
	if !i.IsResolutionDecision() {
		return d.stage != displayIdle, nil
	}
	v, e := r.tabs.FormInput(i)
	if errors.Is(e, gfc.ErrRetiredScreenInput) {
		return true, nil
	}
	if e != nil {
		return true, e
	}
	if v.Serial != d.serial || d.stage != displayVisible {
		return true, nil
	}
	if v.Index != 0 && v.Index != 1 {
		return true, errors.New("unrecognized resolution form row")
	}
	return true, r.decideResolution(v.Index == 0)
}
