//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
)

func profileAudioChannel(profile *userprofile.Profile, index int) (*userprofile.Audio, error) {
	if profile == nil {
		return nil, errors.New("absent audio user profile")
	}
	channels := profile.AudioChannels()
	if index < 0 || index >= len(channels) {
		return nil, fmt.Errorf("unknown PFL audio channel %d", index)
	}
	return channels[index], nil
}

func SetProfileAudioVolume(p gamecore.Provider, profile *userprofile.Profile, index int, value int32) error {
	if err := Check(p); err != nil {
		return err
	}
	return activeClient.Load().host.setProfileAudioVolume(profile, index, value)
}

func (h *services) setProfileAudioVolume(profile *userprofile.Profile, index int, value int32) error {
	bus, err := profileAudioChannel(profile, index)
	if err != nil {
		return err
	}

	if value < 0 || value > userprofile.DefaultVolumeStops {
		return fmt.Errorf("volume %d outside active slider stops", value)
	}
	bus.Volume = value
	h.output.Submit(audio.Command{
		Kind: audio.SetBusValue,
		Bus:  audio.BusChange{Index: index, Kind: audio.BusVolume, Volume: value},
	})
	return nil
}

func SetProfileAudioMute(p gamecore.Provider, profile *userprofile.Profile, index int, muted bool) error {
	if err := Check(p); err != nil {
		return err
	}
	return activeClient.Load().host.setProfileAudioMute(p, profile, index, muted)
}

func (h *services) setProfileAudioMute(p gamecore.Provider, profile *userprofile.Profile, index int, muted bool) error {
	bus, err := profileAudioChannel(profile, index)
	if err != nil {
		return err
	}
	changed := bus.Muted != muted

	if index == 4 && changed {
		if muted {
			err = h.output.SetAmbienceAllowed(false)
		} else if !profile.Master.Muted {
			err = h.output.SetAmbienceAllowed(true)
		}
		if err != nil {
			return err
		}
	}
	bus.Muted = muted
	h.output.Submit(audio.Command{
		Kind: audio.SetBusValue,
		Bus:  audio.BusChange{Index: index, Kind: audio.BusMute, Muted: muted},
	})
	if !changed || index > 1 {
		return nil
	}

	if muted {
		h.soundtrack.muted = true
		h.stopSoundtrack()
		if index == 0 {
			return h.output.SetAmbienceAllowed(false)
		}
		return nil
	}
	otherMuted := profile.Master.Muted
	if index == 0 {
		otherMuted = profile.Music.Muted
	}
	if !otherMuted {
		h.soundtrack.muted = false
		if err := h.updateMenuSound(p); err != nil {
			return err
		}
	}
	if index == 0 && !h.soundtrack.main && !profile.Ambience.Muted {
		return h.output.SetAmbienceAllowed(true)
	}
	return nil
}

func ResetAudioOptions(p gamecore.Provider, profile *userprofile.Profile) error {
	if err := Check(p); err != nil {
		return err
	}
	if profile == nil {
		return errors.New("absent audio user profile")
	}
	activeClient.Load().host.resetProfileAudio(profile)
	return nil
}

func (h *services) resetProfileAudio(profile *userprofile.Profile) {
	profile.Master = userprofile.Audio{Volume: 20}
	profile.Music = userprofile.Audio{Volume: 15}
	profile.Effects = userprofile.Audio{Volume: 20}
	profile.Speech = userprofile.Audio{Volume: 15}
	profile.Ambience = userprofile.Audio{Volume: 15}
	profile.Interface = userprofile.Audio{Volume: 15}
	profile.Speaker = "Stereo"
	profile.MusicPath = ""

	if !h.soundtrack.main {
		h.stopSoundtrack()
	}
	h.soundtrack.custom = false

	profile.Voice = false
	profile.CaptureVolume = 67
	profile.PlaybackVolume = 67
	profile.CaptureDevice = 0
	profile.PlaybackDevice = 0
}
