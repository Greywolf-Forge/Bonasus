// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/gfc/theme"
)

func ChooserColumns(available int32) ([3]int32, error) {
	dimensions := []TableWeightedDimension{{-3, 10, math.MaxInt32}, {-1, 10, math.MaxInt32}, {-2, 10, math.MaxInt32}}
	widths, err := ResolveTableWeighted(available, dimensions)
	if err != nil {
		return [3]int32{}, err
	}
	return [3]int32{widths[0], widths[1], widths[2]}, nil
}

func ChooserOuter(parent Rect, inGame bool) (Rect, error) {
	if !validChooserRect(parent) {
		return Rect{}, errors.New("invalid chooser parent bounds")
	}
	ratio := 0.85
	if inGame {
		ratio = 0.75
	}

	scale := func(size int32) int32 { return int32(float32(float64(size) * ratio)) }
	outer := Rect{Width: scale(parent.Width), Height: scale(parent.Height)}
	if outer.Width <= 0 || outer.Height <= 0 {
		return Rect{}, errors.New("empty chooser wrapper")
	}

	outer.X = parent.X + (parent.Width-outer.Width)/2
	outer.Y = parent.Y + (parent.Height-outer.Height)/2
	if inGame {
		outer.X = parent.X + (parent.Width/2 - outer.Width/2)
		outer.Y = parent.Y + (parent.Height/2 - outer.Height/2)
	}
	return outer, nil
}

func validChooserRect(r Rect) bool {
	return r.Width > 0 && r.Height > 0 &&
		int64(r.X)+int64(r.Width)-1 <= math.MaxInt32 && int64(r.Y)+int64(r.Height)-1 <= math.MaxInt32
}

type ChooserFrame struct{ Client, TitleArea, Close, MaxRestore, Image Rect }

func MainChooserFrame(outer Rect, mainTitleHeight int32) (ChooserFrame, error) {
	if !validChooserRect(outer) || mainTitleHeight <= 0 || outer.Width <= 56 || int64(outer.Height) <= 44+int64(mainTitleHeight) {
		return ChooserFrame{}, errors.New("invalid main panel chooser measurements")
	}
	return ChooserFrame{TitleArea: Rect{outer.X + 28, outer.Y + 16, outer.Width - 56, mainTitleHeight}, Client: Rect{outer.X + 20, outer.Y + 24 + mainTitleHeight, outer.Width - 40, outer.Height - 44 - mainTitleHeight}}, nil
}

func TitledWindowDocks(outer Rect, skin theme.TitledWindowPaint) (client, title Rect, err error) {
	invalid := errors.New("invalid Window title or client bounds")
	if !validChooserRect(outer) || skin.BarHeight <= 0 || skin.BarHeight >= int(outer.Height) {
		return Rect{}, Rect{}, invalid
	}
	inset := func(r Rect, m [4]int) (Rect, error) {
		for _, v := range m {
			if v < 0 || v > math.MaxInt32 {
				return Rect{}, invalid
			}
		}
		if m[0]+m[2] >= int(r.Width) || m[1]+m[3] >= int(r.Height) {
			return Rect{}, invalid
		}
		return Rect{r.X + int32(m[0]), r.Y + int32(m[1]), r.Width - int32(m[0]+m[2]), r.Height - int32(m[1]+m[3])}, nil
	}
	h := int32(skin.BarHeight)
	title, err = inset(Rect{outer.X, outer.Y, outer.Width, h}, skin.BarMargin)
	if err != nil {
		return Rect{}, Rect{}, err
	}
	client, err = inset(Rect{outer.X, outer.Y + h, outer.Width, outer.Height - h}, skin.FrameMargin)
	return
}

func WorldChooserFrame(outer Rect, skin theme.TitledWindowPaint, items theme.ChooserTitleMetrics, iw, ih int32) (ChooserFrame, error) {
	client, bar, e := TitledWindowDocks(outer, skin)
	if e != nil {
		return ChooserFrame{}, e
	}
	left := int64(iw) + int64(items.ImageSpacing)
	right := int64(items.LabelSpacing) + int64(items.ActionWidth) + int64(items.ActionSpacing) + int64(items.CloseWidth)
	if iw <= 0 || ih <= 0 || ih > bar.Height || items.ImageSpacing < 0 || items.LabelSpacing < 0 || items.ActionSpacing < 0 || items.ActionWidth <= 0 || items.CloseWidth <= 0 || left+right >= int64(bar.Width) {
		return ChooserFrame{}, errors.New("invalid chooser title items")
	}
	closeX := bar.X + (bar.Width - items.CloseWidth)
	return ChooserFrame{
		Client:     client,
		TitleArea:  Rect{bar.X + int32(left), bar.Y, bar.Width - int32(left+right), bar.Height},
		Image:      Rect{bar.X, bar.Y + (bar.Height-ih)/2, iw, ih},
		Close:      Rect{closeX, bar.Y, items.CloseWidth, bar.Height},
		MaxRestore: Rect{closeX - items.ActionSpacing - items.ActionWidth, bar.Y, items.ActionWidth, bar.Height},
	}, nil
}

