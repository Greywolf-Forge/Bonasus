//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"flag"

	"bonasusx5/internal/window"
)

func borrowPlayRenderer(flags *flag.FlagSet, requested window.RendererBackend, actual window.RendererIdentity) (window.RendererBackend, error) {
	var name string
	switch actual.Backend {
	case window.RendererCompatibility:
		name = "opengl"
	case window.RendererForwardPlus:
		name = "vulkan"
	default:
		return 0, errors.New("active Window has no supported renderer identity")
	}
	explicit := flagSetExplicitly(flags, "renderer")
	if explicit && requested != actual.Backend {
		return 0, errors.New("WORLD transition cannot change the active Window renderer")
	}
	if !explicit {
		if err := flags.Set("renderer", name); err != nil {
			return 0, err
		}
	}
	return actual.Backend, nil
}
