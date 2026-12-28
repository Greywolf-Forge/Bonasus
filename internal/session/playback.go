//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
	"bonasusx5/internal/xmlhost"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
)

func prepareAudioClips(c *assets.Catalog, cp xmlhost.CodePage) (*audio.Clips, error) {

	var seed [4]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return nil, err
	}
	return audio.OpenClips(c, cp, binary.LittleEndian.Uint32(seed[:]))
}

func (s *audioService) openAudioPlayer(server string, clips *audio.Clips) (*audio.Player, error) {
	if clips == nil {
		return nil, nil
	}
	enabled := true
	s.soundEnabled = &enabled
	if server == "" {
		return nil, nil
	}
	return audio.StartPlayer(context.Background(), server, clips)
}

func BindSoundMix(p gamecore.Provider, profile *userprofile.Profile) error {
	if err := Check(p); err != nil {
		return err
	}
	if profile == nil {
		return errors.New("absent audio user profile")
	}
	m, err := audio.ProfileMix(profile)
	if err != nil {
		return err
	}
	host := activeClient.Load().host
	host.soundtrack.profile = profile
	host.initSpeaker(profile.Speaker)
	wasMuted := host.soundtrack.muted
	host.soundtrack.custom = profile.MusicPath != ""
	host.soundtrack.muted = profile.Master.Muted || profile.Music.Muted
	out := host.output
	if !out.Ready() {
		return nil
	}
	m.Speaker = host.speakerSelection.Startup
	out.Submit(audio.Command{Kind: audio.SetMix, Mix: m})
	if wasMuted != host.soundtrack.muted {
		if host.soundtrack.muted {
			host.stopSoundtrack()
			return nil
		}
		return host.updateMenuSound(p)
	}
	return nil
}
