//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "profile_services.h"
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/cgo"
	"time"
	"unsafe"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/userprofile"
)

type profileHost struct {
	publishCloudFog func(bool)
	waterAvailable  func() bool
	publishWater    func(bool)
	publishPacing   func(userprofile.Pacing)
	display         profileDisplay

	clockOn, hours24, clockJustTurnedOn bool
	runtime                             *Runtime
	profile                             *userprofile.Profile
	alarm                               *presentation.Alarm
	names                               []string
	listed                              bool
}

func (r *Runtime) BindCloudFog(publish func(bool)) error {
	h := r.profileHost
	if publish != nil {
		enabled := false
		if h.profile != nil {
			var err error
			enabled, err = h.profile.Selection.CloudFog()
			if err != nil {
				return err
			}
		}
		publish(enabled)
	}
	h.publishCloudFog = publish
	return nil
}

func (r *Runtime) BindColonizationWater(available func() bool, publish func(bool)) error {
	h := r.profileHost
	if publish != nil && h.profile != nil {
		selected, err := h.profile.Selection.ColonizationWater()
		if err != nil {
			return err
		}
		publish(selected)
	}
	h.waterAvailable, h.publishWater = available, publish
	return nil
}

func (r *Runtime) BindFramePacing(publish func(userprofile.Pacing)) error {
	h := r.profileHost
	h.publishPacing = publish
	if h.profile == nil {
		return nil
	}
	return h.announcePacing(h.profile)
}

func (h *profileHost) announcePacing(p *userprofile.Profile) error {
	if h.publishPacing == nil {
		return nil
	}
	pacing, err := p.Selection.Pacing()
	if err != nil {
		return err
	}
	h.publishPacing(pacing)
	return nil
}

