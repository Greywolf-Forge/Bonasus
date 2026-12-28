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
			if h.graphicsAssets == nil {
				return nil, nap.AssetRef{}, errors.New("ATTACH lacks the canonical asset owner")
			}
			asset, err := h.graphicsAssets.Acquire(path, 0x24)
			if err != nil {
				return nil, nap.AssetRef{}, err
			}
			if asset == nil || asset.Origin == nil {
				return nil, nap.AssetRef{}, errors.New("ATTACH acquired no physical import")
			}
			origin, err := tree.AdoptCurrent(asset.Origin)
			if err != nil {

				return asset.Origin, asset.Reference, err
			}
			return origin, asset.Reference, nil
		},
		Scale:           func(id int) (float32, bool, error) { return h.readAttachableScale(p, id) },
		EffectsDisabled: func() (bool, error) { return ClientOption(p, true, 6) },
	}
}
