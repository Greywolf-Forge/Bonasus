// SPDX-License-Identifier: MIT
package nap

type currentGlobeTextureUpdate struct{ x, y int32 }

func (g *CurrentGlobe) QueuePlotTextureUpdate(x, y int32) error {
	if err := g.Ready(); err != nil {
		return err
	}
	g.textureUpdates = append(g.textureUpdates, &currentGlobeTextureUpdate{x: x, y: y})
	return nil
}
