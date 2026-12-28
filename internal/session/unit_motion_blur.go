//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type unitMotionBlur struct {
	sub                             *unitSubRuntime
	geometry                        nap.CurrentAVSlot
	duration, remaining, pathLength float32
	presence, drawTemp, timeTemp    nap.CurrentAVSlot
	construction                    *unitMotionBlurConstruction
}

type unitMotionBlurConstruction struct {
	geometry   int
	properties [5]nap.CurrentPropertyReference
	source     nap.CurrentSourceTextureReference
}

func (m *unitMotionBlur) build(call unitSubCall, width float32) error {
	sub := m.sub
	var err error
	m.duration, err = sub.motionBlurQueueDuration()
	if err != nil {
		return err
	}
	m.remaining = m.duration
	points, length, err := sub.motionBlurPath(call)
	if err != nil || len(points) < 2 {
		return err
	}
	m.pathLength = length
	raw, err := buildUnitMotionBlurGeometry(points, width)
	if err != nil {
		return err
	}
	tree := sub.owner.tree
	prefix := &unitMotionBlurConstruction{geometry: -1}
	m.construction = prefix
	prefix.geometry, err = tree.NewGeometry(nap.RestShape{Coordinates: nap.ShapeModelLocal, Data: raw})
	if err != nil {
		return err
	}
	data, err := tree.GeometryData(prefix.geometry)
	if err != nil {
		return err
	}
	if err = data.MaskConsistency(0x0fff, 0x8000); err != nil {
		return err
	}

	for i, kind := range []string{"NiTexturingProperty", "NiStencilProperty", "NiVertexColorProperty", "NiAlphaProperty", "NiZBufferProperty"} {
		prefix.properties[i], err = nap.ProcessEffects().NewCurrentProperty(kind)
		if err != nil {
			return err
		}
	}
	texturing, err := prefix.properties[0].Texturing()
	if err != nil {
		return err
	}
	if call.queries.host.graphicsAssets == nil {
		return errors.New("Unit motion-blur lacks its actual asset factory")
	}

	var maskPath string
	maskRequested := false
	m.traceSourceTexture("source_begin", false, "", false, nil)
	prefix.source, err = call.queries.host.graphicsAssets.AcquireMotionBlurSourceTexture(tree, sub.root, func() (string, error) {
		maskRequested = true
		path, resolveErr := MiscPath(call.queries.provider, "ART_MOTION_BLUR_ALPHA_TEXTURE")
		maskPath = path
		return path, resolveErr
	})
	m.traceSourceTexture("source_result", maskRequested, maskPath, !prefix.source.IsNull(), err)
	if err != nil {
		return err
	}
	base, err := texturing.EnsureCurrentBaseMap()
	if err != nil {
		return err
	}
	if err = base.SetCurrentSourceTexture(prefix.source); err != nil {
		return err
	}
	if err = prefix.properties[1].MaskFlags(0xffff, 0x6000); err != nil {
		return err
	}
	if err = prefix.properties[2].MaskFlags(0xffc8, 8); err != nil {
		return err
	}
	alpha, err := prefix.properties[3].Alpha()
	if err != nil {
		return err
	}
	alpha.Threshold = 0
	if err = prefix.properties[3].MaskFlags(0xf3ff, 0x1201); err != nil {
		return err
	}
	if err = prefix.properties[4].MaskFlags(0xfffc, 0); err != nil {
		return err
	}
	for _, i := range []int{0, 2, 3, 1, 4} {
		if err = tree.AttachPropertyReference(prefix.geometry, prefix.properties[i]); err != nil {
			return err
		}
	}
	if err = tree.PrepareUnitProperties(prefix.geometry); err != nil {
		return err
	}
	if err = tree.Update(prefix.geometry, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true}); err != nil {
		return err
	}
	local, err := tree.Local(prefix.geometry)
	if err != nil {
		return err
	}
	local.Translation = [3]float32{}
	if err = tree.SetLocal(prefix.geometry, local); err != nil {
		return err
	}
	if err = data.InitializeVertexColorsZero(); err != nil {
		return err
	}
	ref, err := tree.AVReference(prefix.geometry)
	if err != nil {
		return err
	}

	if err = m.geometry.Set(ref); err != nil {
		return err
	}
	m.construction = nil
	return nil
}

