// SPDX-License-Identifier: MIT
package nap

import "math"

type currentUVController struct {
	cursors           [4]uint32
	textureSet        uint16
	data              *currentUVData
	dataPendingRetain bool
	pending           bool
}

func (s *currentSourceStream) loadUVController(r *kfReader, c *currentTimeController) (*KFController, *KFControlFields, error) {
	if c == nil || c.uv == nil || c.life.kind != "NiUVController" || c.life.terminal || c.life.snapshot {
		return nil, nil, unsupportedCurrent("SOURCE UV Load lacks its physical factory receiver")
	}
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, nil, err
	}
	*c.state = newInlineState(c.clock)
	selector := r.half()
	if r.err != nil {
		return wire, nil, r.err
	}
	c.uv.textureSet = selector
	fields := &KFControlFields{TextureSet: selector}
	id := r.refRole("uv-data")
	if r.err != nil {
		return wire, fields, r.err
	}
	c.clock.Data, wire.Data = id, id
	return wire, fields, nil
}

func (u *currentUVController) setData(value *currentUVData) error {
	if u.dataPendingRetain {
		return unsupportedCurrent("CURRENT UV Data assignment retains an unfinished store/retain prefix")
	}
	if u.data == value {
		return nil
	}
	if err := u.data.release(); err != nil {
		return err
	}
	u.data = value
	if value != nil {
		u.dataPendingRetain = true
		if err := value.retain(); err != nil {
			return err
		}
		u.dataPendingRetain = false
	}
	return nil
}

func (s *currentSourceStream) linkUVController(c *currentTimeController) error {
	if c.uv == nil {
		return unsupportedCurrent("SOURCE UV Link lacks its actual derived receiver")
	}
	var data *currentUVData
	if c.clock.Data >= 0 {
		data = s.records[c.clock.Data].uvData
		if data == nil {
			return unsupportedCurrent("SOURCE UV Link requires its physical NiUVData receiver")
		}
	}
	return c.uv.setData(data)
}

func (c *currentTimeController) copyNativeUV(source *currentTimeController) error {
	if c.uv == nil || source.uv == nil {
		return unsupportedCurrent("native UV Copy lacks its physical typed suffix")
	}
	for _, index := range [...]int{0, 2, 1, 3} {
		c.uv.cursors[index] = source.uv.cursors[index]
	}
	c.uv.textureSet = source.uv.textureSet
	if source.uv.data != nil {
		if source.uv.dataPendingRetain {
			return unsupportedCurrent("native UV Copy reached an unretained Data member")
		}
		if err := source.uv.data.live(); err != nil {
			return err
		}
		if err := c.uv.setData(source.uv.data); err != nil {
			return err
		}

		c.uv.cursors = [4]uint32{}
		if err := c.findUVTimeRange(); err != nil {
			return err
		}
	}

	return nil
}

func (c *currentTimeController) findUVTimeRange() error {
	c.clock.Start, c.clock.Stop = math.MaxFloat32, -math.MaxFloat32
	if c.uv.data == nil {
		return nil
	}
	if err := c.uv.data.live(); err != nil {
		return err
	}
	for index := range c.uv.data.groups {
		group := &c.uv.data.groups[index]
		if group.buffer == nil {
			continue
		}
		if group.freed == nil || *group.freed || len(group.buffer.Keys) == 0 {
			return unsupportedCurrent("native UV TimeRange reached unavailable first key in group %d", index)
		}
		first := group.buffer.Keys[0].Time

		if !finite32(first) {
			return unsupportedCurrent("native UV TimeRange reached unsupported first key time in group %d", index)
		}
		if first < c.clock.Start {
			c.clock.Start = first
		}
		if group.count == 0 || uint64(group.count) > uint64(len(group.buffer.Keys)) {
			return unsupportedCurrent("native UV TimeRange reached unavailable last key in group %d", index)
		}
		if group.count > 1 {
			stride, err := currentKeyDataStride("NiFloatData", group.mode)
			if err != nil {
				return err
			}
			if group.stride != stride {
				return unsupportedCurrent("native UV TimeRange requires its reached physical key stride")
			}
		}
		last := group.buffer.Keys[group.count-1].Time
		if !finite32(last) {
			return unsupportedCurrent("native UV TimeRange reached unsupported last key time in group %d", index)
		}
		if last > c.clock.Stop {
			c.clock.Stop = last
		}
	}
	return nil
}

