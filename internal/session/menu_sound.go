//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/userprofile"
	"errors"
	"fmt"
	"os"
)

type soundtrackState struct {
	credits                   string
	menuLevel                 audio.TrackLevel
	main                      bool
	profile                   *userprofile.Profile
	current, secondary        int32
	retired, secondaryRetired <-chan struct{}
	countdown, previous       int32
	worldStarted              bool
	custom                    bool
	muted                     bool
}

func (s *soundtrackState) collectRetired() {
	select {
	case <-s.retired:
		s.current, s.retired = 0, nil
	default:
	}
	select {
	case <-s.secondaryRetired:
		s.secondary, s.secondaryRetired = 0, nil
	default:
	}
}

func (h *services) fadeSoundtrack(seconds float32) {
	if h.soundtrack.current == 0 {
		return
	}
	if h.soundtrack.secondary != 0 {
		h.output.Submit(audio.Command{Kind: audio.StopVoice, Handle: h.soundtrack.secondary})
	}
	h.soundtrack.secondary, h.soundtrack.secondaryRetired = h.soundtrack.current, h.soundtrack.retired
	h.output.Submit(audio.Command{Kind: audio.FadeSoundtrack, Handle: h.soundtrack.secondary, FadeOutSeconds: seconds})
	h.soundtrack.current, h.soundtrack.retired = 0, nil
}
func (h *services) stopSoundtrack() {
	if h.soundtrack.secondary != 0 {
		h.output.Submit(audio.Command{Kind: audio.StopVoice, Handle: h.soundtrack.secondary})
		h.soundtrack.secondary, h.soundtrack.secondaryRetired = 0, nil
	}
	if h.soundtrack.current != 0 {
		h.output.Submit(audio.Command{Kind: audio.StopVoice, Handle: h.soundtrack.current})
		h.soundtrack.current = 0
		h.soundtrack.retired = nil
	}
}
func (h *services) updateMenuSound(p gamecore.Provider) error {
	return h.startMenuSound(p, 0)
}

func (h *services) startMenuSound(p gamecore.Provider, fadeIn float32) error {
	if !h.soundtrack.main || !h.output.Ready() {
		return nil
	}
	if h.soundtrack.muted {
		h.stopSoundtrack()
		return nil
	}
	if h.soundtrack.current != 0 {
		return nil
	}
	tag := h.soundtrack.credits
	if tag == "" {
		var index int32
		if h.soundtrack.profile != nil {
			index = h.soundtrack.profile.MainMenu
		}
		var e error
		tag, e = mainMenuSoundtrack(p, index)
		if e != nil {
			return e
		}
	}
	if tag == "" {
		return nil
	}
	play, found, e := h.tags.NamedPlay(tag, [3]float32{})
	if e != nil {
		return e
	}
	if !found {
		fmt.Fprintf(os.Stderr, "Menu soundtrack %q has no active audio row\n", tag)
		return nil
	}
	id, retired, e := h.soundtrack.menuLevel.Start(h.output, play, fadeIn)
	if e != nil {
		return fmt.Errorf("start menu soundtrack %q: %w", tag, e)
	}
	h.soundtrack.current, h.soundtrack.retired = id, retired
	if id > 0 {
		fmt.Fprintf(os.Stderr, "Menu soundtrack started: %s voice=%d\n", tag, id)
	}
	return nil
}
func EnterMainSoundtrack(p gamecore.Provider, profile *userprofile.Profile) error {
	h, e := preMenuOwner(p)
	if e != nil {
		return e
	}
	if h.soundtrack.main {
		return errors.New("main soundtrack already entered")
	}
	if profile != nil {
		if e = BindSoundMix(p, profile); e != nil {
			return e
		}
	}
	h.soundtrack.main = true
	h.soundtrack.menuLevel = audio.TrackLevel{}
	return h.updateMenuSound(p)
}

func ReleaseLoadingSoundtrack(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if h.soundtrack.main {
		h.fadeSoundtrack(2)
		h.soundtrack.main = false
	}
	return nil
}

