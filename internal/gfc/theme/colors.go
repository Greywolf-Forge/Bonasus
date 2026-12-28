package theme

import "fmt"

func (s Style) Color(key string) ([4]uint8, error) {
	var color [4]uint8
	if s.registry == nil {
		return color, fmt.Errorf("style has no active theme")
	}
	owner := s.Name
	if _, ok, err := s.registry.find(owner, key); err != nil {
		return color, err
	} else if !ok {
		owner = "GFC_Control_DefaultControl_Style"
	}
	v, err := s.registry.resolve(owner, key)
	if err != nil {
		return color, err
	}
	if v.kind != call || v.name != "GColor" || len(v.args) != 3 && len(v.args) != 4 {
		return color, fmt.Errorf("expected RGB or RGBA GColor for %s", key)
	}
	color[3] = 255
	for i, c := range v.args {
		n, err := integer(c)
		if err != nil || n < 0 || n > 255 {
			return color, fmt.Errorf("invalid %s color channel %s", key, c.name)
		}
		color[i] = uint8(n)
	}
	return color, nil
}
