//go:build libgodot && linux && amd64 && cgo

package window

func (c *staticEdit) measure(s *scene, width int32) (height int, err error) {
	err = c.withProbe(s, width, func(probe nodeRef) error {
		height = s.integer(probe, "get_content_height")
		return s.err
	})
	return height, err
}
func (c *staticEdit) withProbe(s *scene, width int32, readGeometry func(nodeRef) error) error {
	return s.withFontProbe(c.font, c.document != nil, func(p fontProbe) error {
		p.set(s, "set_autowrap_mode", 3)
		p.set(s, "set_size", vec2{float32(width), float32(c.state.Client[1])})
		n := p.node(s)
		if s.err != nil {
			return s.err
		}
		c.setCaption(s, n)
		n = p.node(s)
		if s.err != nil {
			return s.err
		}
		return readGeometry(n)
	})
}
