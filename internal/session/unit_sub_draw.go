//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/binary"
	"errors"
	"math"

	"bonasusx5/internal/nap"

	"bonasusx5/internal/presentation"
)

type unitSubSpecialDrawOwner interface {
	draw(unitSubCall, *unitSubRuntime, func(presentation.UnitCurrentMember, int32) error) error
}

type currentUnitSubDraw struct {
	sub     *unitSubRuntime
	call    unitSubCall
	publish func(presentation.UnitCurrentMember, int32) error
}

func (c currentUnitSubDraw) visible() (bool, error) { return c.sub.SpatialVisible() }
func (c currentUnitSubDraw) flags() uint32          { return c.sub.fields.Flags }
func (c currentUnitSubDraw) rootPresent() bool      { return c.sub.root >= 0 }
func (c currentUnitSubDraw) beforeDraw() error {
	value, err := c.call.queries.primaryColor()
	if err != nil {
		return err
	}
	return c.sub.publishPrimaryColor(value, c.call.queries.host.graphicsAssets.UpdateShaderGlobal)
}

func (sub *unitSubRuntime) publishPrimaryColor(value nap.UnitPrimaryColor, write func(string, uint32, []byte) (bool, error)) error {
	rgba, observed := value.RGBA()
	if sub == nil || !observed || write == nil {
		return errors.New("Unit primary publication requires its observed value and current writer")
	}
	var rgb [12]byte
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(rgb[i*4:], math.Float32bits(rgba[i]))
	}
	if _, err := write("f3TeamColor", 12, rgb[:]); err != nil {
		return err
	}
	packed, _ := value.PackedARGB()
	var argb [4]byte
	binary.LittleEndian.PutUint32(argb[:], packed)
	if _, err := write("dwTeamColor", 4, argb[:]); err != nil {
		return err
	}
	sub.primaryColor = value
	return nil
}
func (c currentUnitSubDraw) priority() (int32, error) {
	return c.sub.SpatialRenderPriority(c.call.queries.provider)
}
func (c currentUnitSubDraw) class() int32            { return c.sub.SpatialRenderClass() }
func (c currentUnitSubDraw) setClass(value int32)    { c.sub.SetSpatialRenderClass(value) }
func (c currentUnitSubDraw) root() int               { return c.sub.root }
func (c currentUnitSubDraw) drawFlag() (bool, error) { return true, nil }
func (c currentUnitSubDraw) debugEnabled() bool      { return c.call.queries.host.render.mask&0x10 != 0 }
func (c currentUnitSubDraw) debug() error            { return nil }
func (c currentUnitSubDraw) shadowPresent() bool     { return c.sub.shadow >= 0 }
func (c currentUnitSubDraw) shadowRoot() int         { return c.sub.shadow }
func (c currentUnitSubDraw) shadowCull() float32     { return c.sub.cullValue }
func (c currentUnitSubDraw) emit(root int, class, key int32, flag bool) error {
	return c.emitRole(root, false, class, key, flag)
}
func (c currentUnitSubDraw) emitShadow(root int, class, key int32, flag bool) error {
	return c.emitRole(root, true, class, key, flag)
}
func (c currentUnitSubDraw) emitRole(root int, shadow bool, class, key int32, flag bool) error {
	if root < 0 {
		return errors.New("unit: draw root is null after render key lookup")
	}
	if !flag {
		return errors.New("ordinary Unit draw lost its literal vA0/source shadow flag")
	}
	if c.publish == nil {
		return errors.New("Unit draw lacks its reached publication receiver")
	}
	sub := c.sub
	first := len(sub.drawViews)
	err := sub.prepareDrawRole(root, shadow, c.call)

	if len(sub.drawViews) > first {
		member := sub.captureMemberFrom(first)
		member.RenderClass = int(class)
		if !shadow && sub.art.domain == 2 && !sub.art.mech && !sub.art.actAsAir && sub.path > 1 && len(sub.owner.subs) == 1 {

			q := c.call.queries
			registry := &q.host.entities
			if registry.fortifyPath == nil {
				event, e := q.missionEvent(5)
				if e != nil {
					return errors.Join(err, e)
				}
				path := int32(-1)
				if event >= 0 {
					path, e = q.eventPath(event)
					if e != nil {
						return errors.Join(err, e)
					}
				}
				registry.fortifyPath = &path
			}
			member.RestingOnLand = sub.path == *registry.fortifyPath
		}
		if emitErr := c.publish(member, key); emitErr != nil {
			return errors.Join(err, emitErr)
		}
	}
	return err
}
func (c currentUnitSubDraw) special(slot uint32) error {
	var owner unitSubSpecialDrawOwner
	switch slot {
	case 0xb8:
		if c.sub.drawSpecialB8 == nil {
			return nil
		}
		owner = c.sub.drawSpecialB8
	case 0xbc:
		if c.sub.drawSpecialBC == nil {
			return nil
		}
		owner = c.sub.drawSpecialBC
	default:
		return errors.New("unknown Unit special draw slot")
	}
	if owner == nil {
		return nil
	}
	return owner.draw(c.call, c.sub, c.publish)
}

func (sub *unitSubRuntime) drawCurrent(call unitSubCall, publish func(presentation.UnitCurrentMember, int32) error) error {
	if err := call.queries.check(); err != nil {
		return err
	}
	sub.drawViews = nil
	return drawUnitSubModel[int](currentUnitSubDraw{sub: sub, call: call, publish: publish})
}
