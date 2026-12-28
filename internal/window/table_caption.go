//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tableCaptionKey struct {
	screen, activation uint64
	table              string
	cell               gfc.TablePosition
}
type tableCaptionStyle struct {
	text, smallTag, largeTag string
	rect                     gfc.Rect
	align                    int32
	style                    theme.Style
	font                     *titleFont
	defaultFont              theme.FontFace
	generation               uint64
	ink                      theme.TableCaptionInk
	dynamic                  bool
}
type tableCaption struct {
	paint      tableCaptionStyle
	box, label nodeRef
}

func (s *scene) drawTableCaption(box nodeRef, key tableCaptionKey, paint tableCaptionStyle, group *tableInkGroup) {
	paint.ink, paint.dynamic = group.ink, group.pending != ""
	var label nodeRef
	if prev := s.previous; prev != nil && s.tree.frame.SameOwner(prev.frame) && key.table != "" {
		if old, ok := prev.tableCaptions[key]; ok && !paint.dynamic && paint == old.paint {
			label = old.label
			s.tree.transfers = append(s.tree.transfers, subtreeTransfer{container: label, from: old.box, to: box, kind: transferTableCaption})
		}
	}
	if label == nil {
		label = s.tableLabel(box, paint.font)

		group.bind(s, label, paint.text, paint.align)

		r := paint.rect
		height := 0
		if paint.font != nil && r.Height > 0 {

			probe := paint.font.probe
			s.set(probe, "set_autowrap_mode", 0)
			s.setFaceCaption(probe, paint.text, 1, paint.style)
			height = s.integer(probe, "get_content_height")
		}
		if s.err != nil {
			return
		}
		if height < 0 || height > math.MaxInt32 {
			s.err = errors.New("table caption height outside GFC coordinates")
			return
		}
		if height > int(r.Height) {
			r.Y += int32((int(r.Height)+1)/2 - (height+1)/2)
			r.Height = int32(height)
		}
		s.place(label, r)
	}
	if key.table != "" && s.err == nil {
		if s.tree.tableCaptions == nil {
			s.tree.tableCaptions = make(map[tableCaptionKey]tableCaption)
		}
		s.tree.tableCaptions[key] = tableCaption{paint, box, label}
	}
}

func cellCaption(cell gfc.TableCell) string {
	if cell.Kind == gfc.TableSimpleItem {
		return cell.Text
	}
	return tableCaptionText(cell.Text)
}

func tableCaptionText(text string) string { return "<font=2>" + text + "</font>" }
