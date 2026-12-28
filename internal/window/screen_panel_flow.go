//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"image"
	"math"
)

type panelPlacement struct {
	rect  gfc.Rect
	entry screenAttachment
}

func (s *scene) panelQueries(w gfc.ScreenWidget) (in [4]int, floor int, err error) {
	g, err := w.NamedStyle.PanelTitleGeometry()
	if err != nil {
		return in, 0, err
	}
	width, height := 0, 0
	if w.Text != "" && g.Label.Name != "" {
		state := "Default"
		if w.Disabled {
			state = "Disable"
		}
		_, _, width, height, err = s.measurePanelCaption(w, g.Label, state)
		if err != nil {
			return in, 0, err
		}
	}
	in, err = g.Insets(height)
	if err != nil {
		return in, 0, err
	}
	if g.Label.Name != "" {
		floor = max(in[0]+in[2], width+g.Frame[0]+g.Frame[2]+g.Inset[0]+g.Inset[2]+g.Margin[0]+g.Margin[2])
	}
	return in, floor, nil
}

func (s *scene) attachedLeaf(scr gfc.Screen, w gfc.ScreenWidget) (a screenAttachment, err error) {
	a.widget = w
	screen := scr.Handle()
	switch w.Kind {
	case "Spacer":
		a.natural = [2]int{int(w.Rect.Width), int(w.Rect.Height)}
	case "MultilineText":
		a.expand = true
		a.natural, a.minimum, err = s.staticEditQueries(screen, w)
	case "Table":

		a.expand = true
		if w.Table.Rows == 0 {
			break
		}
		m, e := w.NamedStyle.TableMetrics()
		if e != nil {
			return a, e
		}
		query := s.screenTableControlQuery(scr, w)
		_, preferred, e := w.Table.RowExtents(int32(m.RowHeight), tableChildHeight(w.Table, query))
		if e != nil {
			return a, e
		}
		var intrinsic int64
		if w.Table.Sizing.ColumnMode == gfc.TableColumnsIntrinsic {
			columns, e := s.tableColumns(w, m, &s.tree.report, query)
			if e != nil {
				return a, e
			}
			if len(columns.unknown) != 0 {
				return a, fmt.Errorf("table %s has an unresolved AUTO column query", w.Name)
			}
			for _, width := range columns.widths {
				intrinsic += int64(width)
			}
			if intrinsic > math.MaxInt32 {
				return a, fmt.Errorf("invalid attached table extent %s", w.Name)
			}
		}
		width, e := w.Table.PreferredWidth(int32(intrinsic))
		if e != nil {
			return a, e
		}
		a.natural = [2]int{int(width), int(preferred)}
	case "Slider":
		a.natural = [2]int{int(w.Rect.Width), int(w.Rect.Height)}
		a.minimum = w.Slider.MinimumBox()
		a.expand = true
	case "PullDown":
		m, e := s.measureCombo(w.NamedStyle, w.PullDown)
		if e != nil {
			return a, e
		}
		a.natural = [2]int{int(m.width), int(m.height)}
		a.minimum = [2]int{0, int(m.minimumHeight)}
		a.expand = w.AutoExpand
	case "MultiList":

		a.expand = true
		var width int32
		if s.tree != nil {
			width = s.tree.scrollPositions[controlKey{screen, w.Allocation()}].multiWidth
		}
		a.natural, err = w.Multi.Preferred(w.Multi.Columns(width))
	case "TextList":
		a.expand = true

		a.natural, err = s.textListPreferred(w, math.MaxInt32)
	case "ActionText", "Button", "ArtCheck":
		toggle, e := w.NamedStyle.ToggleButtonPaint()
		if e != nil {
			return a, e
		}
		if toggle {
			q, e := s.queryToggle(w.NamedStyle, w.Text)
			if e != nil {
				return a, e
			}
			a.natural = [2]int{q.preferred.X, q.preferred.Y}
			a.buttonNatural = [2]int{q.natural.X, q.natural.Y}
			break
		}
		g, e := w.NamedStyle.AttachedButton()
		if e != nil {
			return a, e
		}
		if w.Kind != "ArtCheck" {
			a.buttonNatural, _, err = s.attachedButtonText(w.NamedStyle, w.Text)
		} else {
			a.buttonNatural, err = s.attachedButtonImage(w, g)
		}
		if err != nil {
			return a, err
		}
		preferred, e := g.Preferred(image.Pt(a.buttonNatural[0], a.buttonNatural[1]))
		if e != nil {
			return a, e
		}
		a.natural = [2]int{preferred.X, preferred.Y}
	case "Label", "ArtButton":
		a.image = w.Kind == "ArtButton"
		a.inset, a.floor, a.offset, err = w.NamedStyle.AttachmentBox(a.image)
		if err != nil {
			return a, err
		}
		if attachedScreenLabel(w) {
			a.natural, err = s.attachedLabelExtent(w)
		} else if !a.image {
			a.natural[0], a.natural[1], err = s.w.measureTextExtent(w.Text, -1)
		} else if w.Art != "" {

			switch w.ButtonSize {
			case 0, 1, 2, 3:
				n := [4]int{46, 32, 24, 16}[w.ButtonSize]
				a.natural = [2]int{n, n}
			default:
				info, e := s.attachButtonArt(nil, w.Art)
				if e != nil {
					return a, e
				}
				a.natural = info.naturalImageSize()
			}
		}
	default:
		return a, fmt.Errorf("unbound natural query for attached %s", w.Kind)
	}
	return a, err
}

