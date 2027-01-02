//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) currentAttachServices(p gamecore.Provider) *nap.CurrentAttachServices {
	var selected attachablePath
	return &nap.CurrentAttachServices{
		Resolve: func(name string) (nap.CurrentAttachInfo, error) {
			var err error
			selected, err = h.readAttachablePath(p, name)
			return nap.CurrentAttachInfo{ID: selected.ID, Path: selected.Path, Valid: selected.Valid}, err
		},
		Acquire: func(tree *nap.CurrentTree, path string) (*nap.CurrentImport, nap.AssetRef, error) {
			if !selected.Valid || selected.Path != path {
				return nil, nap.AssetRef{}, errors.New("ATTACH changed its reached info/path")
			}
			return h.graphicsAssets.AcquireAttachment(tree, path)
		},
		Scale:           func(id int) (float32, bool, error) { return h.readAttachableScale(p, id) },
		EffectsDisabled: func() (bool, error) { return ClientOption(p, true, 6) },
	}
}
