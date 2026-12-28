// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"

	"bonasusx5/internal/lsystem"
)

const (
	boundingSphere uint32 = iota
	boundingBox
	boundingCapsule
)

type currentCollisionVolume struct {
	kind                            uint32
	center, axis, origin, direction NIFVec3
	extent, radius                  float32
	axes                            [3]NIFVec3
	extents                         NIFVec3
	deleted, detached               bool
}

func newCurrentCollisionVolume(kind uint32, issuer *EffectIssuer) (*currentCollisionVolume, error) {
	if issuer == nil || issuer.next.Load() < 1 {
		return nil, unsupportedCurrent("bounding-volume constructor lacks its current process")
	}
	profile := issuer.ConstructionProfile()
	c := &currentCollisionVolume{kind: kind, center: profile.AVOrigin}
	switch kind {
	case boundingSphere:
		c.radius = 1
	case boundingBox:
		c.axes = [3]NIFVec3{profile.PlaneNormal, {Y: 1}, {Z: 1}}
		c.extents = NIFVec3{1, 1, 1}
	case boundingCapsule:
		c.axis, c.extent, c.radius = profile.PlaneNormal, 1, 1
		c.derive()
	default:
		return nil, unsupportedCurrent("SOURCE typed non-NULL bounding-volume tag %#x is not qualified", kind)
	}
	return c, nil
}

func (c *currentCollisionVolume) live() error {
	if c == nil || c.deleted {
		return unsupportedCurrent("collision volume requires its reached live value")
	}
	return nil
}

func (c *currentCollisionVolume) derive() {
	q := currentX87Sub(float64(c.extent), float64(c.radius))
	x := currentX87Mul(q, float64(c.axis.X))
	y := float32(currentX87Mul(q, float64(c.axis.Y)))
	z := float32(currentX87Mul(q, float64(c.axis.Z)))
	c.origin = NIFVec3{
		float32(currentX87Sub(float64(c.center.X), x)),
		float32(currentX87Sub(float64(c.center.Y), float64(y))),
		float32(currentX87Sub(float64(c.center.Z), float64(z))),
	}
	c.direction = NIFVec3{
		float32(currentX87Add(x, x)),
		float32(currentX87Add(float64(y), float64(y))),
		float32(currentX87Add(float64(z), float64(z))),
	}
}

func (c *currentCollisionVolume) cloneModel() (*currentCollisionVolume, error) {
	if err := c.live(); err != nil {
		return nil, err
	}
	if c.detached {
		return nil, unsupportedCurrent("native bounding-volume clone requires its physical Model")
	}
	out := &currentCollisionVolume{
		kind: c.kind, center: c.center, axis: c.axis, extent: c.extent, radius: c.radius,
		axes: c.axes, extents: c.extents,
	}
	if c.kind == boundingCapsule {
		out.derive()
	}
	return out, nil
}

func (c *currentCollisionVolume) transform(model *currentCollisionVolume, world lsystem.DefinitionTransform) error {
	if err := c.live(); err != nil {
		return err
	}
	if err := model.live(); err != nil {
		return err
	}
	if c.kind != model.kind {
		return unsupportedCurrent("collision World and Model have different bounding-volume classes")
	}
	rotated := currentTextureMatrixVector(world.Rotation, model.center)
	x := currentX87Mul(float64(world.Scale), float64(rotated.X))
	y := float32(currentX87Mul(float64(world.Scale), float64(rotated.Y)))
	z := float32(currentX87Mul(float64(world.Scale), float64(rotated.Z)))
	c.center = NIFVec3{
		float32(currentX87Add(x, float64(world.Translation[0]))),
		float32(currentX87Add(float64(y), float64(world.Translation[1]))),
		float32(currentX87Add(float64(z), float64(world.Translation[2]))),
	}
	scaled := func(v float32) float32 {
		return float32(currentX87Mul(float64(v), float64(world.Scale)))
	}
	switch c.kind {
	case boundingSphere:
		c.radius = scaled(model.radius)
	case boundingBox:
		for j, axis := range model.axes {
			c.axes[j] = currentTextureMatrixVector(world.Rotation, axis)
		}
		c.extents = NIFVec3{scaled(model.extents.X), scaled(model.extents.Y), scaled(model.extents.Z)}
	case boundingCapsule:
		c.axis = currentTextureMatrixVector(world.Rotation, model.axis)
		c.extent = scaled(model.extent)
		c.radius = scaled(model.radius)
		c.derive()
	}
	return nil
}

func (c *currentCollisionVolume) delete() error {
	if err := c.live(); err != nil {
		return err
	}
	if c.detached {
		return unsupportedCurrent("detached bounding-volume observation has no physical delete")
	}
	c.deleted = true
	return nil
}

func (c *currentCollisionVolume) snapshot() (*currentCollisionVolume, error) {
	if err := c.live(); err != nil {
		return nil, err
	}
	out := *c
	out.detached = true
	return &out, nil
}

