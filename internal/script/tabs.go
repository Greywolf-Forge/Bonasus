//go:build bts319 && linux && amd64 && cgo

package script

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime/cgo"
	"strings"
	"unsafe"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/session"
)

func (r *Runtime) ScreenTheme() (*theme.Registry, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	if r.styles == nil {
		source, entry, err := session.ThemeSource(r.provider)
		if err != nil {
			return nil, err
		}
		styles, err := theme.Load(source, entry)
		if err != nil {
			return nil, err
		}
		r.styles = styles
	}
	return r.styles, nil
}

func (r *Runtime) bindSimulationControls(owner *gfc.Owner) error {
	if err := r.BindTabs(owner); err != nil {
		return err
	}
	var banks *gametext.CaptionBanks
	return r.BindTextMeasure(func(text string) (int32, error) {
		if banks == nil {
			var err error
			banks, err = session.CaptionGameFonts(r.provider)
			if err != nil {
				return 0, err
			}
		}
		return caption.BitmapWidth(banks, text)
	})
}

func (r *Runtime) BindTabs(owner *gfc.Owner) error {
	if e := r.ready(); e != nil {
		return e
	}
	if owner == nil || r.tabs != nil {
		return errors.New("GFC needs a single live Go owner")
	}
	token := cgo.NewHandle(r)
	var f C.x5_python_failure
	names := C.CString(strings.Join(gfc.Methods(), " "))
	defer C.free(unsafe.Pointer(names))
	screenNames := C.CString(strings.Join(gfc.ScreenMethods(), " "))
	defer C.free(unsafe.Pointer(screenNames))
	if C.x5_python_tabs_bind_v1(r.handle, C.uintptr_t(token), names, screenNames, &f) == 0 {
		token.Delete()
		return errors.New(C.GoString(&f.message[0]))
	}
	owner.BindInfoGraphic(func(kind gfc.InfoGraphicKind, id int32, background bool) (gfc.ModelGraphic, error) {
		return session.CaptureInfoPreview(r.provider, kind, id, background)
	})
	owner.BindBuildingGraphic(func(b int32, background bool) (gfc.ModelGraphic, error) {
		return session.CaptureBuildingPreview(r.provider, b, background)
	})
	if err := session.BindSpaceShipScreen(r.provider, owner.SpaceShipScreenUp); err != nil {
		return err
	}
	owner.BindSpaceShip(session.SpaceShipSource{Provider: r.provider})
	owner.BindSpaceShipGraphic(func(project, art int32) (gfc.ModelGraphic, error) {
		return session.CaptureSpaceShipPreview(r.provider, project, art)
	})
	owner.BindModelGraphic(func() (gfc.ModelGraphic, error) { return session.CaptureModelGraphic(r.provider) })
	if e := owner.BindPrivateModelLifecycle(gfc.PrivateModelLifecycle{
		PortraitAssets: func(leader int32) (string, string, gfc.PortraitRig, error) {
			return session.LeaderPortraitAssets(r.provider, leader)
		},
		PortraitAction: session.LeaderMotion,
		Leader: func(frame *gfc.Frame, screen uint64, w gfc.ScreenWidget, cmd gfc.LeaderCommand, value int32) error {
			return session.ApplyLeaderCommand(r.provider, frame, screen, w, cmd, value)
		},
		NoMovies: r.NoMovies,
		Pointer: func(frame *gfc.Frame, screen uint64, w gfc.ScreenWidget, pointer gfc.PrivateScenePointer) (bool, gfc.PrivateScenePointerResult, error) {
			return session.ApplyPrivateScenePointer(r.provider, frame, screen, w, pointer)
		},
		Advance: func(frame *gfc.Frame, screen uint64, seconds float32) error {
			return session.AdvancePrivateModelScreen(r.provider, frame, screen, seconds)
		},
		Create: func(frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
			return session.CreatePrivateModel(r.provider, frame, screen, w)
		},
		Attach: func(frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
			return session.AttachPrivateModel(r.provider, frame, screen, w)
		},
		Write: func(frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
			return session.WritePrivateModel(r.provider, frame, screen, w)
		},
		Detach: func(frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
			return session.DetachPrivateModel(r.provider, frame, screen, w)
		},
		Retire: func(frame *gfc.Frame, screen uint64, w gfc.ScreenWidget) (bool, error) {
			return session.RetirePrivateModel(r.provider, frame, screen, w)
		},
	}); e != nil {
		return e
	}
	owner.BindPortraitTypes(func(unit int32) (gfc.UnitPortrait, error) { return session.CaptureUnitTypePortrait(r.provider, unit) })
	owner.BindPortraits(func(owner, id int32) (gfc.UnitPortrait, error) {
		return session.CaptureUnitPortrait(r.provider, owner, id)
	})
	owner.BindTableRowRescale(func() (bool, error) {
		s, e := session.EngineSettings(r.provider)
		if e != nil {
			return false, e
		}
		return s.Int("TableRowHeight", 0) != 0, nil
	})
	owner.BindTableCities(func(names []string) error { return session.SyncTableCities(r.provider, names) })
	owner.BindFlags(func(player int32) (gfc.FlagAppearance, error) { return session.CaptureFlag(r.provider, player) })
	owner.BindWidgetHelpSource(func() (gfc.HelpSource, bool, error) { return session.WidgetHelpSource(r.provider) })
	owner.BindGraphSources(func() (string, int32, int32, error) { return session.GraphSources(r.provider) })
	owner.BindColors(func(id int32) ([4]float32, error) { return session.InfoColor(r.provider, id) })
	owner.BindStyles(func(name string) (*theme.Style, error) {
		styles, err := r.ScreenTheme()
		if err != nil {
			return nil, err
		}
		return styles.Lookup(name)
	})
	owner.BindMovieCloseAction(session.CloseScreenWidgetType())
	owner.BindInterfaceGraphic(func(tag string) (string, error) { return session.InterfaceGraphic(r.provider, tag) })
	owner.BindScreenTimer(session.GameMilliseconds, r.notifyMovieDone)
	owner.BindScreenDying(r.notifyScreenOff)
	owner.BindScreenRegistration(func(id int32) error {
		if e := r.Import("CvScreensInterface"); e != nil {
			return e
		}
		return r.invokeMember("CvScreensInterface", "toggleSetScreenOn", []int64{int64(id)}, true, nil)
	})
	owner.BindMinimap(func() (image.Point, image.Point, error) { return session.MinimapExtents(r.provider) }, func(s *minimap.Surface) error { return session.InitializeMinimapColor(r.provider, s) })
	owner.BindMinimapView(r.minimapShown, r.minimapSection)
	owner.BindMinimapCameraMain(func() (gfc.MinimapCameraMain, error) { return session.MinimapCamera(r.provider) })
	owner.BindMinimapWorld(func() (image.Point, bool, error) { return session.MinimapSelection(r.provider) }, func() (minimap.Projection, error) { return session.MinimapLandscape(r.provider) })
	var clear *[4]float32
	owner.BindMinimapColors(func(s *minimap.Surface, mode int, alpha float32) error {
		return session.UpdateMinimapTerritory(r.provider, s, mode, alpha)
	}, func() ([4]float32, error) {
		if clear != nil {
			return *clear, nil
		}
		color, err := session.MinimapClearColor(r.provider)
		if err == nil {
			clear = &color
		}
		return color, err
	})
	owner.BindMinimapRefresh(func(s *minimap.Surface) error { return session.RefreshMinimap(r.provider, s) })
	r.tabs = owner
	r.tabService = token
	if e := session.BindBuilderUI(r.provider, r.builderPhase, r.screenMouse); e != nil {
		return e
	}
	if err := session.BindScreenReceivers(r.provider, owner.MainMinimap, func() []*minimap.Surface { return owner.MinimapSurfaces(false) }, owner.NonpassingScreen, r.beginWorldScreens, r.endWorldScreens, r.forceScreenUpdates); err != nil {
		return err
	}
	return session.BindMainCameraMinimap(r.provider, owner.BorrowMainMinimapForCamera, owner.FirstCopyMainMinimapForCamera)
}