func (s *scene) attachedPanelPlacements(scr gfc.Screen) (map[uint64]panelPlacement, error) {
	var needed bool
	for _, w := range scr.Widgets {
		if w.AutoPlaced && (w.Kind == "Panel" || w.Kind == "MultilineText" || w.Kind == "MultiList" || w.Kind == "PullDown" || w.Kind == "Table" || w.Kind == "Slider") {
			needed = true
			break
		}
	}
	if !needed {
		return nil, nil
	}
	children := make(map[string][]int)

	type cellChild struct {
		parent, name string
		allocation   uint64
	}
	tableChildren := make(map[cellChild]bool)
	for _, table := range scr.Widgets {
		if table.Kind != "Table" || table.Table == nil {
			continue
		}
		for _, cell := range table.Table.Cells {
			if cell.Kind == gfc.TableControl && cell.Control != 0 {
				tableChildren[cellChild{table.Name, cell.ControlName, cell.Control}] = true
			}
		}
	}
	slotOwned := make([]bool, len(scr.Widgets))
	for i, w := range scr.Widgets {
		slotOwned[i] = tableChildren[cellChild{w.Parent, w.Name, w.Allocation()}]
		if w.AutoPlaced && !w.Hidden && !slotOwned[i] {
			children[w.Parent] = append(children[w.Parent], i)
		}
	}
	entries := make([]screenAttachment, len(scr.Widgets))
	margins := make(map[string][4]int)
	for i := len(scr.Widgets) - 1; i >= 0; i-- {
		w := scr.Widgets[i]
		if w.Kind != "Panel" {

			if w.AutoPlaced && !slotOwned[i] {
				a, e := s.attachedLeaf(scr, w)
				if e != nil {
					return nil, e
				}
				entries[i] = a
			}
			continue
		}
		if !w.AutoPlaced && len(children[w.Name]) == 0 {
			continue
		}
		in, floor, e := s.panelQueries(w)
		if e != nil {
			return nil, e
		}
		margins[w.Name] = in
		a := screenAttachment{widget: w, expand: true}
		axis := 0
		if w.Vertical {
			axis = 1
		}
		for _, j := range children[w.Name] {
			preferred, e := entries[j].preferred()
			if e != nil {
				return nil, fmt.Errorf("%s child preferred extent: %w", w.Name, e)
			}
			for k, n := range preferred {
				if k == axis {
					a.natural[k] += n
				} else {
					a.natural[k] = max(a.natural[k], n)
				}
			}
		}
		a.natural[0] = max(floor, a.natural[0]+in[0]+in[2])
		a.natural[1] += in[1] + in[3]
		if a.natural[0] > math.MaxInt32 || a.natural[1] > math.MaxInt32 {
			return nil, fmt.Errorf("%s child flow exceeds signed coordinates", w.Name)
		}
		a.minimum = [2]int{max(floor, in[0]+in[2]), in[1] + in[3]}
		entries[i] = a
	}
	result := make(map[uint64]panelPlacement)
	for _, w := range scr.Widgets {
		kids := children[w.Name]
		if w.Name == "" || len(kids) == 0 {
			continue
		}
		r := w.Rect
		if p, ok := result[w.Allocation()]; ok {
			r = p.rect
		}
		in := margins[w.Name]
		b := screenAttachmentBox{vertical: w.Vertical, scroll: w.Scroll, client: gfc.Rect{Width: int32(max(0, int(r.Width)-in[0]-in[2])), Height: int32(max(0, int(r.Height)-in[1]-in[3]))}}
		if b.scroll && w.NamedStyle.Name != "" {
			var e error
			b.bar, e = w.NamedStyle.ScrollPanelBarExtent()
			if e != nil {
				return nil, e
			}
		}
		for _, j := range kids {
			entry := entries[j]
			if entry.widget.Kind == "TextList" && b.client.Width > 0 {
				var e error
				entry.natural, e = s.textListPreferred(entry.widget, b.client.Width)
				if e != nil {
					return nil, e
				}
				entries[j] = entry
			}
			b.entries = append(b.entries, entry)
		}
		rects, _, e := b.arrange()
		if e != nil {
			return nil, e
		}
		for k, j := range kids {
			result[scr.Widgets[j].Allocation()] = panelPlacement{rects[k], entries[j]}
		}
	}
	return result, nil
}
