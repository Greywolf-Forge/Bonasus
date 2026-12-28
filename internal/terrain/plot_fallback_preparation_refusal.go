// SPDX-License-Identifier: MIT
package terrain

import "bonasusx5/internal/nap"

type plotFallbackPreparationRefusal struct {
	cause   error
	builder *PlotCurrentBuilder
	row     *PlotAsset
}

func (e *plotFallbackPreparationRefusal) Error() string { return e.cause.Error() }
func (e *plotFallbackPreparationRefusal) Unwrap() error { return e.cause }

func (s *PlotCurrentBuilder) FallbackPreparationIsolation(row *PlotAsset, err error) (nap.CurrentAssetPreparationRefusalInfo, bool) {
	e, ok := err.(*plotFallbackPreparationRefusal)
	if !ok || e == nil || s == nil || e.builder != s || e.row != row || row == nil ||
		s.finished || s.retiring || s.resetting || s.pending != nil {
		return nap.CurrentAssetPreparationRefusalInfo{}, false
	}
	return nap.CurrentAssetPreparationIsolation(e.cause)
}
