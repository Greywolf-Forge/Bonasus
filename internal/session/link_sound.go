//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"fmt"
	"os"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
)

var errSoundStateUnknown = errors.New("retail Sound+30 is unknown before enabled audio initialization")

func PlayLinkSelect(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	return activeClient.Load().host.playLinkSelect()
}

func (s *audioService) playLinkSelect() error {
	if s.soundEnabled == nil {
		return errSoundStateUnknown
	}
	if !*s.soundEnabled {
		return nil
	}
	play, ok, err := s.tags.NamedPlay("AS2D_IF_LINKSELECT", [3]float32{})
	if err != nil || !ok {
		return err
	}
	_, err = s.output.Start2D(play)
	if audio.IsContentRefusal(err) {
		fmt.Fprintf(os.Stderr, "Audio script declined: %s (category %d, row %d): %v\n", play.ScriptID, play.Category, play.Ordinal, err)
		return nil
	}
	return err
}
