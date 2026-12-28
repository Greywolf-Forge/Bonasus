//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
)

type pulseCellPaint struct {
	key          disabledCellID
	border, fill *multiCellPaint
	fillFirst    bool
}

func (s *scene) bindPulseCell(parent nodeRef, owner uint64, v gfc.ScreenWidget, cell gfc.CellPlacement, report *SceneReport) error {
	key := disabledCellID{owner, v.Allocation(), cell.Item.Birth()}
	state, ok := s.pulseCells[key]
	if !ok || state.border.phase == 3 && state.fill.phase == 3 {
		return nil
	}
	border, fill, err := v.NamedStyle.MultiListPulseSkins(v.Multi.ItemWidth, cell.Bounds.Width)
	if err != nil {
		return err
	}
	if border.Present != state.border.present || fill.Present != state.fill.present {
		return fmt.Errorf("pulse skin presence changed during candidate build")
	}
	p := &pulseCellPaint{key: key, fillFirst: state.fillFirst}

	if state.fillFirst {
		p.fill, err = s.prepareCellPaint(parent, fill, cell.Bounds, report)
		if err != nil {
			return err
		}
		p.border, err = s.prepareCellPaint(parent, border, cell.Bounds, report)
	} else {
		p.border, err = s.prepareCellPaint(parent, border, cell.Bounds, report)
		if err != nil {
			return err
		}
		p.fill, err = s.prepareCellPaint(parent, fill, cell.Bounds, report)
	}
	if err != nil {
		return err
	}
	if err = p.paint(s, state); err != nil {
		return err
	}
	s.tree.pulseCells = append(s.tree.pulseCells, p)
	return s.err
}
func (p *pulseCellPaint) paint(s *scene, state pulseCellState) error {
	if p.fillFirst != state.fillFirst {
		return fmt.Errorf("pulse binding insertion order changed")
	}
	color, visible := state.border.factor()
	if err := p.border.paintFactor(s, color, visible); err != nil {
		return err
	}
	color, visible = state.fill.factor()
	return p.fill.paintFactor(s, color, visible)
}
