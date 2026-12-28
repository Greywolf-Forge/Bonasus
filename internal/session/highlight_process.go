// SPDX-License-Identifier: MIT
package session

import "bonasusx5/internal/presentation"

func (s *unitFrameState) highlightProcess() *float32 {
	if s.glowProcess == nil {
		s.glowProcess = new(float32)
	}
	return s.glowProcess
}

func (s *unitFrameState) sampleHighlightProcess() {
	target := s.highlightProcess()
	*target = presentation.ProcessPresentationSeconds()
}
