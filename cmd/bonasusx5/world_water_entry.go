//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"io"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/session"
)

type waterPresentation interface {
	ObserveWaterCapabilities() (fxcontract.WaterCapabilities, error)
	SetWaterImageSource(*assets.Catalog) error
}

func (c *worldWaterCatalog) offer(display waterPresentation, civ, root string, log io.Writer) session.WorldWaterOption {
	source, err := colonizationRoot(civ, root)
	if err == nil && source != "" {
		var opt session.WorldWaterOption
		opt, err = c.enter(profileWaterFlags(source), display)
		if err == nil {
			return opt
		}
	}
	if err != nil {
		fmt.Fprintf(log, "Colonization water option unavailable: %v\n", err)
	}
	return session.WorldWaterOption{}
}

type worldWaterCatalog struct {
	source    *assets.Catalog
	directory string
	display   waterPresentation
}

func (c *worldWaterCatalog) enter(opt waterFlags, display waterPresentation) (session.WorldWaterOption, error) {
	var zero session.WorldWaterOption
	if opt.directory == "" {
		return zero, nil
	}
	if c.source != nil && (c.display != display || c.directory != opt.directory) {
		return zero, errors.New("cannot replace the water image source of a live application")
	}
	if display == nil {
		return zero, errors.New("missing water presentation owner")
	}
	device, err := display.ObserveWaterCapabilities()
	if err != nil {
		return zero, fmt.Errorf("observe WORLD water capabilities: %w", err)
	}
	if c.source == nil {
		option, err := opt.mount()
		if err != nil {
			return zero, err
		}
		if err = display.SetWaterImageSource(option.Assets); err != nil {
			return zero, errors.Join(fmt.Errorf("attach WORLD water images: %w", err), option.Assets.Close())
		}
		c.source, c.directory, c.display = option.Assets, opt.directory, display
	}
	return opt.option(c.source, device), nil
}

func (c *worldWaterCatalog) close() error {
	if c.source == nil {
		return nil
	}
	if err := c.display.SetWaterImageSource(nil); err != nil {
		return fmt.Errorf("detach WORLD water images: %w", err)
	}
	source := c.source
	*c = worldWaterCatalog{}
	return source.Close()
}
