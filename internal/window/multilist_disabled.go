//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"time"
)

type disabledCellPaint struct {
	key disabledCellID
	*multiCellPaint
	alpha uint8
}

func (s *scene) bindDisabledCell(parent nodeRef, owner uint64, v gfc.ScreenWidget, cell gfc.CellPlacement, report *SceneReport) error {
	key := disabledCellID{owner, v.Allocation(), cell.Item.Birth()}
	state, ok := s.disabledCells[key]
	if !ok {
		return fmt.Errorf("missing candidate disabled cell %v", key)
	}
	skin, err := v.NamedStyle.MultiListDisabledSkin(v.Multi.ItemWidth, cell.Bounds.Width)
	if err != nil {
		return err
	}
	if skin.Present != state.present {
		return fmt.Errorf("disabled skin presence changed during candidate build")
	}
	paint, err := s.prepareCellPaint(parent, skin, cell.Bounds, report)
	if err != nil {
		return err
	}
	p := &disabledCellPaint{key: key, multiCellPaint: paint}
	if err := p.paint(s, state); err != nil {
		return err
	}
	s.tree.disabledCells = append(s.tree.disabledCells, p)
	return s.err
}

func (p *disabledCellPaint) paint(s *scene, state disabledCellState) error {
	alpha, visible := state.factor()
	if err := p.paintFactor(s, [4]uint8{0, 0, 0, alpha}, visible); err != nil {
		return err
	}
	p.alpha = alpha
	return nil
}

func (w *Window) advanceDisabledCells(now time.Time) error {
	dt := w.disabledCells.tick(now)
	if w.gui == nil {
		return nil
	}
	if (len(w.gui.disabledCells) > 0 || len(w.gui.pulseCells) > 0) && w.disabledCells.frame != w.gui.frame {
		return fmt.Errorf("disabled cell clock has not accepted current frame")
	}
	s := scene{w: w, tree: w.gui}
	if m := w.gui.tabMount; m != nil {
		for i := range m.checkedBrushes {
			if err := m.checkedBrushes[i].advance(&s, dt); err != nil {
				return err
			}
		}
	}
	for _, p := range w.gui.disabledCells {
		state, ok := w.disabledCells.cells[p.key]
		if !ok {
			return fmt.Errorf("retired disabled cell binding %v", p.key)
		}
		if err := p.paint(&s, state); err != nil {
			return err
		}
	}
	for _, p := range w.gui.pulseCells {
		state, ok := w.disabledCells.pulses[p.key]
		if !ok {
			return fmt.Errorf("retired pulse cell binding %v", p.key)
		}
		if err := p.paint(&s, state); err != nil {
			return err
		}
	}
	return s.err
}