type ChooserRows struct{ Path, Selection, Name, Type Rect }

func PlaceChooserRows(client Rect, pathHeight, nameHeight, typeHeight int32) (ChooserRows, error) {
	const margin = 8
	if !validChooserRect(client) || client.Width <= 2*margin || pathHeight <= 0 || nameHeight <= 0 || typeHeight <= 0 ||
		int64(client.Height) <= int64(pathHeight)+int64(nameHeight)+int64(typeHeight)+5*margin {
		return ChooserRows{}, errors.New("chooser client smaller than its row queries")
	}
	row := func(y, h int32) Rect { return Rect{client.X + margin, client.Y + y, client.Width - 2*margin, h} }
	path := row(margin, pathHeight)
	ty := client.Height - margin - typeHeight
	name := row(ty-margin-nameHeight, nameHeight)
	top := 2*margin + pathHeight
	selection := Rect{client.X, client.Y + top, client.Width, ty - 2*margin - nameHeight - top}
	return ChooserRows{path, selection, name, row(ty, typeHeight)}, nil
}

func ChooserInitialSplit(clientWidth, dividerWidth int32) (int32, error) {
	if dividerWidth < 0 || clientWidth < dividerWidth {
		return 0, errors.New("invalid chooser split width")
	}
	const sourceRatio = float32(.35)
	available := clientWidth - dividerWidth

	product := float32(float64(available) * float64(sourceRatio))
	return int32(float32(product + 0.5)), nil
}

type ChooserTables struct {
	Folders, Divider, Files, FolderHeader, FileViewport Rect
	FolderViewport, FileBody                            Rect
	FileHeaders                                         [3]Rect
}

func ChooserSplitTables(panel Rect, firstExtent, dividerWidth, scrollbarWidth int32, metrics [2]theme.TableMetrics) (ChooserTables, error) {
	if !validChooserRect(panel) || firstExtent <= 0 || dividerWidth < 0 || scrollbarWidth < 0 ||
		int64(firstExtent)+int64(dividerWidth) >= int64(panel.Width) {
		return ChooserTables{}, errors.New("chooser split exceeds its table viewport")
	}
	folders := Rect{panel.X, panel.Y, firstExtent, panel.Height}
	divider := Rect{panel.X + firstExtent, panel.Y, dividerWidth, panel.Height}
	files := Rect{divider.X + divider.Width, panel.Y, panel.Width - firstExtent - dividerWidth, panel.Height}
	var header, body [2]Rect
	for i, pane := range [...]Rect{folders, files} {
		m := metrics[i]
		if m.HeaderHeight <= 0 || m.HeaderHeight > math.MaxInt32 {
			return ChooserTables{}, errors.New("invalid chooser table header")
		}
		for _, n := range m.Border {
			if n < 0 || n > math.MaxInt32 {
				return ChooserTables{}, errors.New("invalid chooser table border")
			}
		}
		r := TableViewport(m, true, int(pane.Width), int(pane.Height))
		if r.Width <= 0 || r.Height <= 0 {
			return ChooserTables{}, errors.New("chooser table docks leave no body")
		}
		r.X += pane.X
		r.Y += pane.Y
		body[i] = r
		header[i] = Rect{r.X, r.Y - int32(m.HeaderHeight), r.Width, int32(m.HeaderHeight)}
	}
	viewport := body[1]
	viewport.Width -= scrollbarWidth
	if viewport.Width <= 0 {
		return ChooserTables{}, errors.New("chooser scrollbar exceeds file client")
	}
	widths, err := ChooserColumns(viewport.Width)
	if err != nil {
		return ChooserTables{}, err
	}
	out := ChooserTables{Folders: folders, Divider: divider, Files: files,
		FolderHeader: header[0], FolderViewport: body[0], FileBody: body[1], FileViewport: viewport}
	x := int64(viewport.X)
	for i, width := range widths {
		if x+int64(width)-1 > math.MaxInt32 {
			return ChooserTables{}, errors.New("chooser table column exceeds coordinate range")
		}
		out.FileHeaders[i] = Rect{int32(x), header[1].Y, width, header[1].Height}
		x += int64(width)
	}
	return out, nil
}
