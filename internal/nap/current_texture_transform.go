// SPDX-License-Identifier: MIT
package nap

type currentTextureTransformState struct {
	allocation  *NIFTextureTransformRaw
	owner       *currentTextureMapLifetime
	retired     bool
	initialized bool
	dirty       uint8
	known       bool
	matrix      NIFMatrix3Raw
}

func allocateCurrentTextureTransform(value NIFTextureTransformRaw) NIFTextureTransformRaw {
	body := new(NIFTextureTransformRaw)
	*body = value
	body.current.allocation = body
	return *body
}

func (t *NIFTextureTransformRaw) currentTextureBody() *NIFTextureTransformRaw {
	if t != nil && t.current.allocation != nil {
		return t.current.allocation
	}
	return t
}
func (t NIFTextureTransformRaw) currentTextureValue() NIFTextureTransformRaw {
	if t.current.allocation != nil {
		return *t.current.allocation
	}
	return t
}
func (t NIFTextureTransformRaw) snapshotCurrentTextureTransform() NIFTextureTransformRaw {
	t = t.currentTextureValue()
	t.current.allocation, t.current.owner = nil, nil
	return t
}
func (t *NIFTextureTransformRaw) bindCurrentTextureOwner(owner *currentTextureMapLifetime) {
	body := t.currentTextureBody()
	body.current.owner = owner
	*t = *body
}

func (t *NIFTextureTransformRaw) loadCurrentTextureParameters(raw NIFTextureTransformRaw) {
	body := t.currentTextureBody()
	state := body.current
	*body = raw
	body.current = state
	*t = *body
}

func (d *NIFTextureDescriptorRaw) installCurrentTextureTransform(value NIFTextureTransformRaw) {
	if d.HasTransform && (d.currentMap == nil || !d.currentMap.transformStorePending) {
		old := d.Transform.currentTextureBody()
		if old.current.owner == d.currentMap {
			old.current.owner = nil
		}
	}
	value.bindCurrentTextureOwner(d.currentMap)
	d.Transform, d.HasTransform = value, true
	if d.currentMap != nil {
		d.currentMap.transformStorePending = false
	}
}

func newDefaultCurrentTextureTransform() NIFTextureTransformRaw {
	return allocateCurrentTextureTransform(NIFTextureTransformRaw{
		Scale: NIFVec2{X: 1, Y: 1}, Origin: NIFVec2{X: .5, Y: .5},
		current: currentTextureTransformState{initialized: true, dirty: 1},
	})
}

func loadCurrentTextureTransform(t *NIFTextureTransformRaw) {
	if t.current.allocation != nil {
		*t = *t.current.allocation
		return
	}
	if !t.current.initialized {
		t.current = currentTextureTransformState{initialized: true, dirty: 1}
	}
	*t = allocateCurrentTextureTransform(*t)
}

func newCurrentTextureTransform(raw NIFTextureTransformRaw) (NIFTextureTransformRaw, error) {
	raw = raw.currentTextureValue()
	raw.current = currentTextureTransformState{initialized: true}
	if raw.Method <= 1 {
		matrix, err := currentTextureMatrix(raw)
		if err != nil {
			return raw, err
		}
		raw.current.matrix, raw.current.known = matrix, true
	}
	return allocateCurrentTextureTransform(raw), nil
}

func currentTextureMatrix(t NIFTextureTransformRaw) (NIFMatrix3Raw, error) {
	a, b, err := TextureTransformRows(t)
	if err != nil {
		return NIFMatrix3Raw{}, err
	}
	return NIFMatrix3Raw{a.X, a.Y, a.Z, b.X, b.Y, b.Z, 0, 0, 1}, nil
}

func (t *NIFTextureTransformRaw) GetCurrentTextureMatrix() (NIFMatrix3Raw, error) {
	view := t
	t = t.currentTextureBody()
	if t != nil && view != t {
		defer func() { *view = *t }()
	}
	if t == nil || t.current.retired || (t.current.owner != nil && t.current.owner.terminal) || !t.current.initialized {
		return NIFMatrix3Raw{}, unsupportedCurrent("texture getter has no physical CURRENT transform")
	}
	if t.current.dirty != 0 {
		if t.Method <= 1 {
			matrix, err := currentTextureMatrix(*t)
			if err != nil {
				return NIFMatrix3Raw{}, err
			}
			t.current.matrix, t.current.known = matrix, true
		}

		t.current.dirty = 0
	}
	if !t.current.known {
		return NIFMatrix3Raw{}, unsupportedCurrent("texture getter reached an uninitialized source matrix")
	}
	return t.current.matrix, nil
}