func (r *Runtime) SetScreenSize(width, height int) error {
	if err := r.ready(); err != nil {
		return err
	}
	if r.tabs == nil || width <= 0 || height <= 0 || width > math.MaxInt32 || height > math.MaxInt32 {
		return errors.New("invalid mapped client for GFC")
	}
	if err := r.tabs.SetClientSize(int32(width), int32(height)); err != nil {
		return err
	}
	if err := session.SetWindowSize(r.provider, width, height); err != nil {
		return err
	}
	return session.BindMappedClient(r.provider)
}

func (r *Runtime) uiCall(run func() error) (err error) {
	if r.tabs == nil || r.uiActive {
		return run()
	}
	if err = session.Check(r.provider); err != nil {
		return err
	}
	if err = r.tabs.Begin(); err != nil {
		return err
	}
	complete := false
	r.uiActive = true
	defer func() {
		r.uiActive = false
		if finishErr := r.tabs.Finish(complete); finishErr != nil {
			err = errors.Join(err, finishErr)
		}
	}()
	err = run()
	if hostErr := session.Check(r.provider); hostErr != nil && !errors.Is(err, hostErr) {
		err = errors.Join(err, hostErr)
	}
	complete = err == nil
	if !complete {
		if dialogs, nodes := r.tabs.PendingSize(); dialogs > 0 {
			err = fmt.Errorf("%w (discarded %d GFC dialogs containing %d nodes)", err, dialogs, nodes)
		}
	}
	return err
}