func (m *unitMotionBlur) present() (bool, error) {
	if m == nil || !m.presence.Borrow().IsNull() {
		return false, errors.New("Unit motion-blur presence has an unfinished caller slot")
	}
	if err := m.presence.Set(m.geometry.Borrow()); err != nil {
		return false, err
	}
	present := !m.presence.Borrow().IsNull()
	if err := m.presence.Clear(); err != nil {
		return false, err
	}
	return present, nil
}

func (m *unitMotionBlur) tick(delta float32) (bool, error) {
	if m == nil || m.sub == nil || m.construction != nil || !m.timeTemp.Borrow().IsNull() {
		return false, errors.New("Unit motion-blur TIME reached an incomplete owner/caller")
	}
	m.remaining = unitSubSub(m.remaining, delta)
	if err := m.timeTemp.Set(m.geometry.Borrow()); err != nil {
		return false, err
	}
	tree, object, err := m.timeTemp.Borrow().Resolve()
	if err != nil {
		return false, err
	}
	data, err := tree.GeometryData(object)
	if err != nil {
		return false, err
	}
	if err = data.WriteVertexColors(func(colors []nap.NIFVec4) error {
		return writeUnitMotionBlurColors(m.duration, m.remaining, colors)
	}); err != nil {
		return false, err
	}
	if err = m.timeTemp.Clear(); err != nil {
		return false, err
	}
	return unitMotionBlurAlive(m.duration, m.remaining), nil
}

func (m *unitMotionBlur) draw(call unitSubCall, sub *unitSubRuntime, publish func(presentation.UnitCurrentMember, int32) error) error {
	if m == nil || m.sub != sub || m.construction != nil || publish == nil {
		return errors.New("Unit motion-blur Draw lacks its physical owner/publication")
	}
	present, err := m.present()
	if err != nil || !present {
		return err
	}

	current := sub.drawSpecialB8
	if current == nil || current.sub != sub || !current.drawTemp.Borrow().IsNull() {
		return errors.New("Unit motion-blur Draw lost its fresh B8/caller")
	}
	if err = current.drawTemp.Set(current.geometry.Borrow()); err != nil {
		return err
	}
	priority, err := sub.SpatialRenderPriority(call.queries.provider)
	if err != nil {
		return err
	}
	tree, object, err := current.drawTemp.Borrow().Resolve()
	if err != nil {
		return err
	}
	class := sub.SpatialRenderClass()
	key := entitySpatialDrawKey(class, priority)

	if call.drawCamera == nil {
		return errors.New("Unit motion-blur Draw lost its reached retained camera")
	}
	packet, err := presentation.CapturePreparedUnitGeneratedTexturedRenderPacket(tree, object, object, *call.drawCamera)
	if err != nil {
		return err
	}
	view := presentation.UnitCurrentView{
		Generated: &presentation.UnitCurrentGeneratedView{Root: object, Object: object, Packet: packet},
		Source:    sub.file,
	}
	sub.drawViews = append(sub.drawViews, view)
	member := sub.captureMemberFrom(len(sub.drawViews) - 1)
	member.RenderClass = int(class)
	if err = publish(member, key); err != nil {
		return err
	}
	return current.drawTemp.Clear()
}

func (m *unitMotionBlur) retire() error {
	if m == nil {
		return nil
	}
	if m.construction != nil || !m.presence.Borrow().IsNull() || !m.drawTemp.Borrow().IsNull() || !m.timeTemp.Borrow().IsNull() {
		return &nap.UnsupportedCurrent{Operation: "Unit motion-blur has unfinished actual caller slots; exception unwind is not qualified"}
	}
	return m.geometry.Clear()
}

func (sub *unitSubRuntime) retireMotionBlur() error {
	if sub.drawSpecialB8 == nil {
		return nil
	}
	if sub.drawSpecialB8.sub != sub {
		return errors.New("Unit motion-blur retirement reached a foreign Sub owner")
	}
	if err := sub.drawSpecialB8.retire(); err != nil {
		return err
	}
	sub.drawSpecialB8 = nil
	return nil
}
