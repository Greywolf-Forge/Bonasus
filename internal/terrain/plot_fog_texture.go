// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (s *PlotCurrentBuilder) BindFogSourceTexture(get func() (nap.CurrentSourceTextureReference, error)) error {
	if s == nil || s.finished || s.resetting || s.retiring || s.pending != nil || get == nil {
		return errors.New("Plot Fog source service requires the current SDK builder")
	}
	s.fogSourceTexture = get
	return nil
}

func (s *PlotCurrentBuilder) applyFogSourceTexture(source *nap.CurrentImport) error {
	if s.fogSourceTexture == nil {
		return errors.New("Plot fallback reached a missing physical Fog source service")
	}
	fog, err := s.fogSourceTexture()
	if err != nil {

		return err
	}

	if err := s.tree.ApplyCurrentShaderTexture(source.Root(), 1, fog); err != nil {
		return &plotFogTextureCall{root: source.Root(), cause: err}
	}
	return nil
}

type plotFogTextureCall struct {
	root  int
	cause error
}

func (c *plotFogTextureCall) Error() string {
	return fmt.Sprintf("Plot Fog traversal at CURRENT object %d is incomplete: %v", c.root, c.cause)
}

func (c *plotFogTextureCall) Unwrap() error { return c.cause }

func (c *plotFogTextureCall) FinishCaller() error {
	return fmt.Errorf("Plot Fog traversal retains its caller without a qualified completion cursor: %w", c.cause)
}

func (c *plotFogTextureCall) FinishCleanup() error { return c.FinishCaller() }
