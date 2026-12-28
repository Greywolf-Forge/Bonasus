//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
)

func BeginWorldAmbience(p gamecore.Provider) (*WorldAmbience, func(), error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, nil, err
	}
	done := func() {}
	out := h.output
	if !out.Ready() || !h.plots.live {
		return nil, done, nil
	}
	camera := new(audio.AmbientCamera)
	scene := &WorldAmbience{camera: camera}
	var play audio.Play
	for _, tag := range []struct {
		name string
		out  *audio.Play
	}{
		{"AS2D_CLOUDWIND", &play}, {"AS2D_RIVERAMB", &scene.river}, {"AS2D_GOODYMUSIC", &scene.goody},
	} {
		if *tag.out, _, err = h.tags.NamedPlay(tag.name, [3]float32{}); err != nil {
			return nil, done, err
		}
	}
	if !out.Submit(audio.Command{Kind: audio.OpenWorldAmbience, Ambient: camera, Play: play}) {
		return nil, done, nil
	}
	return scene, func() { out.Submit(audio.Command{Kind: audio.CloseWorldAmbience, Ambient: camera}) }, nil
}

func SetProfileAmbienceMute(p gamecore.Provider, profile *userprofile.Profile, muted bool) error {
	return SetProfileAudioMute(p, profile, 4, muted)
}
