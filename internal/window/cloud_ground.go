//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"strings"

	"bonasusx5/internal/presentation"
)

type cloudGround struct {
	materials []nodeRef
	enabled   bool
}

func (l *Land) setCloudGround(on bool) error {
	if l.mapped == nil {
		return nil
	}
	s := scene{w: l.window}
	for _, region := range l.mapped.chunks {
		edge := &region.cloudGround
		if len(edge.materials) == 0 || edge.enabled == on {
			continue
		}
		if err := l.window.check(); err != nil {
			return err
		}
		for _, material := range edge.materials {
			s.set(material, "set_shader_parameter", "cloud_ground", on)
			if s.err != nil {
				return s.err
			}
		}
		edge.enabled = on
	}
	return nil
}

func (g *plotGeometry) cloudBoundary(v *presentation.Visibility, step int) bool {
	side := 8/step + 1
	size := v.Size()
	for start := 0; start < len(g.point); start += side * side {
		a, b := g.point[start], g.point[start+side*side-1]
		x, y := int((a[0]+b[0])*.5), int((a[2]+b[2])*.5)
		state, ok := v.AtPlot(x, size.Y-1-y)
		if ok && state != 0 {
			continue
		}
		if g.light == nil {
			g.light = make([][2]float32, len(g.point))
		}
		for i := start; i < start+side*side; i++ {
			g.light[i][0] = 1
		}
	}
	return g.light != nil
}

func cloudGroundShader(code string, refractable bool) string {
	active := "cloud_ground"
	if refractable {
		active += " && source_primitive_clip_a==0.0 && source_primitive_clip_b==0.0 && source_primitive_clip_c==0.0 && source_primitive_clip_d==0.0"
	}
	return strings.Replace(code, "void fragment(){", `
uniform bool cloud_ground = false;
void fragment(){
 if (UV2.x>0.5 && `+active+`) {discard;}
`, 1)
}