func (h *profileHost) read(method int, index int64) (any, error) {
	if err := h.runtime.ready(); err != nil {
		return nil, err
	}
	if method == C.X5_PROFILE_PLAYER_OPTION || method == C.X5_PROFILE_GRAPHIC_OPTION {
		return session.ClientOption(h.runtime.provider, method == C.X5_PROFILE_GRAPHIC_OPTION, index)
	}
	switch method {
	case C.X5_APP_SET_NO_INTRO:
		h.runtime.noIntroMovie = index != 0
		return nil, nil
	case C.X5_CLOCK_TEXT:
		return presentation.ClockText(time.Now(), h.hours24, h.alarm.Enabled())
	case C.X5_RESOLUTION_GET:
		if h.display.active < 0 || h.display.active >= len(h.display.modes) {
			return nil, errors.New("no active resolution in the bound display")
		}
		return int64(h.display.active), nil
	case C.X5_ALARM_HOURS, C.X5_ALARM_MINUTES:
		hours, minutes := h.alarm.Remaining(time.Now())
		if method == C.X5_ALARM_HOURS {
			return int64(hours), nil
		}
		return int64(minutes), nil
	case C.X5_ALARM_ENABLED:
		return h.alarm.Enabled(), nil
	case C.X5_PROFILE_GRID, C.X5_PROFILE_YIELDS, C.X5_PROFILE_MAP, C.X5_PROFILE_SCORES:

		if h.profile == nil {
			if method == C.X5_PROFILE_MAP {
				display, err := session.MapDisplay(h.runtime.provider)
				return display.BareMap, err
			}
			if method == C.X5_PROFILE_GRID {
				return session.MapGrid(h.runtime.provider)
			}
			if method == C.X5_PROFILE_SCORES {
				v, _, err := session.HUDQuery(h.runtime.provider, "isScoresVisible", 0, 0)
				return v != 0, err
			}
			return false, nil
		}
		switch method {
		case C.X5_PROFILE_GRID:
			return h.profile.Grid, nil
		case C.X5_PROFILE_YIELDS:
			return h.profile.Yields, nil
		case C.X5_PROFILE_MAP:
			return h.profile.Map, nil
		default:
			return h.profile.Scores, nil
		}
	case C.X5_CLOCK_LATCH:
		return h.clockJustTurnedOn, nil
	case C.X5_CLOCK_GET:
		return h.clockOn, nil
	case C.X5_HOURS24_GET:
		return h.hours24, nil
	case C.X5_CLOCK_SET, C.X5_HOURS24_SET, C.X5_CLOCK_LATCH_SET:
		if index != 0 && index != 1 {
			return nil, errors.New("expected a boolean clock setting")
		}
		if method == C.X5_CLOCK_LATCH_SET {
			h.clockJustTurnedOn = index != 0
			return nil, nil
		}
		if method == C.X5_CLOCK_SET {
			h.clockOn = index != 0
			h.clockJustTurnedOn = true
		} else {
			h.hours24 = index != 0
		}
		if h.profile != nil {
			h.profile.Clock, h.profile.Hours24 = h.clockOn, h.hours24
		}
		return nil, nil
	}
	if h.profile == nil {
		return nil, errors.New("no active BTS user profile")
	}
	switch method {
	case C.X5_GRAPHICS_LEVEL_GET:
		return int64(h.profile.GraphicsLevel), nil
	case C.X5_ANTI_ALIASING_GET:
		return int64(h.profile.AA), nil
	case C.X5_MAIN_MENU_GET:
		return int64(h.profile.MainMenu), nil
	case C.X5_RENDER_QUALITY_GET:
		return int64(h.profile.Render), nil
	case C.X5_MOVIE_QUALITY_GET:
		return int64(h.profile.Movie), nil
	case C.X5_BONASUS_FOG_GET:
		if h.profile.Selection == nil {
			return nil, nil
		}
		enabled, err := h.profile.Selection.CloudFog()
		if enabled {
			return int64(1), err
		}
		return int64(0), err
	case C.X5_BONASUS_WATER_GET:
		if h.profile.Selection == nil || h.waterAvailable != nil && !h.waterAvailable() {
			return nil, nil
		}
		return h.profile.Selection.ColonizationWater()
	case C.X5_BONASUS_VSYNC_GET, C.X5_BONASUS_LIMIT_GET:
		if h.profile.Selection == nil {
			return nil, nil
		}
		pacing, err := h.profile.Selection.Pacing()
		if method == C.X5_BONASUS_VSYNC_GET {
			return pacing.VSync, err
		}
		return int64(pacing.Limit), err
	case C.X5_GLOBE_QUALITY_GET:
		return int64(h.profile.Globe), nil
	case C.X5_RESOLUTION_SET:
		return h.setResolution(index)
	case C.X5_PROFILE_MUTED, C.X5_PROFILE_VOLUME:
		bus, err := h.audioBus(int(index))
		if err != nil {
			return nil, err
		}
		if method == C.X5_PROFILE_VOLUME {
			return int64(bus.Volume), nil
		}
		return bus.Muted, nil
	case C.X5_LIST_LOAD:
		h.names, h.listed = nil, false
		names, err := h.profile.Selection.Names()
		if err != nil {
			return nil, err
		}
		h.names, h.listed = names, true
		return nil, nil
	case C.X5_LIST_COUNT, C.X5_LIST_NAME:
		if !h.listed {
			return nil, errors.New("profile file list has not been loaded")
		}
		if method == C.X5_LIST_COUNT {
			return int64(len(h.names)), nil
		}
		if index < 0 || index >= int64(len(h.names)) {
			return nil, fmt.Errorf("profile ordinal %d outside current list", index)
		}
		return h.names[index], nil
	case C.X5_VOICE_CAPTURE_DEVICE:
		return int64(h.profile.CaptureDevice), nil
	case C.X5_VOICE_PLAYBACK_DEVICE:
		return int64(h.profile.PlaybackDevice), nil
	case C.X5_VOICE_CAPTURE_VOLUME:
		return int64(h.profile.CaptureVolume), nil
	case C.X5_VOICE_PLAYBACK_VOLUME:
		return int64(h.profile.PlaybackVolume), nil
	case C.X5_EFFECTIVE_VOICE:
		if !h.profile.Voice {
			return false, nil
		}
		modem, e := session.IsModem(h.runtime.provider)
		return !modem, e
	case C.X5_SPEAKER_CURRENT:
		return []byte(h.profile.Speaker), nil
	case C.X5_MUSIC_PATH_GET:
		return []byte(h.profile.MusicPath), nil
	case C.X5_SPEAKER_NAME:
		name, found, err := session.SpeakerName(h.runtime.provider, index)
		if err != nil {
			return nil, err
		}
		if found {
			return []byte(name), nil
		}

		const alias = (0x2e0 - 0x13c) / 0x1c
		if index == alias {
			return []byte(h.profile.MusicPath), nil
		}
		return nil, fmt.Errorf("speaker ordinal %d outside active AudioDefines", index)
	default:
		return nil, errors.New("unknown profile method")
	}
}

func (h *profileHost) audioBus(index int) (*userprofile.Audio, error) {
	channels := h.profile.AudioChannels()
	if index < 0 || index >= len(channels) {
		return nil, fmt.Errorf("unknown PFL audio channel %d", index)
	}
	return channels[index], nil
}

