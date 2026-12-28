// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (s *PlotCurrentBuilder) EntityMetadata(part PlotEntityPart) *nap.PlotMetadata {
	if s == nil {
		return nil
	}
	switch part {
	case PlotParentEntityBody:
		return s.parentState
	case PlotGroundEntityBody:
		return s.groundState
	default:
		return nil
	}
}

func (s *PlotCurrentBuilder) ClearEntityMetadata(part PlotEntityPart) error {
	if s == nil || !s.constructed || s.retiring || s.resetting {
		return errors.New("Plot metadata clear lacks its completed physical builder")
	}
	if part != PlotParentEntityBody && part != PlotGroundEntityBody {
		return errors.New("Plot metadata clear has no actual Parent or Ground role")
	}
	s.EntityMetadata(part).ClearForPlotRebuild()
	return nil
}