func (i *CurrentImport) admitsUV(c *currentTimeController, object int) error {
	if c == nil || !c.life.snapshot {
		return nil
	}
	return i.tree.requirePlotExecutionUpdateAV(object)
}

func (i *CurrentImport) samplePhysicalUV(id int32, object int, at float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiUVController" {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}
	if err := i.admitsUV(ref.controller, object); err != nil {
		return true, err
	}
	return true, ref.controller.updatePhysicalUV(at, i.tree.clock)
}

func (c *currentTimeController) updatePhysicalUV(at float32, cache *InlineTimeCache) error {
	if c == nil || c.life.kind != "NiUVController" || c.life.terminal ||
		!c.loaded || !c.linked || c.state == nil || c.uv == nil {
		return unsupportedCurrent("physical UV Update requires its live loaded/linked controller")
	}
	_, changed, err := c.state.checkTime(c.clock, at, cache)
	if err != nil {
		return err
	}
	if changed {
		c.uv.pending = true
	}
	return nil
}

func (i *CurrentImport) deferPhysicalUV(id int32, object int) error {
	if i == nil || !i.physicalSource {
		return unsupportedCurrent("deferred UV requires its physical SOURCE controller owner")
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return err
	}
	if err := i.admitsUV(ref.controller, object); err != nil {
		return err
	}
	return ref.controller.deferredPhysicalUV()
}

func (c *currentTimeController) uvGeometry() (*CurrentGeometryData, error) {
	if c.life.snapshot {
		n := c.target
		if n == nil || !n.effectSnapshot || n.geometry != nil || n.shape == nil ||
			n.shape.currentData == nil || !n.shape.currentData.snapshot {
			return nil, unsupportedCurrent("deferred UV copy lacks its copied Geometry Data")
		}
		return n.shape.currentData, nil
	}
	if _, err := currentAVLifetimeOf(c.target); err != nil {
		return nil, err
	}
	if c.target.effectLifetime.terminal || c.target.geometry == nil || c.target.geometry.data == nil {
		return nil, unsupportedCurrent("deferred UV reached a Target without live physical Geometry Data")
	}
	return c.target.geometry.data, nil
}

func (c *currentTimeController) deferredPhysicalUV() error {
	if c == nil || c.life.kind != "NiUVController" || c.life.terminal ||
		!c.loaded || !c.linked || c.state == nil || c.uv == nil {
		return unsupportedCurrent("deferred UV requires its live loaded/linked controller")
	}
	u := c.uv
	if !u.pending {
		return nil
	}
	geometry, err := c.uvGeometry()
	if err != nil {
		return err
	}
	available, err := geometry.uvSetAvailable(u.textureSet)
	if err != nil || !available {
		return err
	}
	next := [4]float32{0, 0, 1, 1}
	for group, cursorSlot := range [...]int{0, 2, 1, 3} {

		data := u.data
		if data == nil {
			continue
		}
		if u.dataPendingRetain {
			return unsupportedCurrent("deferred UV reached its unfinished Data retain")
		}
		if data.life.snapshot != c.life.snapshot || data.life.kind != "NiUVData" || data.life.terminal {
			return unsupportedCurrent("deferred UV requires the NiUVData of its own controller")
		}
		if data.pending != nil {
			return unsupportedCurrent("deferred UV cannot resume an unfinished UVData Load")
		}
		keys := &data.groups[group]
		if keys.buffer == nil {
			continue
		}
		if keys.freed == nil || *keys.freed || uint64(keys.count) > uint64(len(keys.buffer.Keys)) {
			return unsupportedCurrent("deferred UV reached an unavailable key extent in group %d", group)
		}

		track := *keys.buffer
		track.Mode, track.Keys = keys.mode, track.Keys[:keys.count]
		source := currentFloatSource{keys: &track, derived: keys.floatTCB}
		cursor := int(u.cursors[cursorSlot])
		value, sampleErr := source.sampleKeys(c.state.scaled, &cursor)
		u.cursors[cursorSlot] = uint32(cursor)
		if sampleErr != nil {
			return sampleErr
		}
		next[group] = value
	}
	data := u.data
	if data == nil {
		return unsupportedCurrent("deferred UV reached NULL Data at its shared cache read")
	}
	if err := applyCurrentUVTransform(geometry, u.textureSet, data.cache, next); err != nil {
		return err
	}
	data.cache = next
	geometry.orConsistency(8)
	u.pending = false
	return nil
}