func (t NIFTextureTransformRaw) ReadCurrentTextureMatrix() (NIFMatrix3Raw, error) {
	t = t.currentTextureValue()
	if t.current.retired || (t.current.owner != nil && t.current.owner.terminal) || !t.current.initialized || !t.current.known || t.current.dirty != 0 {
		return NIFMatrix3Raw{}, unsupportedCurrent("texture matrix has not reached its canonical source getter")
	}
	return t.current.matrix, nil
}

func (t *NIFTextureTransformRaw) setCurrentTextureOffset(value NIFVec2) {
	view := t
	t = t.currentTextureBody()
	defer func() { *view = *t }()
	if t.current.dirty != 0 || t.Offset.X != value.X || t.Offset.Y != value.Y {
		t.current.dirty = 1
	} else {
		t.current.dirty = 0
	}
	t.Offset = value
}
func (t *NIFTextureTransformRaw) setCurrentTextureScale(value NIFVec2) {
	view := t
	t = t.currentTextureBody()
	defer func() { *view = *t }()
	if t.current.dirty != 0 || t.Scale.X != value.X || t.Scale.Y != value.Y {
		t.current.dirty = 1
	} else {
		t.current.dirty = 0
	}
	t.Scale = value
}
func (t *NIFTextureTransformRaw) setCurrentTextureRotation(value float32) {
	view := t
	t = t.currentTextureBody()
	defer func() { *view = *t }()
	if t.current.dirty != 0 || t.Rotation != value {
		t.current.dirty = 1
	} else {
		t.current.dirty = 0
	}
	t.Rotation = value
}

func setCurrentTextureMember(d *NIFTextureDescriptorRaw, member uint32, value float32) error {
	if d.currentMap != nil && d.currentMap.terminal {
		return unsupportedCurrent("CURRENT texture controller reached a retiring Map")
	}
	if err := d.checkCurrentTextureTransformPointer(); err != nil {
		return err
	}
	if !d.HasTransform {
		created, err := newCurrentTextureTransform(NIFTextureTransformRaw{
			Scale: NIFVec2{X: 1, Y: 1}, Origin: NIFVec2{X: .5, Y: .5},
		})
		d.Transform, d.HasTransform = created, true
		if err != nil {
			return err
		}
	}
	t := &d.Transform
	loadCurrentTextureTransform(t)
	t.bindCurrentTextureOwner(d.currentMap)
	switch member {
	case 0:
		t.setCurrentTextureOffset(NIFVec2{X: value, Y: t.Offset.Y})
	case 1:
		t.setCurrentTextureOffset(NIFVec2{X: t.Offset.X, Y: value})
	case 2:
		t.setCurrentTextureRotation(value)
	case 3:
		t.setCurrentTextureScale(NIFVec2{X: value, Y: t.Scale.Y})
	case 4:
		t.setCurrentTextureScale(NIFVec2{X: t.Scale.X, Y: value})
	}
	return nil
}

func loadCurrentTextureProperty(value *NIFTexturingPropertyRaw) {
	for i := range value.Textures {
		d := &value.Textures[i]
		if d.Enabled && d.HasTransform {
			loadCurrentTextureTransform(&d.Transform)
		}
	}
	for i := range value.ShaderTextures {
		d := &value.ShaderTextures[i].Texture
		if d.Enabled && d.HasTransform {
			loadCurrentTextureTransform(&d.Transform)
		}
	}
}

func cloneNativeCurrentTextureProperty(value *NIFTexturingPropertyRaw) error {
	copyTransform := func(d *NIFTextureDescriptorRaw) error {
		if !d.Enabled {
			return nil
		}
		if err := d.cloneNativeSourceTexture(); err != nil {
			return err
		}
		if !d.HasTransform {
			d.Transform = NIFTextureTransformRaw{}
			if d.currentMap != nil {
				d.currentMap.transformStorePending = false
			}
			return nil
		}
		fresh, err := newCurrentTextureTransform(d.Transform)
		if err != nil {
			return err
		}
		d.Transform = fresh
		d.Transform.bindCurrentTextureOwner(d.currentMap)
		if d.currentMap != nil {
			d.currentMap.transformStorePending = false
		}
		return nil
	}
	for i := range value.Textures {
		d := &value.Textures[i]
		if err := copyTransform(d); err != nil {
			return err
		}
		if d.currentMap != nil && value.current != nil {
			d.currentMap.property, d.currentMap.propertySlot, d.currentMap.shaderSlot = value.current, i, false
		}
	}
	for i := range value.ShaderTextures {
		d := &value.ShaderTextures[i].Texture
		if err := copyTransform(d); err != nil {
			return err
		}
		if d.currentMap != nil && value.current != nil {
			d.currentMap.property, d.currentMap.propertySlot, d.currentMap.shaderSlot = value.current, i, true
		}
	}
	return nil
}