func tabArgument(v C.x5_gfc_arg) (any, error) {
	switch v.kind {
	case C.X5_UI_NONE:
		return nil, nil
	case C.X5_UI_PLOT:
		plot := (*C.x5_gfc_plot)(unsafe.Pointer(v.text))
		return gfc.PlotPoint{X: int32(plot.x), Y: int32(plot.y), Point: [3]float32{float32(plot.point[0]), float32(plot.point[1]), float32(plot.point[2])}}, nil
	case C.X5_UI_BOOL:
		return v.n != 0, nil
	case C.X5_UI_FLOAT:
		return float64(v.real), nil
	case C.X5_UI_UINT:
		return uint32(v.n), nil
	case C.X5_UI_INT:
		return int32(v.n), nil
	case C.X5_UI_BYTES:

		return unsafe.Slice((*byte)(unsafe.Pointer(v.text)), int(v.size)), nil
	case C.X5_UI_TEXT:
		return string(unsafe.Slice((*byte)(unsafe.Pointer(v.text)), int(v.size))), nil
	case C.X5_UI_ROWS:
		rows := make([]string, int(v.size))
		for i, raw := range unsafe.Slice(v.rows, len(rows)) {
			if raw.kind != C.X5_UI_TEXT {
				return nil, errors.New("GFC row is not text")
			}
			rows[i] = string(unsafe.Slice((*byte)(unsafe.Pointer(raw.text)), int(raw.size)))
		}
		return rows, nil
	}
	return nil, errors.New("unknown GFC argument")
}

