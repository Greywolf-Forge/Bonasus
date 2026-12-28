// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type WorldFlagAppearanceQueries interface {
	PlayerColor() (int32, error)
	WhiteFlag() (bool, error)
	WhiteColor() (int32, error)
	PrimaryColor(palette int32) (int32, error)
	SecondaryColor(palette int32) (int32, error)
	ColorLane(colorType int32, lane int) (float32, error)
	Decal() (string, error)
}

type worldFlagAppearanceFrame struct {
	primary, secondary, decal  nap.CurrentSourceTextureSlot
	primaryCall, secondaryCall *nap.CurrentUnitColorTextureCallFrame
	decalPrefix                nap.CurrentSourceTextureReference
	returned                   bool
	releasePhase               uint8
}

func (w *WorldFlagCurrentOwner) ApplyAppearance(q WorldFlagAppearanceQueries) (err error) {
	if err = w.require(); err != nil {
		return err
	}
	if w.appearance != nil {
		return errors.New("flag appearance: previous appearance update is unfinished")
	}
	w.phase = "flag appearance: player palette"
	defer func() { err = w.failed(err) }()
	if q == nil {
		return errors.New("WorldFlag appearance has no actual SDK query receiver")
	}
	frame := new(worldFlagAppearanceFrame)
	w.appearance = frame
	palette, err := q.PlayerColor()
	if err != nil {
		return err
	}
	w.phase = "flag appearance: read white flag setting"
	white, err := q.WhiteFlag()
	if err != nil {
		return err
	}
	var primary int32
	if white {
		w.phase = "flag appearance: look up COLOR_WHITE"
		primary, err = q.WhiteColor()
	} else {
		w.phase = fmt.Sprintf("flag appearance: palette %d primary color", palette)
		primary, err = q.PrimaryColor(palette)
	}
	if err != nil {
		return err
	}
	w.phase = fmt.Sprintf("flag appearance: primary color type %d", primary)
	frame.primaryCall, err = w.assets.AcquireUnitColorTextureWithLane(primary, func(lane int) (float32, error) {
		return q.ColorLane(primary, lane)
	}, &frame.primary)
	if err != nil {
		return err
	}
	w.phase = fmt.Sprintf("flag appearance: palette %d secondary color", palette)
	secondary, err := q.SecondaryColor(palette)
	if err != nil {
		return err
	}
	w.phase = fmt.Sprintf("flag appearance: secondary color type %d", secondary)
	frame.secondaryCall, err = w.assets.AcquireUnitColorTextureWithLane(secondary, func(lane int) (float32, error) {
		return q.ColorLane(secondary, lane)
	}, &frame.secondary)
	if err != nil {
		return err
	}
	w.phase = "flag appearance: read player decal"
	decal, err := q.Decal()
	if err != nil {
		return err
	}
	w.phase = fmt.Sprintf("flag appearance: load decal %q", decal)
	frame.decalPrefix, err = w.assets.AcquireFileSourceTexture(decal, nil, 0)
	if err != nil {
		return err
	}

	if err = frame.decal.Set(frame.decalPrefix); err != nil {
		return err
	}
	frame.decalPrefix = nap.CurrentSourceTextureReference{}
	w.phase = "flag appearance: apply primary, decal and secondary textures"
	root, err := w.Root()
	if err != nil {
		return err
	}
	if err = w.tree.ApplyFlagPlayerTextures(root, frame.primary.Borrow(), frame.decal.Borrow(), frame.secondary.Borrow()); err != nil {
		return err
	}
	frame.returned = true
	w.phase = "flag appearance: release local textures"
	return w.finishAppearanceRelease()
}

func (w *WorldFlagCurrentOwner) finishAppearanceRelease() error {
	frame := w.appearance
	if frame == nil {
		return nil
	}
	if !frame.returned {
		return errors.New("flag appearance: texture traversal is unfinished and retains the local textures")
	}

	slots := [3]*nap.CurrentSourceTextureSlot{&frame.decal, &frame.secondary, &frame.primary}
	for frame.releasePhase < uint8(len(slots)) {
		if err := slots[frame.releasePhase].Clear(); err != nil {
			return err
		}
		frame.releasePhase++
	}
	w.appearance = nil
	return nil
}
