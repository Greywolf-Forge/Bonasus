//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
)

func (r *Runtime) ShowWorldInterface() error {
	if err := r.ready(); err != nil {
		return err
	}
	if err := session.SetShowInterface(r.provider, session.InterfaceShow); err != nil {
		return err
	}
	return r.UpdateMainMinimapSection()
}

func (r *Runtime) UpdateScreenHover() error {
	if err := r.ready(); err != nil {
		return err
	}
	if r.tabs == nil {
		return nil
	}
	hit, err := session.RefreshHelpTarget(r.provider, r.tabs)
	if err != nil {
		return err
	}
	return r.tabs.UpdateScreenCursor(hit, r.notifyScreenCursor)
}

func (r *Runtime) visitForced(method string) error {
	return r.uiCall(func() error {
		return r.tabs.VisitForcedScreens(func(id int32) error {
			if e := r.Import("CvScreensInterface"); e != nil {
				return e
			}
			return r.invokeMember("CvScreensInterface", method, []int64{int64(id)}, true, nil)
		})
	})
}

func (r *Runtime) AdvanceInterface(t gfc.ScreenTick, quarter func() error) error {
	if err := r.ready(); err != nil {
		return err
	}
	if r.tabs == nil {
		return nil
	}
	retiring, e := session.InterfaceRetiring(r.provider)
	if e != nil {
		return e
	}
	if !retiring {
		if e = session.RefreshMousePlot(r.provider); e != nil {
			return e
		}
		if e = r.UpdateScreenHover(); e != nil {
			return e
		}
		if e = r.visitForced("forceScreenRedraw"); e != nil {
			return e
		}
	}
	if e = r.interfaceClock.Quarter(session.GameMilliseconds, func() error {
		if err := r.visitForced("forceScreenUpdate"); err != nil {
			return err
		}
		if e := session.CheckInterfaceRetirement(r.provider); e != nil {
			return e
		}
		if err := session.AdvanceHelpQuarter(r.provider); err != nil {
			return err
		}
		if quarter != nil {
			if e := quarter(); e != nil {
				return e
			}
		}
		if e := session.AdvanceSelectionQuarter(r.provider); e != nil {
			return e
		}
		if e := session.UpdatePlayerInfo(r.provider, false); e != nil {
			return e
		}
		if e := session.UpdateMapFlagSymbols(r.provider); e != nil {
			return e
		}
		if e := session.AdvanceWorldSoundtrack(r.provider); e != nil {
			return e
		}
		return r.ManageHiddenScreens()
	}); e != nil {
		return e
	}
	done, e := session.ApplicationDone(r.provider)
	if e != nil || done {
		return e
	}
	if e = session.DispatchDelayedCityClick(r.provider); e != nil {
		return e
	}
	if e = session.UpdateInterfaceFog(r.provider); e != nil {
		return e
	}
	if e = r.UpdateMainMinimapSection(); e != nil {
		return e
	}
	if e = session.UpdateInterfaceCursor(r.provider); e != nil {
		return e
	}
	if e = session.UpdateMapIndicators(r.provider); e != nil {
		return e
	}
	if e = session.UpdatePlotLayers(r.provider); e != nil {
		return e
	}
	if e = session.UpdateMapCenterUnit(r.provider); e != nil {
		return e
	}
	if e = session.UpdatePlayerInfo(r.provider, true); e != nil {
		return e
	}
	if e = r.UpdatePresentedScreens(t); e != nil {
		return e
	}
	return r.uiCall(func() error {
		targets := r.tabs.MinimapSurfaces(true)
		return session.PublishMinimapFog(r.provider, func(x, y int, a float32) error {
			for _, s := range targets {
				if err := s.SetFog(x, y, a); err != nil {
					return err
				}
			}
			return nil
		})
	})
}