//export x5_go_tabs
func x5_go_tabs(token C.uintptr_t, id C.uint64_t, method *C.char, input *C.x5_gfc_arg, count C.size_t, result *C.uint64_t, real *C.double, value **C.char, failure **C.char) (ok C.int) {
	defer func() {
		if why := recover(); why != nil {
			*failure = C.CString(fmt.Sprintf("GFC callback: %v", why))
			ok = 0
		}
	}()
	args := make([]any, int(count))
	for i, v := range unsafe.Slice(input, len(args)) {
		a, e := tabArgument(v)
		if e != nil {
			*failure = C.CString(e.Error())
			return 0
		}
		args[i] = a
	}
	r := cgo.Handle(token).Value().(*Runtime)
	owner := r.tabs
	name := C.GoString(method)
	var number uint64
	var err error
	if name == "getValue" || name == "getRadioValue" {
		var n float32
		n, err = owner.TabNumber(uint64(id), name, args)
		*real = C.double(n)
	} else if name == "getText" || name == "screen.getTableText" || name == "screen.getEditBoxString" {
		var text string
		if name == "getText" {
			text, err = owner.TabText(uint64(id), args)
		} else if name == "screen.getEditBoxString" {
			text, err = owner.EditText(uint64(id), args)
		} else {
			text, err = owner.TableText(uint64(id), args)
		}
		if err == nil {
			*value = C.CString(text)
			number = uint64(len(text))
		}
	} else if op, ok := strings.CutPrefix(name, "diplo."); ok {
		number, err = r.diplomacyCall(op, args)
	} else if tool, ok := strings.CutPrefix(name, "tool."); ok {
		number, err = r.brushCall(uint64(id), tool, args)
	} else if member, ok := strings.CutPrefix(name, "screen."); ok {
		var v int64
		switch {
		case member == "hideScreen" && len(args) == 0:
			err = r.hideScreen(uint64(id))
		case member == "enableWorldSounds":
			v, err = owner.ScreenCall(uint64(id), member, args)
			if err == nil {
				err = session.EnableWorldSounds(r.provider, args[0].(bool))
			}
		case member == "addReligionMovieWidgetGFC":
			v, err = owner.AddReligionMovie(uint64(id), args, r.hideScreen)
		case member == "showScreen":
			var sound string
			sound, err = owner.ShowScreen(uint64(id), args, r.hideScreen)
			if err == nil && sound != "" {
				err = session.PlayScreenSound(r.provider, sound)
			}
		default:
			v, err = owner.ScreenCall(uint64(id), member, args)
		}
		number = uint64(v)
	} else {
		number, err = owner.Invoke(uint64(id), name, args)
	}
	if err != nil {
		*failure = C.CString(err.Error())
		return 0
	}
	*result = C.uint64_t(number)
	return 1
}

func (r *Runtime) beginWorldScreens() error {
	return r.uiCall(func() error { return r.tabs.BeginWorldScreens(r.hideScreen) })
}

func (r *Runtime) endWorldScreens() error {
	if err := r.ready(); err != nil {
		return err
	}
	if r.tabs == nil {
		return nil
	}
	if err := r.visitForced("forceScreenRedraw"); err != nil {
		return err
	}
	if err := r.uiCall(func() error { return r.tabs.EndWorldScreens(r.hideScreen) }); err != nil {
		return err
	}
	return r.tabs.ReplaceForms(nil)
}

func (r *Runtime) forceScreenUpdates() error {
	return r.tabs.UpdateScreens(func(id int32) error {
		if e := r.Import("CvScreensInterface"); e != nil {
			return e
		}

		return r.invokeMember("CvScreensInterface", "forceScreenUpdate", []int64{int64(id)}, true, nil)
	})
}

func (r *Runtime) BindMainCameraPixels() error {
	if err := r.ready(); err != nil {
		return err
	}
	owner := r.tabs
	if owner == nil {
		return errors.New("Main pixels lack the live GFC client owner")
	}
	if r.mainPixelsOwner != nil {
		if r.mainPixelsOwner != owner {
			return errors.New("Main pixel binding changed its GFC owner")
		}
		return session.Check(r.provider)
	}
	read := func() (int32, int32, error) {
		if err := r.ready(); err != nil {
			return 0, 0, err
		}
		if err := session.Check(r.provider); err != nil {
			return 0, 0, err
		}
		if r.tabs != owner {
			return 0, 0, errors.New("Main pixel getter outlived its GFC owner")
		}
		width, height := owner.ClientSize()
		if width <= 0 || height <= 0 {
			return 0, 0, errors.New("Main pixel getter has no established client")
		}
		return width, height, nil
	}
	if err := session.BindMainCameraPixels(r.provider, read); err != nil {
		return err
	}
	r.mainPixelsOwner = owner
	return nil
}
