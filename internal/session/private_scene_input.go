//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

func (s *PrivateScene) SetHovered(hovered bool) error {
	if err := s.check(); err != nil {
		return err
	}
	if s.terminal {
		return errors.New("private hover after terminal")
	}
	s.hovered = hovered
	return nil
}

func (s *PrivateScene) SetRate(rate float32) error {
	if err := s.check(); err != nil {
		return err
	}
	if s.terminal {
		return errors.New("private rate after terminal")
	}
	if math.IsNaN(float64(rate)) || math.IsInf(float64(rate), 0) {
		return errors.New("private spin rate is outside its finite source scope")
	}
	s.rate = rate
	return nil
}

func (s *PrivateScene) advanceKeyboard(dt float32) error {
	if !s.hovered {
		return nil
	}
	if s.input == nil {
		return errors.New("private keyboard lacks actual process pressed receiver")
	}

	for _, key := range [6]int32{0x66, 0x67, 0x64, 0x69, 0x65, 0x6a} {
		if !s.input.Pressed(key) {
			continue
		}
		s.touched = true
		step := pc24.Mul(float64(dt), 30)
		switch key {
		case 0x66:
			if !s.spec.NoRotate {
				s.yaw = float32(pc24.Sub(float64(s.yaw), step))
			}
		case 0x67:
			if !s.spec.NoRotate {
				s.yaw = float32(pc24.Add(step, float64(s.yaw)))
			}
		case 0x64:
			s.elevation = float32(pc24.Sub(float64(s.elevation), step))
		case 0x69:
			s.elevation = float32(pc24.Add(step, float64(s.elevation)))
		case 0x65:
			s.distance = float32(pc24.Div(float64(s.distance), pc24.Add(float64(dt), 1)))
		case 0x6a:
			s.distance = float32(pc24.Mul(pc24.Add(float64(dt), 1), float64(s.distance)))
		}
		break
	}
	return nil
}

func (s *PrivateScene) AllowClick() (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	if s.terminal {
		return false, errors.New("private click after terminal")
	}
	return !s.touched, nil
}

func (s *PrivateScene) Mouse(flags uint32, x, y int32) (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	if s.failure != nil {
		return false, s.failure
	}
	if s.terminal || !s.constructed {
		return false, errors.New("private mouse has no live allocation")
	}
	if s.host.graphicsLevel == nil {
		return false, errors.New("private input has no actual bound GraphicsLevel")
	}
	if *s.host.graphicsLevel != 0 {
		return false, nil
	}
	consumed := false
	if flags&0x00002000 != 0 {
		s.lastX, s.lastY = x, y
		s.leftDown = true
	}
	if flags&0x00010000 != 0 {
		s.lastX, s.lastY = x, y
		s.middleDown = true
	}
	if flags&0x00080000 != 0 {
		s.lastX, s.lastY = x, y
		s.rightDown = true
	}
	if flags&0x08000000 != 0 {
		s.distance = float32(pc24.Mul(float64(s.distance), float64(math.Float32frombits(0x3f8ccccd))))
	}
	if flags&0x04000000 != 0 {
		s.distance = float32(pc24.Mul(float64(s.distance), float64(math.Float32frombits(0x3f68ba2e))))
	}
	if flags&0x00001000 != 0 && (s.leftDown || s.middleDown || s.rightDown) {
		dx, dy := x-s.lastX, y-s.lastY
		s.lastX, s.lastY = x, y
		if dx != 0 || dy != 0 {
			consumed, s.touched, s.delay = true, true, 6
			if s.leftDown {
				s.elevation = float32(pc24.Add(float64(dy), float64(s.elevation)))
				if !s.spec.NoRotate {
					s.yaw = float32(pc24.Add(float64(dx), float64(s.yaw)))
				}
			}
			if s.middleDown {
				if err := s.pan(dx, dy); err != nil {
					return false, err
				}
			}
			if s.rightDown {
				s.zoomDrag(dy)
			}
		}
	}
	if flags&0x00004000 != 0 {
		s.leftDown = false
	}
	if flags&0x00020000 != 0 {
		s.middleDown = false
	}
	if flags&0x00100000 != 0 {
		s.rightDown = false
	}
	if !s.leftDown && !s.middleDown && !s.rightDown {
		if s.touched {
			s.touched = false
			return true, nil
		}
		return false, nil
	}
	return consumed, nil
}

func (s *PrivateScene) pan(dx, dy int32) error {
	world, err := s.camera.World()
	if err != nil {
		return err
	}
	m := world.Rotation
	ndx := -dx
	var up, right [3]float64
	for i := range 3 {
		up[i] = pc24.Mul(float64(dy), float64(m[i*3+1]))
		if i != 0 {
			up[i] = float64(float32(up[i]))
		}
		right[i] = float64(float32(pc24.Mul(float64(ndx), float64(m[i*3+2]))))
	}
	var delta [3]float64
	for i := range 3 {
		value := pc24.Add(right[i], up[i])
		if i == 2 {
			value = float64(float32(value))
		}
		delta[i] = pc24.Mul(value, .25)
		if i == 0 {
			delta[i] = float64(float32(delta[i]))
		}
	}
	s.targetX = float32(pc24.Add(delta[0], float64(s.targetX)))
	s.targetY = float32(pc24.Add(delta[1], float64(s.targetY)))
	s.targetZ = float32(pc24.Add(delta[2], float64(s.targetZ)))
	return nil
}

func (s *PrivateScene) zoomDrag(dy int32) {
	n := dy
	group, single := math.Float32frombits(0x3f9095bd), math.Float32frombits(0x3f83f571)
	if dy <= 0 {
		n = -dy
		group, single = math.Float32frombits(0x3f62a28e), math.Float32frombits(0x3f7851ec)
	}
	var done int32
	if n >= 4 {
		groups := ((uint32(n) - 4) >> 2) + 1
		done = int32(groups * 4)
		value := float64(s.distance)
		for i := uint32(0); i < groups; i++ {
			value = pc24.Mul(value, float64(group))
		}
		s.distance = float32(value)
	}
	if done < n {
		value := float64(s.distance)
		for i := done; i < n; i++ {
			value = pc24.Mul(value, float64(single))
		}
		s.distance = float32(value)
	}
}
