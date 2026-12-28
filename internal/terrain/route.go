// SPDX-License-Identifier: MIT

package terrain

import (
	"bonasusx5/internal/graphicscrt"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type RouteDefinition struct {
	Route                                            int
	File, LateFile, Connect, ModelConnect, Rotations string
	Animated                                         bool
}
type RouteChoice struct {
	Definition, Route, Quarter, ModelMask int
	File                                  string
	Late, Animated                        bool
}
type RouteTable struct {
	types   int
	buckets [2]map[uint32][]RouteChoice
	first   *RouteChoice
}

func routeTokens(s string, tokens []string) uint8 {
	var out uint8
	for field := range strings.SplitSeq(s, " ") {
		for i, name := range tokens {
			if strings.EqualFold(field, name) {
				out |= 1 << i
				break
			}
		}
	}
	return out
}

var cardinalBits = [8]uint8{1, 16, 4, 64, 2, 128, 8, 32}

func rotateRoute(mask uint8, quarter int) uint8 {
	var out uint8
	for i, bit := range cardinalBits {
		if mask&bit != 0 {
			out |= cardinalBits[(i+quarter*2)&7]
		}
	}
	return out
}

func RouteKey(route int, adjacent, crossings [8]bool) uint32 {
	var mask uint8
	for i, on := range adjacent {
		if on {
			mask |= cardinalBits[i]
		}
	}
	for i, on := range crossings {
		if !on {
			continue
		}
		if i&1 != 0 {
			if !crossings[(i+7)&7] && !crossings[(i+1)&7] {
				mask |= cardinalBits[i]
			}
			continue
		}
		mask &^= cardinalBits[(i+7)&7] | cardinalBits[(i+1)&7]
		mask |= cardinalBits[i]
		if mask&cardinalBits[(i+4)&7] == 0 {
			continue
		}
		for _, sign := range [...]int{-1, 1} {
			side := (i + 2*sign) & 7
			if !crossings[side] && mask&cardinalBits[side] != 0 {
				mask &^= cardinalBits[side]
				mask |= cardinalBits[(i+3*sign)&7]
			}
		}
	}
	return uint32(route)<<8 | uint32(mask)
}
func NewRouteTable(types int, defs []RouteDefinition, exists func(string) (bool, error)) (*RouteTable, error) {
	if types <= 0 || uint64(types) > 1<<24 || exists == nil {
		return nil, errors.New("route types or VFS outside the original key domain")
	}
	t := &RouteTable{types: types}
	directions := []string{"N", "S", "E", "W", "NE", "NW", "SE", "SW"}
	rotations := []string{"0", "90", "180", "270"}
	for era := range 2 {
		t.buckets[era] = make(map[uint32][]RouteChoice)
		for i, d := range defs {
			if d.Route < 0 || d.Route >= types {
				return nil, fmt.Errorf("route model %d has missing SDK route %d", i, d.Route)
			}
			mask, model, turns := routeTokens(d.Connect, directions), routeTokens(d.ModelConnect, directions), routeTokens(d.Rotations, rotations)
			if model == 0 {
				model = mask
			}
			file := d.File
			if era != 0 {
				file = d.LateFile
			}
			appendPath := func(path string) {
				for q := range 4 {
					if turns&(1<<q) == 0 {
						continue
					}
					key := uint32(d.Route)<<8 | uint32(rotateRoute(mask, q))
					v := RouteChoice{i, d.Route, q, int(rotateRoute(model, q)), path, era != 0, d.Animated}
					t.buckets[era][key] = append(t.buckets[era][key], v)
					if t.first == nil {
						x := v
						t.first = &x
					}
				}
			}
			found, e := exists(file)
			if e != nil {
				return nil, e
			}
			if found {
				appendPath(file)
			}
			stem, _, ok := strings.Cut(file, ".")
			if !ok {
				return nil, fmt.Errorf("route model %d path lacks a variant stem: %q", i, file)
			}
			for variant := 0; ; variant++ {
				path := fmt.Sprintf("%s-%03d.nif", stem, variant)
				found, e = exists(path)
				if e != nil {
					return nil, e
				}
				if !found {
					break
				}
				appendPath(path)
			}
		}
	}
	return t, nil
}
func (t *RouteTable) Select(key uint32, late bool, x, y int) (RouteChoice, error) {
	return t.SelectFrom(key, late, x, y, nil)
}

func (t *RouteTable) SelectFrom(key uint32, late bool, x, y int, crt *graphicscrt.Stream) (RouteChoice, error) {
	if uint64(key>>8) >= uint64(t.types) {
		return RouteChoice{}, fmt.Errorf("route key %#x outside the active catalog", key)
	}
	era := 0
	if late {
		era = 1
	}
	bucket := t.buckets[era][key]
	if len(bucket) == 0 {
		if t.first == nil {
			return RouteChoice{}, errors.New("route catalog lacks a first fallback model")
		}
		return *t.first, nil
	}
	if crt != nil {
		return bucket[int(crt.First(graphicscrt.Coordinate(x, y)))%len(bucket)], nil
	}
	return bucket[artVariant(x, y, len(bucket))], nil
}

type RouteInstance struct {
	RenderPriority int32
	Choice         RouteChoice
	Key            uint32
	Serial         uint64
	At             ArtPoint
	Bias           float32
	Root           [3]float32
}

func (s *Surface) WithRoutes(rows []RouteInstance) *Surface {
	v := *s
	v.routes = nil
	for _, r := range rows {
		if s.includesPlot(r.At.X, r.At.Y) {
			v.routes = append(v.routes, r)
		}
	}
	return &v
}
func (s *Surface) Routes() []RouteInstance { return slices.Clone(s.routes) }