func OpenLoadingMusic(p gamecore.Provider) (func(), error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if err := ReleaseLoadingSoundtrack(p); err != nil {
		return nil, err
	}
	ordinal, err := h.tags.Lookup(audio.TwoD, "AS2D_OPENING_SLIDESHOW")
	if err != nil {
		return nil, err
	}
	output := h.output

	var id int32
	if ordinal >= 0 && output.Ready() {
		play, found, err := h.tags.NumberedPlay(1, int32(ordinal), [3]float32{})
		if err != nil {
			return nil, err
		}
		if found {
			id, err = output.Start2D(play)
			if err != nil {
				return nil, err
			}
		}
	}
	return func() {
		if id > 0 {
			output.Submit(audio.Command{Kind: audio.FadeSoundtrack, Handle: id, FadeOutSeconds: 2})
			id = -1
		}
	}, nil
}

type CreditsMedia struct {
	Font        *gametext.BitmapBank
	Slides      *presentation.RandomSlides
	LastPicture string
}

func EnterCredits(p gamecore.Provider, media *CreditsMedia) (<-chan struct{}, error) {
	h, e := preMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if !h.soundtrack.main || h.soundtrack.credits != "" || media == nil {
		return nil, errors.New("invalid Credits entry")
	}

	h.graphicsCRT.Seed(GameMilliseconds())
	h.graphicsCRT.Seed(GameMilliseconds())
	cursor, ok := h.graphicsCRT.Begin()
	if !ok {
		return nil, errors.New("Credits graphics stream unavailable")
	}
	track := []string{"AS2D_CREDITS1", "AS2D_CREDITS2"}[cursor.Draw()%2]
	next := *media
	if next.Slides == nil {
		paths, err := randomSlidePaths(p, h)
		if err != nil {
			return nil, err
		}
		next.Slides, err = presentation.NewRandomSlides(paths, &h.graphicsCRT)
		if err != nil {
			return nil, err
		}
		next.LastPicture = paths[0]

		next.Font, err = h.bitmapBank(p, "FONTS_GAMEFONT")
		if err != nil {
			return nil, err
		}
	}
	if !cursor.Commit() {
		return nil, errors.New("Credits graphics stream changed")
	}
	*media = next
	if end := h.queueCredits(track); end != nil {
		return end, nil
	}
	if err := h.updateMenuSound(p); err != nil {
		h.soundtrack.credits = ""
		return nil, errors.Join(err, h.updateMenuSound(p))
	}
	return h.soundtrack.retired, nil
}

func (h *services) queueCredits(track string) <-chan struct{} {
	s := &h.soundtrack
	s.collectRetired()
	s.credits = track
	if s.current != 0 {
		h.fadeSoundtrack(2)
	} else if s.secondary != 0 {

		h.output.Submit(audio.Command{Kind: audio.FadeSoundtrack, Handle: s.secondary, FadeOutSeconds: 2})
	}
	return s.secondaryRetired
}

func ResumeCredits(p gamecore.Provider, retired <-chan struct{}) (<-chan struct{}, error) {
	h, e := preMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if err := h.soundtrack.consumeCreditsEnd(retired); err != nil {
		return nil, err
	}
	e = h.updateMenuSound(p)
	return h.soundtrack.retired, e
}

func (s *soundtrackState) consumeCreditsEnd(retired <-chan struct{}) error {
	expected := s.retired
	if s.current == 0 {
		expected = s.secondaryRetired
	}
	if s.credits == "" || retired == nil || expected != retired {
		return errors.New("stale Credits voice")
	}
	select {
	case <-retired:
		s.collectRetired()
		return nil
	default:
		return errors.New("Credits voice still playing")
	}
}

func LeaveCredits(p gamecore.Provider) error {
	h, e := preMenuOwner(p)
	if e != nil {
		return e
	}
	return h.leaveCredits(p)
}

func (h *services) leaveCredits(p gamecore.Provider) error {
	s := &h.soundtrack
	if s.credits == "" {
		return errors.New("Credits not active")
	}
	s.credits = ""
	if s.current == 0 && s.secondary != 0 {

		s.menuLevel.Reselect(h.output, s.secondary)
		return nil
	}
	if s.current == 0 {
		return h.updateMenuSound(p)
	}

	h.fadeSoundtrack(2.0 / 3)
	return h.startMenuSound(p, 1.0/3)
}
