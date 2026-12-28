//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
)

type fontProbe struct{ id uint64 }

func (p fontProbe) node(s *scene) nodeRef {
	if s.err != nil {
		return nil
	}
	n := s.objectByID(p.id)
	if n == nil {
		s.err = errors.Join(s.err, errors.New("shared font probe retired during its lease"))
	}
	return n
}
func (p fontProbe) set(s *scene, method string, args ...any) {
	if n := p.node(s); n != nil {
		s.set(n, method, args...)
	}
}
func (s *scene) withFontProbe(font *titleFont, clearPlain bool, use func(fontProbe) error) (err error) {
	if font == nil || font.probe == nil {
		return errors.New("missing actual shared font probe")
	}
	if font.probeBusy {
		return fmt.Errorf("recursive use of the shared font probe")
	}
	font.probeBusy = true
	defer func() { font.probeBusy = false }()
	read := scene{w: s.w}
	p := fontProbe{id: uint64(read.integer(font.probe, "get_instance_id"))}
	wrap := read.integer(p.node(&read), "get_autowrap_mode")
	bb := read.integer(p.node(&read), "is_using_bbcode") != 0
	align := read.integer(p.node(&read), "get_horizontal_alignment")
	if read.err != nil {
		return read.err
	}
	defer func() {
		cleanup := scene{w: s.w}
		if clearPlain {
			p.set(&cleanup, "set_text", "")
		}
		p.set(&cleanup, "set_autowrap_mode", wrap)
		p.set(&cleanup, "set_use_bbcode", bb)
		p.set(&cleanup, "set_horizontal_alignment", align)
		err = errors.Join(err, cleanup.err)
	}()
	return use(p)
}
