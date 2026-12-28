//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include <stdlib.h>
#include "private_leader_queries.h"
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type privateLeaderQueries struct {
	provider gamecore.Provider
	host     *services
	leader   int32
}

func (h *services) privateLeaderQueries(p gamecore.Provider, leader int32) (*privateLeaderQueries, error) {
	q := &privateLeaderQueries{provider: p, host: h, leader: leader}
	return q, q.check()
}

func (q *privateLeaderQueries) check() error {
	if q == nil || q.host == nil {
		return errors.New("private leader queries require an actual SDK owner")
	}
	h, err := preMenuOwner(q.provider)
	if err != nil {
		return err
	}
	if h != q.host {
		return errors.New("private leader queries outlived their SDK owner")
	}
	return nil
}

func (q *privateLeaderQueries) decode(value *C.char) (string, bool, error) {
	if err := q.check(); err != nil {
		return "", false, err
	}
	if value == nil {
		return "", false, nil
	}
	s, err := q.host.codePage.Decode([]byte(C.GoString(value)))
	return s, true, err
}

func (q *privateLeaderQueries) stringField(field C.int) (string, bool, error) {
	if err := q.check(); err != nil {
		return "", false, err
	}
	var value *C.char
	var failure C.x5_failure
	if C.x5_private_leader_string(q.provider.Handle, q.provider.Base, C.int32_t(q.leader), field, &value, &failure) == 0 {
		return "", false, errors.New(C.GoString(&failure.text[0]))
	}
	return q.decode(value)
}

func (q *privateLeaderQueries) initialNIF() (string, bool, error) {
	field := C.int(C.X5_PRIVATE_LEADER_NIF)
	if q != nil && q.leader == -1 {
		field = C.X5_PRIVATE_LEADER_RANDOM_NIF
	}
	return q.stringField(field)
}

func (q *privateLeaderQueries) nif() (string, bool, error) {
	return q.stringField(C.X5_PRIVATE_LEADER_NIF)
}

func (q *privateLeaderQueries) kfm() (string, bool, error) {
	return q.stringField(C.X5_PRIVATE_LEADER_KFM)
}

func (q *privateLeaderQueries) noShaderNIF() (string, bool, error) {
	return q.stringField(C.X5_PRIVATE_LEADER_NO_SHADER_NIF)
}

func (q *privateLeaderQueries) backgroundKFM() (string, bool, error) {
	return q.stringField(C.X5_PRIVATE_LEADER_BACKGROUND_KFM)
}

func (q *privateLeaderQueries) miscString(tag string, field C.int) (string, bool, error) {
	if err := q.check(); err != nil {
		return "", false, err
	}
	name := C.CString(tag)
	defer C.free(unsafe.Pointer(name))
	var value *C.char
	var failure C.x5_failure
	if C.x5_private_leader_misc_string(q.provider.Handle, q.provider.Base, name, field, &value, &failure) == 0 {
		return "", false, errors.New(C.GoString(&failure.text[0]))
	}
	return q.decode(value)
}

func (q *privateLeaderQueries) replacementForegroundKFM() (string, bool, error) {

	return q.miscString("REPLACE_LEADER_FORGROUND", C.X5_PRIVATE_LEADER_MISC_KFM)
}

func (q *privateLeaderQueries) replacementForegroundNIF() (string, bool, error) {
	return q.miscString("REPLACE_LEADER_FORGROUND", C.X5_PRIVATE_LEADER_MISC_NIF)
}

func (q *privateLeaderQueries) replacementBackgroundKFM() (string, bool, error) {
	return q.miscString("REPLACE_LEADER_BACKGROUND", C.X5_PRIVATE_LEADER_MISC_KFM)
}

func (q *privateLeaderQueries) animationTypeCount() (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	var count C.int32_t
	var failure C.x5_failure
	if C.x5_private_leader_animation_count(q.provider.Handle, q.provider.Base, &count, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(count), q.check()
}

func (s *PrivateLeaderhead) playerValue(mood bool) (int32, error) {
	h, err := postMenuOwner(s.provider)
	if err != nil {
		return 0, err
	}
	if h != s.host {
		return 0, errors.New("stale leader player pair")
	}
	var value C.int32_t
	var leader, attitude *C.int32_t
	if mood {
		attitude = &value
	} else {
		leader = &value
	}
	var f C.x5_failure
	p := s.provider
	if C.x5_private_leader_player(p.Handle, p.Base, C.int32_t(s.player), C.int32_t(s.otherPlayer), leader, attitude, &f) == 0 {
		return 0, errors.Join(errors.New(C.GoString(&f.text[0])), Check(p))
	}
	return int32(value), Check(p)
}

func SpeakerPortrait(p gamecore.Provider, q DiplomacyRequest, action int32, revision uint64) (model, backdrop string, motion gfc.PortraitMotion, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return
	}
	s := PrivateLeaderhead{host: h, provider: p, assets: h.graphicsAssets, player: int32(q.Who), otherPlayer: int32(q.Active)}
	leader, err := s.playerValue(false)
	if err != nil {
		return
	}
	mood, err := s.playerValue(true)
	if err != nil {
		return
	}
	model, backdrop, rig, err := LeaderPortraitAssets(p, leader)
	if err == nil {
		motion = LeaderMotion(rig, action, mood, revision)
	}
	return
}

func LeaderMotion(rig gfc.PortraitRig, action, mood int32, revision uint64) gfc.PortraitMotion {
	return gfc.PortraitMotion{
		PortraitRig: rig, Action: leaderRequest(action, mood), Revision: revision,
		Idle:       uint16(privateLeaderActionID(-1, mood, false)),
		FamilyIdle: uint16(privateLeaderActionID(-1, mood, true)),
	}
}

func (q *privateLeaderQueries) background() (string, error) {
	path, _, err := q.replacementBackgroundKFM()
	if err == nil && path == "" {
		path, _, err = q.backgroundKFM()
	}
	return path, err
}

func LeaderPortraitAssets(p gamecore.Provider, leader int32) (model, backdrop string, rig gfc.PortraitRig, err error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return
	}
	info, err := h.privateLeaderQueries(p, leader)
	if err != nil {
		return
	}
	model, _, err = info.nif()
	if err != nil || strings.EqualFold(privateLeaderExtension(model), ".dds") {
		return
	}
	if backdrop, err = info.background(); err != nil {
		return
	}
	if rig.KFM, _, err = info.kfm(); err != nil {
		return
	}
	if rig.ForegroundKFM, _, err = info.replacementForegroundKFM(); err != nil || rig.ForegroundKFM == "" {
		return
	}
	rig.ForegroundNIF, _, err = info.replacementForegroundNIF()
	if err == nil && rig.ForegroundNIF == "" {
		err = errors.New("replacement leader KFM requires a foreground NIF")
	}
	return
}
