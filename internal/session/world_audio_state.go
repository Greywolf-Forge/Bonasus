package session

import "bonasusx5/internal/audio"

type worldAudioState struct {
	namedDisabled bool
	disabled      bool
}

func (s *worldAudioState) enable(out *audio.Output, current int32, enabled bool) error {
	disabled := !enabled
	if s.disabled == disabled {
		return nil
	}

	if current > 0 && out.Ready() {
		if _, err := out.Set2DPaused(current, disabled); err != nil {
			return err
		}
	}
	s.namedDisabled = disabled

	if out.Ready() {
		if err := out.SetWorldLayersEnabled(enabled); err != nil {
			return err
		}
	}
	s.disabled = disabled
	return nil
}
