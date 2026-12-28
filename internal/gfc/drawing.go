// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
)

type Drawing struct {
	lines         map[string]DrawLine
	owned         bool
	mask, buckets uint64
}

type DrawLine struct {
	Coordinates [4]int32
	Color       [4]uint8
}

func (d *Drawing) writable() {
	if !d.owned {
		d.lines = maps.Clone(d.lines)
		d.owned = true
	}
	if d.lines == nil {
		d.lines = make(map[string]DrawLine)
	}
}

func (d *Drawing) bucket(key string) uint64 {
	hash := uint32(0xdeadbeef)
	step := (len(key) >> 4) + 1
	for i := 0; i <= len(key)-step; i += step {
		hash += uint32(int8(key[i]))
	}
	n := uint64(hash) & d.mask
	if n >= d.buckets {
		n -= (d.mask >> 1) + 1
	}
	return n
}

func (d *Drawing) Paint(visit func(DrawLine)) {
	keys := slices.Collect(maps.Keys(d.lines))
	slices.SortFunc(keys, func(a, b string) int {
		ba, bb := d.bucket(a), d.bucket(b)
		if ba < bb {
			return -1
		}
		if ba > bb {
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, key := range keys {
		visit(d.lines[key])
	}
}

func (o *Owner) updateDrawing(screen *Screen, name, method, key string, args []any) (int, bool, error) {
	index, ok := screen.named[name]
	if !ok || screen.Widgets[index].Drawing == nil {
		return 0, false, nil
	}
	d := screen.Widgets[index].Drawing
	if method == "removeLineGFC" {
		changed := false
		for _, suffix := range []string{"0", "1", "2"} {
			k := key + suffix
			if _, ok := d.lines[k]; ok {
				d.writable()
				delete(d.lines, k)
				changed = true
			}
		}
		return index, changed, nil
	}
	if o.lookupColor == nil {
		return 0, false, errors.New("DrawControl has no active ColorInfo provider")
	}
	rgba, err := o.lookupColor(args[6].(int32))
	if err != nil {
		return 0, false, err
	}
	var line DrawLine
	for i, v := range rgba {
		if !(v >= 0 && v <= 1) {
			return 0, false, errors.New("invalid draw line ColorInfo channel")
		}
		line.Color[i] = uint8(float64(v) * 255)
		line.Coordinates[i] = args[i+2].(int32)
	}
	d.writable()
	key += "0"
	delete(d.lines, key)
	if d.buckets <= uint64(len(d.lines))>>2 {
		slots := max(uint64(9), d.mask+2)
		if d.buckets >= slots-1 {
			d.mask = 2*slots - 3
		} else if d.mask < d.buckets {
			d.mask = 2*d.mask + 1
		}
		d.buckets++
	}
	d.lines[key] = line
	return index, true, nil
}

func (l DrawLine) Quad(width, height int32) ([8]float32, bool) {
	p := l.Coordinates
	if width <= 0 || height <= 0 || min(p[0], p[2]) >= width || min(p[1], p[3]) >= height || max(p[0], p[2]) < 0 || max(p[1], p[3]) < 0 {
		return [8]float32{}, false
	}
	dx, dy := p[2]-p[0], p[3]-p[1]
	var u, v float64
	switch {
	case dx == 0 && dy == 0:
		u = 1
	case dx == 0:
		v = math.Copysign(1, float64(dy))
	case dy == 0:
		u = math.Copysign(1, float64(dx))
	default:
		d := float64(dx)
		dy32 := float64(float32(dy))
		q := float64(dy)*dy32 + d*d
		seed := float64(math.Float32frombits(0x5f375a86 - (math.Float32bits(float32(q)) >> 1)))
		inv := (1.5 - ((q*0.5)*seed)*seed) * seed
		u, v = d*inv, float64(float32(inv))*dy32
	}
	nx, ny := float64(float32(v*0.5)), float64(float32(-u*0.5))
	sx := float64(float32(float64(float32(p[0])) - u*0.5))
	sy := float64(float32(float64(float32(p[1])) - v*0.5))
	ex := float64(float32(float64(float32(p[2])) + u*0.5))
	ey := float64(p[3]) + v*0.5
	return [8]float32{float32(sx+nx) + 0.5, float32(sy+ny) + 0.5, float32(sx-nx) + 0.5, float32(sy-ny) + 0.5, float32(ex-nx) + 0.5, float32(ey-ny) + 0.5, float32(ex+nx) + 0.5, float32(ey+ny) + 0.5}, true
}