//export x5_go_profile_change
func x5_go_profile_change(token C.uintptr_t, method, index, value C.int, name *C.char, length C.size_t, failure **C.char) {
	h := cgo.Handle(token).Value().(*profileHost)
	err := h.runtime.ready()
	if err == nil && (method == C.X5_ALARM_ARM || method == C.X5_ALARM_CLEAR) {
		if method == C.X5_ALARM_CLEAR {
			h.alarm.Clear()
		} else {
			err = h.alarm.Arm(time.Now(), int32(index), int32(value))
		}
		if err != nil {
			*failure = C.CString(err.Error())
		}
		return
	}
	if err == nil && h.profile == nil {
		if method == C.X5_GRAPHICS_LEVEL_SET {
			return
		}
		err = errors.New("no active user profile")
	}
	if err == nil {
		switch method {

		case C.X5_MAIN_MENU_SET:

			h.profile.MainMenu = int32(value)
			if present := h.runtime.presentMenuScene; present != nil {
				var path string
				path, err = session.MainMenuScene(h.runtime.provider, int32(value))
				if err == nil {

					if renderErr := present(path); renderErr != nil {
						if errors.Is(renderErr, context.Canceled) {
							err = renderErr
						} else {
							fmt.Fprintf(os.Stderr, "Menu scene %q unavailable: %v\n", path, renderErr)
						}
					}
				}
			}
		case C.X5_GRAPHICS_LEVEL_SET:
			err = session.SetGraphicsLevel(h.runtime.provider, h.profile, int32(value))
		case C.X5_RENDER_QUALITY_SET:

			err = session.BindRenderQuality(h.runtime.provider, int32(value))
			if err == nil {
				h.profile.Render = int32(value)
			}
		case C.X5_MOVIE_QUALITY_SET:

			h.profile.Movie = int32(value)
		case C.X5_BONASUS_FOG_SET:
			if value != 0 && value != 1 {
				err = errors.New("Fog of War style requires 0 or 1")
			} else if err = h.profile.SetCloudFog(value == 1); err == nil && h.publishCloudFog != nil {
				h.publishCloudFog(value == 1)
			}
		case C.X5_BONASUS_WATER_SET:
			if value != 0 && value != 1 {
				err = errors.New("Colonization water requires 0 or 1")
			} else if h.waterAvailable != nil && !h.waterAvailable() {
				err = errors.New("Colonization water is unavailable")
			} else if err = h.profile.SetColonizationWater(value == 1); err == nil && h.publishWater != nil {
				h.publishWater(value == 1)
			}
		case C.X5_BONASUS_VSYNC_SET:
			if value != 0 && value != 1 {
				err = errors.New("VSync requires 0 or 1")
			} else if err = h.profile.SetVSync(value == 1); err == nil {
				err = h.announcePacing(h.profile)
			}
		case C.X5_BONASUS_LIMIT_SET:
			if err = h.profile.SetFrameLimit(int(value)); err == nil {
				err = h.announcePacing(h.profile)
			}
		case C.X5_ANTI_ALIASING_SET:

			h.profile.AA = int32(value)
		case C.X5_GLOBE_QUALITY_SET:

			h.profile.Globe = int32(value)
		case C.X5_SET_SPEAKER:
			raw := string(unsafe.Slice((*byte)(unsafe.Pointer(name)), int(length)))
			err = session.SetSpeakerConfig(h.runtime.provider, h.profile, raw, value != 0)
		case C.X5_SET_VOICE:
			h.profile.Voice = value != 0
		case C.X5_SET_CAPTURE_DEVICE:
			h.profile.CaptureDevice = int32(value)
		case C.X5_SET_PLAYBACK_DEVICE:
			h.profile.PlaybackDevice = int32(value)
		case C.X5_SET_CAPTURE_VOLUME:
			h.profile.CaptureVolume = int32(value)
		case C.X5_SET_PLAYBACK_VOLUME:
			h.profile.PlaybackVolume = int32(value)
		case C.X5_PROFILE_RESET:
			switch value {
			case 0:
				err = session.ResetPlayerOptions(h.runtime.provider)
			case 2:
				err = session.ResetGraphicsOptions(h.runtime.provider, h.profile)
			case 3:
				err = session.ResetAudioOptions(h.runtime.provider, h.profile)
			case 4:
				h.clockOn, h.hours24, h.clockJustTurnedOn = false, false, false
				h.profile.Clock, h.profile.Hours24 = false, false
			default:
				err = fmt.Errorf("Options reset group %d has no qualified runtime receiver", value)
			}
		case C.X5_PROFILE_SAVE:
			err = h.profile.SaveSelected(string(unsafe.Slice((*byte)(unsafe.Pointer(name)), int(length))))
		case C.X5_PROFILE_SET_GRAPHIC:
			err = session.ChangeGraphicOption(h.runtime.provider, int(index), value != 0)
		case C.X5_PROFILE_SET_VOLUME:
			err = session.SetProfileAudioVolume(h.runtime.provider, h.profile, int(index), int32(value))
		case C.X5_PROFILE_MUTE:
			err = session.SetProfileAudioMute(h.runtime.provider, h.profile, int(index), value != 0)
		default:
			err = errors.New("unknown user profile change")
		}
	}
	if err != nil {
		*failure = C.CString(err.Error())
	}
}

//export x5_go_profile_read
func x5_go_profile_read(token C.uintptr_t, method C.int, index C.int64_t, out *C.x5_profile_result) {
	h := cgo.Handle(token).Value().(*profileHost)
	v, err := h.read(int(method), int64(index))
	if err != nil {
		out.failure = C.CString(err.Error())
		return
	}
	switch x := v.(type) {
	case nil:
		out.kind = C.X5_PROFILE_NONE
	case int64:
		out.kind = C.X5_PROFILE_INTEGER
		out.n = C.int64_t(x)
	case bool:
		out.kind = C.X5_PROFILE_BOOL
		if x {
			out.n = 1
		}
	case []byte:
		out.kind = C.X5_PROFILE_BYTES
		out.n = C.int64_t(len(x))
		out.value = (*C.char)(C.CBytes(x))
	case string:
		out.kind = C.X5_PROFILE_TEXT
		out.value = C.CString(x)
	}
}