type currentCollisionVolumeLoad struct {
	cause   error
	caller  *currentCollisionData
	raw     *currentCollisionVolume
	record  int
	written uint8
}

func (f *currentCollisionVolumeLoad) Error() string {
	if f.cause != nil {
		return f.cause.Error()
	}
	return "SOURCE bounding-volume factory call has not returned"
}
func (f *currentCollisionVolumeLoad) Unwrap() error { return f.cause }

func loadCurrentCollisionVolume(kind uint32, r *nifRecordReader, caller *currentCollisionData) (*currentCollisionVolume, error) {
	s := r.sourceStream
	if s.collisionVolumeLoad != nil {
		return nil, s.collisionVolumeLoad
	}
	raw, err := newCurrentCollisionVolume(kind, s.issuer)
	if err != nil {
		return nil, err
	}
	frame := &currentCollisionVolumeLoad{caller: caller, raw: raw, record: r.sourceRecord}
	s.collisionVolumeLoad = frame

	fields := []*float32{&raw.center.X, &raw.center.Y, &raw.center.Z}
	switch kind {
	case boundingSphere:
		fields = append(fields, &raw.radius)
	case boundingBox:
		for j := range raw.axes {
			fields = append(fields, &raw.axes[j].X, &raw.axes[j].Y, &raw.axes[j].Z)
		}
		fields = append(fields, &raw.extents.X, &raw.extents.Y, &raw.extents.Z)
	case boundingCapsule:
		fields = append(fields, &raw.axis.X, &raw.axis.Y, &raw.axis.Z, &raw.extent, &raw.radius)
	}
	for _, field := range fields {
		value, err := readNIFFloat32(r.cursor)
		if err != nil {
			frame.cause = fmt.Errorf("SOURCE typed bounding-volume Load word%d: %w", frame.written, err)
			return nil, frame
		}
		*field = value
		frame.written++
	}
	if kind == boundingCapsule {
		raw.derive()
	}
	s.collisionVolumeLoad = nil
	return raw, nil
}

func (d *currentCollisionData) deleteVolumes() error {
	if d.boundsKnownNull {
		if d.modelVolume != nil || d.worldVolume != nil {
			return unsupportedCurrent("collision NULL bounds conflict with reached typed allocations")
		}
		return nil
	}
	if d.modelVolume == nil || d.worldVolume == nil || d.modelVolume == d.worldVolume {
		return unsupportedCurrent("collision terminal requires typed Model/World ABV deletes")
	}
	if d.volumeDeleteStep == 0 {
		if err := d.modelVolume.delete(); err != nil {
			return err
		}
		d.volumeDeleteStep = 1
	}
	if d.volumeDeleteStep == 1 {
		if err := d.worldVolume.delete(); err != nil {
			return err
		}
		d.volumeDeleteStep = 2
	}
	return nil
}

func (d *currentCollisionData) setModelVolume(model *currentCollisionVolume) error {
	if err := d.physical(); err != nil {
		return err
	}
	if model != nil {
		if err := model.live(); err != nil {
			return err
		}
	}
	if err := d.deleteVolumes(); err != nil {
		return err
	}
	d.modelVolume = model
	d.volumeDeleteStep = 0
	d.boundsKnownNull = model == nil
	if model == nil {
		d.worldVolume = nil
		return nil
	}
	world, err := newCurrentCollisionVolume(model.kind, d.issuer)
	if err != nil {
		return err
	}
	d.worldVolume = world
	if d.target != nil {
		return world.transform(model, d.target.world)
	}
	return nil
}

func (d *currentCollisionData) migrateLegacyModes(version uint32) error {
	if version >= 0x0a000106 {
		return nil
	}
	setMode := true
	switch d.propagationMode {
	case 0:
		d.propagationMode = 3
	case 1:
		d.propagationMode, setMode = 3, false
	case 2:
		d.propagationMode = 0
	case 3:
		d.propagationMode = 2
	case 4:
		d.propagationMode, setMode = 2, false
	default:
		return nil
	}
	if !setMode {
		return nil
	}
	mode := uint32(0)
	if !d.boundsKnownNull {
		if d.modelVolume == nil {
			return unsupportedCurrent("legacy collision migration requires its reached Model pointer")
		}
		mode = 2
	}
	d.collisionMode = mode
	return d.updateGeometryKeepFlags()
}

func (c *currentCollisionVolume) source() *NIFBoundingVolume {
	out := &NIFBoundingVolume{Type: c.kind, Center: c.center, Radius: c.radius}
	switch c.kind {
	case boundingBox:
		out.Extents = c.extents
		for j, axis := range c.axes {
			out.Axes[3*j], out.Axes[3*j+1], out.Axes[3*j+2] = axis.X, axis.Y, axis.Z
		}
	case boundingCapsule:
		out.Axis, out.Extent = c.axis, c.extent
	}
	return out
}
