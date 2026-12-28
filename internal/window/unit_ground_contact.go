//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "math"

type unitGroundContact struct {
	ground, lift float32
	invalid      bool
}

type unitContactStream struct {
	points, weights [][3]float32
	indices         [][4]byte
}

func (c *unitGroundContact) observe(stream unitContactStream, rows []uint32) {
	if len(stream.points) == 0 || len(stream.points) != len(stream.weights) || len(stream.points) != len(stream.indices) {
		c.invalid = true
		return
	}
	for i, v := range stream.points {

		w := stream.weights[i]
		var z float32
		for j, weight := range [4]float32{w[0], w[1], w[2], ((1 - w[0]) - w[1]) - w[2]} {
			if weight == 0 {
				continue
			}
			at := 12*int(stream.indices[i][j]) + 8
			if at+4 > len(rows) {
				c.invalid = true
				return
			}
			t := rows[at : at+4]
			z += weight * (math.Float32frombits(t[0])*v[0] - math.Float32frombits(t[1])*v[2] + math.Float32frombits(t[2])*v[1] + math.Float32frombits(t[3]))
		}
		c.lift = max(c.lift, c.ground-z)
	}
}

func (c unitGroundContact) place(w *Window, parts []spatialPart, plot float32) error {
	if c.invalid || !(c.lift > 0 && c.lift < plot/8) {
		return nil
	}
	for i := range parts {
		p := &parts[i]
		if !p.hasUnitPlacement() || p.displayTarget.owner != nil {
			return nil
		}
	}
	for i := range parts {
		p := &parts[i]
		var m [12]float32
		for j, v := range p.placement.words {
			m[j] = math.Float32frombits(v)
		}
		m[10] += c.lift / plot
		if err := w.publishCurrentNativeTransform(p, m, p.placement.root); err != nil {
			return err
		}
	}
	return nil
}
