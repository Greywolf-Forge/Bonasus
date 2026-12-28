package presentation

import "errors"

type WallVertex struct {
	X, Y, Incoming, Outgoing int
	Emits                    bool
}
type WallTile struct{ Owner, Area int32 }
type WallGrid struct {
	Width, Height int
	WrapX, WrapY  bool
	DX, DY        [4]int
	Plots         []WallTile
}

func coordinate(n, size int, wrap bool) (int, bool) {
	if wrap {
		n %= size
		if n < 0 {
			n += size
		}
	}
	return n, n >= 0 && n < size
}
func (m WallGrid) plot(x, y int) (*WallTile, int, int) {
	x, okX := coordinate(x, m.Width, m.WrapX)
	y, okY := coordinate(y, m.Height, m.WrapY)
	if !okX || !okY {
		return nil, x, y
	}
	return &m.Plots[y*m.Width+x], x, y
}

func (m WallGrid) WallBoundary(cx, cy, owner, area int) ([]WallVertex, error) {
	if m.Width <= 0 || m.Height <= 0 || len(m.Plots)/m.Width != m.Height || len(m.Plots)%m.Width != 0 {
		return nil, errors.New("invalid wall map geometry")
	}
	seed, _, _ := m.plot(cx, cy)
	if seed == nil || owner < 0 {
		return nil, errors.New("wall city has no plot or owner")
	}
	x, y := cx, cy
	for {
		south, _, sy := m.plot(x, y-1)
		if south == nil || int(south.Owner) != owner {
			break
		}
		if sy == cy {
			return nil, errors.New("fully owned wrapped seed column")
		}
		y = sy
	}

	seed, _, _ = m.plot(x, y)
	if seed.Owner < 0 {
		return nil, errors.New("wall seed plot has no owner")
	}
	owner = int(seed.Owner)
	startY := y
	incoming := 3
	seen := make(map[[3]int]bool)
	var result []WallVertex
	for {
		key := [3]int{x, y, incoming}
		if seen[key] {
			return nil, errors.New("border cycles away from its seed")
		}
		seen[key] = true
		var own, member [4]bool
		for i, offset := range [4][2]int{{0, 0}, {-1, 0}, {-1, -1}, {0, -1}} {
			p, _, _ := m.plot(x+offset[0], y+offset[1])
			if p != nil {
				own[i] = int(p.Owner) == owner
				member[i] = int(p.Area) == area
			}
		}
		last := -1
		for i := 0; i < 4; i++ {
			q := (3 - incoming + i) % 4
			if !own[q] {
				break
			}
			last = q
		}
		if last < 0 {
			return nil, errors.New("incoming border quadrant has a different owner")
		}
		out := (4 - last) % 4
		pair := func(q int) bool { return member[q] && member[(q+1)%4] }
		emits := pair((6-incoming)%4) || pair((4-out)%4)
		result = append(result, WallVertex{x, y, incoming, out, emits})
		next, nx, ny := m.plot(x+m.DX[out], y+m.DY[out])
		if next != nil {
			x, y = nx, ny
		} else {
			x += [4]int{0, 1, 0, -1}[out]
			y += [4]int{1, 0, -1, 0}[out]
		}
		incoming = out
		if x == cx && y == startY {
			return result, nil
		}
	}
}
