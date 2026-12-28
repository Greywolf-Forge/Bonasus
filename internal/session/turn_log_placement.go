//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"io/fs"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/configfile"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
)

type logPlacement struct {
	file         string
	stored, live gfc.Rect
}

var logRectKeys = []string{"Left", "Top", "Right", "Bottom"}

func logRect(edges []int32) (gfc.Rect, bool) {
	if len(edges) != 4 {
		return gfc.Rect{}, false
	}
	x, y := edges[0], edges[1]
	w, h := int64(edges[2])-int64(x), int64(edges[3])-int64(y)
	if x <= -16384 || y <= -16384 || w < 80 || h < 50 || w > 16384 || h > 16384 {
		return gfc.Rect{}, false
	}
	return gfc.Rect{X: x, Y: y, Width: int32(w), Height: int32(h)}, true
}

func (p *logPlacement) initial(width, height int32) gfc.Rect {
	r := p.stored
	if r.Width == 0 {

		return gfc.Rect{X: 8, Y: 90, Width: 400, Height: 300}
	}
	if width > 0 && height > 0 {
		r.Width, r.Height = min(r.Width, width), min(r.Height, height)
		r.X, r.Y = max(0, min(r.X, width-r.Width)), max(0, min(r.Y, height-r.Height))
	}
	return r
}

func (l *TurnLog) InitialBounds(width, height int32) gfc.Rect {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.placement.initial(width, height)
}

func (l *TurnLog) SetBounds(bounds gfc.Rect) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.placement.live = bounds
}

func (l *TurnLog) syncPlacement(catalog *assets.Catalog, file string, screen presentation.Mode) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := &l.placement
	if p.file != file {
		dir, base, err := catalog.PersonalSettings(file, false)
		var values []int32
		if err == nil {
			values, err = configfile.ReadProfileInts(dir, base, "TurnLog", logRectKeys)
			dir.Close()
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		p.file = file
		p.stored, _ = logRect(values)
	}
	if p.live.Width == 0 {
		p.live = p.initial(int32(screen.Width), int32(screen.Height))
	}
	r := p.live
	if r == p.stored {
		return nil
	}
	edges := []int32{r.X, r.Y, r.X + r.Width, r.Y + r.Height}
	if _, ok := logRect(edges); !ok {
		return nil
	}
	dir, base, err := catalog.PersonalSettings(file, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err = configfile.WriteProfileInts(dir, base, "TurnLog", logRectKeys, edges); err != nil {
		return err
	}
	p.stored = r
	return nil
}
