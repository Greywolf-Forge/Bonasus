//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/session"
)

func startSeeds(c *assets.Catalog) (mapSeed, syncSeed uint32) {
	prefs := c.StartPreferences()
	syncSeed = prefs.SyncSeed
	if syncSeed == 0 {
		syncSeed = session.GameMilliseconds()
	}
	mapSeed = prefs.MapSeed
	if mapSeed == 0 {
		mapSeed = session.GameMilliseconds()
	}
	return
}
