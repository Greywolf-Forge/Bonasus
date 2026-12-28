//go:build libgodot && linux && amd64 && cgo

package window

func (l *Land) retainRivers(previous *Land) error {
	if err := l.rebindOverlayFog(&l.units.rivers); err != nil {
		return err
	}
	report := *previous.report.Rivers
	report.WrappedDraws = l.units.rivers.draws
	l.report.Rivers = &report
	l.report.DrawCalls += report.Passes + report.WrappedDraws
	l.riverBodies = previous.riverBodies
	l.riverField = previous.riverField
	l.spatial.bodies = append(l.spatial.bodies, l.riverBodies...)
	l.riverClocks, previous.riverClocks = previous.riverClocks, nil
	return nil
}

func (l *Land) retainRoutes(previous *Land) error {
	if err := l.rebindOverlayFog(&l.units.routes); err != nil {
		return err
	}
	report := *previous.report.Routes
	report.WrappedDraws = l.units.routes.draws
	report.Instances = l.source.Routes()
	l.report.Routes = &report
	l.report.DrawCalls += report.Batches + report.WrappedDraws
	l.routeBodies = previous.routeBodies
	l.spatial.bodies = append(l.spatial.bodies, l.routeBodies...)
	l.routeClocks, previous.routeClocks = previous.routeClocks, nil
	return nil
}

func (l *Land) rebindOverlayFog(overlay *spatialOverlay) error {
	fog, err := l.prepareMapFog(l.source)
	if err != nil {
		return err
	}
	for i := range overlay.parts {
		if overlay.parts[i].mapFogBound {
			if err := l.bindSpatialMapFog(&overlay.parts[i], fog, fog.frame); err != nil {
				return err
			}
		}
	}
	return nil
}
