//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "world_flag_appearance.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type worldFlagAppearanceQueries struct {
	provider gamecore.Provider
	host     *services
	flag     *worldFlagRecord
	player   int32
}

func (q worldFlagAppearanceQueries) check() error {
	if err := Check(q.provider); err != nil {
		return err
	}
	if q.host == nil || activeClient.Load().host != q.host || !q.host.render.live || q.flag == nil || q.flag.host != q.host || q.flag.state.Appearance.Player != q.player {
		return errors.New("flag: SDK player context was lost")
	}
	return q.flag.check()
}
func (q worldFlagAppearanceQueries) scalar(field C.int, palette int32) (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	out, err := flagScalar(q.provider, q.player, field, palette)
	if err != nil {
		return 0, err
	}
	return out, q.check()
}
func flagScalar(p gamecore.Provider, player int32, field C.int, palette int32) (int32, error) {
	var out C.int32_t
	var failure C.x5_failure
	if C.x5_flag_appearance_scalar(p.Handle, p.Base, C.int32_t(player), field, C.int32_t(palette), &out, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(out), nil
}
func (q worldFlagAppearanceQueries) PlayerColor() (int32, error) {
	value, err := q.scalar(C.X5_FLAG_APPEARANCE_PALETTE, 0)
	if err == nil {
		q.flag.state.Appearance.PlayerColor = value
	}
	return value, err
}
func (q worldFlagAppearanceQueries) WhiteFlag() (bool, error) {
	value, err := q.scalar(C.X5_FLAG_APPEARANCE_WHITE, 0)
	if err == nil {
		q.flag.state.Appearance.White = value != 0
	}
	return value != 0, err
}
func (q worldFlagAppearanceQueries) WhiteColor() (int32, error) {
	value, err := q.scalar(C.X5_FLAG_APPEARANCE_WHITE_COLOR, 0)
	if err == nil {
		q.flag.state.Appearance.PrimaryColor = value
	}
	return value, err
}
func (q worldFlagAppearanceQueries) PrimaryColor(palette int32) (int32, error) {
	value, err := q.scalar(C.X5_FLAG_APPEARANCE_PRIMARY, palette)
	if err == nil {
		q.flag.state.Appearance.PrimaryColor = value
	}
	return value, err
}
func (q worldFlagAppearanceQueries) SecondaryColor(palette int32) (int32, error) {
	value, err := q.scalar(C.X5_FLAG_APPEARANCE_SECONDARY, palette)
	if err == nil {
		q.flag.state.Appearance.SecondaryColor = value
	}
	return value, err
}
func (q worldFlagAppearanceQueries) ColorLane(colorType int32, lane int) (float32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	out, err := flagColorLane(q.provider, colorType, lane)
	if err != nil {
		return 0, err
	}
	return out, q.check()
}
func flagColorLane(p gamecore.Provider, colorType int32, lane int) (float32, error) {
	var out C.float
	var failure C.x5_failure
	if C.x5_flag_appearance_color_lane(p.Handle, p.Base, C.int32_t(colorType), C.int(lane), &out, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(out), nil
}

type flagStackSource struct {
	provider gamecore.Provider
	host     *services
}

func (s flagStackSource) StackFont() (*gfc.FFont, error) {
	return s.host.borrowGameFont(s.provider)
}

func (s flagStackSource) StackFloat(name string) (float32, error) {
	return detailFloat(s.provider, name)
}

func (s flagStackSource) StackColors(player int32) (colors [2][4]float32, err error) {
	p := s.provider
	if err = Check(p); err != nil {
		return colors, err
	}
	palette, err := flagScalar(p, player, C.X5_FLAG_APPEARANCE_PALETTE, 0)
	if err != nil {
		return colors, err
	}
	for i, field := range [...]C.int{C.X5_FLAG_APPEARANCE_PRIMARY, C.X5_FLAG_APPEARANCE_SECONDARY} {
		id, err := flagScalar(p, player, field, palette)
		if err != nil {
			return colors, err
		}
		for lane := range colors[i] {
			if colors[i][lane], err = flagColorLane(p, id, lane); err != nil {
				return colors, err
			}
		}
	}
	return colors, Check(p)
}
func (q worldFlagAppearanceQueries) Decal() (string, error) {
	if err := q.check(); err != nil {
		return "", err
	}
	var out C.x5_flag_palette
	var failure C.x5_failure
	if C.x5_flag_appearance_decal(q.provider.Handle, q.provider.Base, C.int32_t(q.player), &out, &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_flag_release(out.storage)
	if err := q.check(); err != nil {
		return "", err
	}
	value, err := wideText(out.decal, out.length)
	if err == nil {
		q.flag.state.Appearance.Decal = value
	}
	return value, err
}
func (h *services) applyCurrentFlagAppearance(p gamecore.Provider, f *worldFlagRecord) error {
	q := worldFlagAppearanceQueries{provider: p, host: h, flag: f, player: f.state.Appearance.Player}
	if err := q.check(); err != nil {
		return err
	}
	return f.current.ApplyAppearance(q)
}
