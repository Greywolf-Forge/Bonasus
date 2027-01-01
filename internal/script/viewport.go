//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
*/
import "C"

import (
	"bonasusx5/internal/audio"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"errors"
	"runtime/cgo"
)

func (r *Runtime) EngineSettings() (*presentation.EngineSettings, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	return session.EngineSettings(r.provider)
}

func (r *Runtime) SetViewport(v *presentation.ViewExchange) error {
	if err := r.ready(); err != nil {
		return err
	}
	if err := session.BindViewport(r.provider, v); err != nil {
		return err
	}
	r.viewport = v
	return nil
}

//export x5_script_key_down
func x5_script_key_down(token C.uintptr_t, key C.int32_t, modifier C.uint32_t) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if r.ready() != nil {
		return -1
	}
	down, err := session.InputKeyDown(r.provider, int32(key), uint32(modifier))
	if err != nil {
		return -1
	}
	if down {
		return 1
	}
	return 0
}

//export x5_script_view
func x5_script_view(token C.uintptr_t, out *C.x5_view) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if r.ready() != nil {
		return 0
	}
	hidden, err := session.NoTechSplash(r.provider)
	if err != nil {
		return 0
	}
	tab, err := session.CityTab(r.provider)
	if err != nil {
		return 0
	}
	out.city_tab = C.int32_t(tab)
	if hidden {
		out.no_tech_splash = 1
	}
	mode, err := session.ShowInterface(r.provider)
	if err != nil {
		return 0
	}
	out.visibility = C.int32_t(mode)
	s, _ := r.viewport.Read()
	if s.MainMenu {
		out.main_menu = 1
	}
	if s.GlobeUp() {
		out.globe = 1
	}
	if s.HasCamera {
		out.zoom = C.float(s.Zoom)
		out.turn = C.float(s.BaseTurn)
		out.pitch = C.float(s.BasePitch)
	}
	return 1
}

//export x5_script_selection_ready
func x5_script_selection_ready(token C.uintptr_t, value C.int) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if err := r.ready(); err != nil {
		return 0
	}
	if err := session.SetSoundSelectionReady(r.provider, value != 0); err != nil {
		return 0
	}
	return 1
}

//export x5_script_audio
func x5_script_audio(token C.uintptr_t, op C.int, handle, ordinal C.int32_t, x, y, z C.float, out *C.int32_t, failure **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	result, err := r.audioCommand(op, int32(handle), int32(ordinal), [3]float32{float32(x), float32(y), float32(z)})
	if err != nil {
		*failure = C.CString(err.Error())
		return 0
	}
	*out = C.int32_t(result)
	return 1
}

func (r *Runtime) audioCommand(op C.int, id, ordinal int32, pos [3]float32) (int32, error) {
	if err := r.ready(); err != nil {
		return 0, err
	}
	class := audio.TwoD
	if op == C.X5_AUDIO_PLAY3 || op == C.X5_AUDIO_IS3 {
		class = audio.ThreeD
	}
	if op == C.X5_AUDIO_PLAY2 || op == C.X5_AUDIO_PLAY3 {
		return session.PlayScriptSound(r.provider, class, ordinal, pos)
	}
	output, err := session.SoundOutput(r.provider)
	if err != nil {
		return 0, err
	}
	switch op {
	case C.X5_AUDIO_IS2, C.X5_AUDIO_IS3:
		playing, err := output.ScriptPlaying(id, class, ordinal)
		if playing {
			return 1, err
		}
		return 0, err
	case C.X5_AUDIO_VOLUME:
		return 0, output.SetScriptVolume(id, pos[0])
	case C.X5_AUDIO_POSITION:
		return 0, output.SetScriptPosition(id, pos)
	case C.X5_AUDIO_DESTROY:
		return 0, output.DestroyScript(id)
	default:
		return 0, errors.New("unknown CyAudioGame operation")
	}
}

//export x5_script_soundtrack
func x5_script_soundtrack(token C.uintptr_t, ordinal C.int32_t, failure **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	err := r.ready()
	if err == nil {
		err = session.PlayWorldSoundtrack(r.provider, int32(ordinal))
	}
	if err != nil {
		*failure = C.CString(err.Error())
		return 0
	}
	return 1
}

//export x5_script_narrow
func x5_script_narrow(token C.uintptr_t, text *C.char, result, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if e := r.ready(); e != nil {
		*detail = C.CString(e.Error())
		return 0
	}
	encoded, e := session.EncodeNarrow(r.provider, C.GoString(text))
	if e != nil {
		*detail = C.CString(e.Error())
		return 0
	}
	*result = C.CString(encoded)
	return 1
}

//export x5_script_set_visibility
func x5_script_set_visibility(token C.uintptr_t, mode C.int32_t) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if r.ready() != nil || session.SetShowInterface(r.provider, session.InterfaceVisibility(mode)) != nil {
		return 0
	}
	return 1
}

//export x5_script_set_city_tab
func x5_script_set_city_tab(token C.uintptr_t, value C.int32_t) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if r.ready() != nil || session.SetCityTab(r.provider, int32(value)) != nil {
		return 0
	}
	return 1
}

//export x5_script_focus_city
func x5_script_focus_city(token C.uintptr_t, city, building C.int32_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	err := r.ready()
	if err == nil {
		err = session.FocusCityBuilding(r.provider, int32(city), int32(building))
	}
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	return 1
}
