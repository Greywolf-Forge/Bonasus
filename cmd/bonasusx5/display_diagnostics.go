//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"os"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/portable"
	"bonasusx5/internal/window"
)

func recordDisplay(actual window.RendererIdentity, mod string, p gamecore.Provider) {
	profile, release, err := p.ActiveBuild(os.Getenv("X5_GAMECORE_HOME"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "GameCore release could not be confirmed for diagnostics")
	}
	data := portable.DisplayRecord{Version: currentBuild().version, Method: actual.Method, Driver: actual.Driver,
		Adapter: actual.Adapter, Mod: mod, Profile: profile, Release: release}
	if err := data.Write(os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "Cannot record display diagnostics:", err)
	}
}
