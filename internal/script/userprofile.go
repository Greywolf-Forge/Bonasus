//go:build bts319 && linux && amd64 && cgo

package script

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"
import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unsafe"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/userprofile"
)

func (r *Runtime) NoIntroMovie() bool { return r.noIntroMovie }

func (r *Runtime) NoMovies() (bool, error) { return session.ClientOption(r.provider, true, 11) }

func (r *Runtime) MainMenuIndex() int32 {
	if r.profileHost != nil && r.profileHost.profile != nil {
		return r.profileHost.profile.MainMenu
	}
	return 0
}

func (r *Runtime) BindUserProfile(p *userprofile.Profile) error {
	return r.BindUserProfileOnDisplay(p, nil)
}

func (r *Runtime) BindUserProfileOnDisplay(p *userprofile.Profile, display *presentation.Display) error {
	return r.BindUserProfileWithDevices(p, display, nil)
}

func (r *Runtime) BindUserProfileWithDevices(p *userprofile.Profile, display *presentation.Display, devices *audio.Devices) error {
	return r.publishUserProfile(p, display, devices, true)
}

func (r *Runtime) RepublishUserProfileWithDevices(p *userprofile.Profile, display *presentation.Display, devices *audio.Devices) error {
	return r.publishUserProfile(p, display, devices, false)
}

func (r *Runtime) publishUserProfile(p *userprofile.Profile, display *presentation.Display, devices *audio.Devices, installSoundMix bool) error {
	if err := r.ready(); err != nil {
		return err
	}
	if p == nil {
		return errors.New("missing user profile")
	}
	if !installSoundMix && (r.profileHost == nil || r.profileHost.profile != p) {
		return errors.New("cannot republish a profile not owned by this runtime")
	}
	data := map[string]any{
		"getVolumeStops":   userprofile.DefaultVolumeStops,
		"getGraphicsLevel": p.GraphicsLevel, "getGlobeViewRenderLevel": p.Globe, "getAntiAliasing": p.AA, "getMovieQualityLevel": p.Movie,
	}
	if devices == nil {
		devices = &audio.Devices{}
	}

	for _, side := range []struct {
		name string
		rows []audio.Device
	}{
		{"Capture", devices.Capture}, {"Playback", devices.Playback},
	} {

		rows := side.rows[:min(len(side.rows), 10)]
		descriptions := make([]string, len(rows))
		for i, dev := range rows {
			descriptions[i] = dev.Description
		}
		data["getNum"+side.name+"Devices"] = len(descriptions)
		data["get"+side.name+"DeviceDesc"] = descriptions
		data["getMax"+side.name+"Volume"] = 100
	}

	if display == nil && r.profileHost.display.canvas {
		display = &presentation.Display{Modes: r.profileHost.display.modes}
	}
	if display != nil {
		if err := r.projectDisplay(data, display, p.Width, p.Height); err != nil {
			return err
		}
	}

	narrow := func(raw []byte) any {
		if strings.IndexByte(string(raw), 0) >= 0 {
			return nil
		}
		return map[string]string{"narrow_bytes": hex.EncodeToString(raw)}
	}
	var rawName []byte
	for _, v := range p.Name {
		if v > 255 {
			return errors.New("PFL name exceeds its Latin-1 representation")
		}
		rawName = append(rawName, byte(v))
	}
	data["getProfileName"] = narrow(rawName)
	if err := r.publishProfileReaders(data); err != nil {
		return err
	}
	if e := session.BindPlayerOptions(r.provider, p.Player); e != nil {
		return e
	}
	if e := session.BindScoreVisibility(r.provider, p.Scores); e != nil {
		return e
	}
	if e := session.BindMapProfile(r.provider, p); e != nil {
		return e
	}
	if e := session.BindWorldVisibility(r.provider, p.Yields, p.Map); e != nil {
		return e
	}
	if e := session.BindRenderQuality(r.provider, p.Render); e != nil {
		return e
	}
	if e := session.BindGraphicsOptions(r.provider, p.Graphics, p.GraphicsLevel); e != nil {
		return e
	}
	if installSoundMix {
		if e := session.BindSoundMix(r.provider, p); e != nil {
			return e
		}
	}
	if publish := r.profileHost.publishCloudFog; publish != nil {
		enabled, err := p.Selection.CloudFog()
		if err != nil {
			return err
		}
		publish(enabled)
	}
	if publish := r.profileHost.publishWater; publish != nil {
		enabled, err := p.Selection.ColonizationWater()
		if err != nil {
			return err
		}
		publish(enabled)
	}
	if err := r.profileHost.announcePacing(p); err != nil {
		return err
	}
	r.profileHost.profile = p
	r.profileHost.clockOn, r.profileHost.hours24 = p.Clock, p.Hours24
	r.profileHost.names, r.profileHost.listed = nil, false
	return nil
}

func (r *Runtime) projectDisplay(data map[string]any, display *presentation.Display, width, height int32) error {
	current, names, err := display.ProfileSelection(width, height)
	if err != nil {
		return err
	}
	if e := r.profileHost.bindModes(display, current); e != nil {
		return e
	}
	data["getResolution"] = r.profileHost.display.active
	data["getResolutionMaxModes"] = len(names)
	data["getResolutionString"] = names
	if display.Samples != nil {
		data["getAntiAliasingMaxMultiSamples"] = display.Samples.MaximumAAOrdinal()
	}
	return nil
}

func (r *Runtime) publishProfileReaders(data map[string]any) error {
	raw, e := json.Marshal(data)
	if e != nil {
		return e
	}
	body := C.CString(string(raw))
	defer C.free(unsafe.Pointer(body))
	var f C.x5_python_failure
	if C.x5_python_profile_v1(r.handle, body, C.uintptr_t(r.profileToken), &f) == 0 {
		return errors.New(C.GoString(&f.message[0]))
	}
	return nil
}

func (r *Runtime) BindSimulationTabs(owner *gfc.Owner, profile *userprofile.Profile) error {
	if err := r.ready(); err != nil {
		return err
	}
	if owner == nil || r.tabs != nil {
		return errors.New("simulation needs a new GFC owner")
	}
	var saved, debug presentation.Mode
	if profile != nil {
		saved = presentation.Mode{Width: int(profile.Width), Height: int(profile.Height)}
	}
	if cat := r.boundCatalog(); cat != nil {
		w, h := cat.DebugResolution()
		debug = presentation.Mode{Width: int(w), Height: int(h)}
	}
	size := presentation.SimulationMode(saved, debug)
	if err := owner.SetClientSize(int32(size.Width), int32(size.Height)); err != nil {
		return err
	}
	return r.BindSimulationCanvas(owner)
}

func (r *Runtime) BindSimulationCanvas(owner *gfc.Owner) error {
	if err := r.ready(); err != nil {
		return err
	}
	if owner == nil || r.profileHost.profile != nil || r.profileHost.display.exchange != nil {
		return errors.New("simulation canvas requires an owner without a window profile")
	}
	width, height := owner.ClientSize()
	if width <= 0 || height <= 0 {
		return errors.New("simulation canvas has no client extent")
	}
	if err := r.bindSimulationControls(owner); err != nil {
		return err
	}
	data := make(map[string]any)
	canvas := presentation.Display{Modes: []presentation.Mode{{Width: int(width), Height: int(height)}}}
	if err := r.projectDisplay(data, &canvas, width, height); err != nil {
		return err
	}
	r.profileHost.display.canvas = true
	return r.publishProfileReaders(data)
}

func (r *Runtime) BindMenuScenePresenter(present func(string) error) error {
	if err := r.ready(); err != nil {
		return err
	}
	r.presentMenuScene = present
	return nil
}

func (r *Runtime) ReadScalar(module, member string, args ...int64) (json.RawMessage, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	if module == "" || member == "" || strings.ContainsRune(module, 0) || strings.ContainsRune(member, 0) {
		return nil, errors.New("invalid Python member path")
	}
	m, a := C.CString(module), C.CString(member)
	defer C.free(unsafe.Pointer(m))
	defer C.free(unsafe.Pointer(a))
	var f C.x5_python_failure
	var out *C.char
	defer func() { C.free(unsafe.Pointer(out)) }()
	if err := r.uiCall(func() error {
		if C.x5_python_scalar_v1(r.handle, m, a, (*C.int64_t)(unsafe.Pointer(unsafe.SliceData(args))), C.size_t(len(args)), &out, &f) == 0 {
			return errors.New(C.GoString(&f.message[0]))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return json.RawMessage(C.GoString(out)), nil
}
