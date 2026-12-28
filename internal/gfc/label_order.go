package gfc

type LabelOrder struct {
	Screen        uint64
	Previous      []int
	Labels        []ScreenWidget
	EndTurnStates []ScreenWidget
}

func (f *Frame) LabelOrderSince(previous *Frame) *LabelOrder {
	if !f.SameOwner(previous) || previous.revision+1 != f.revision {
		return nil
	}
	return f.labelOrder
}

func (f *Frame) movedRootLabels(base *Frame, o *Owner, id uint64) *LabelOrder {
	if len(o.shiftedLeaves) != 1 || len(o.paint) == 0 {
		return nil
	}
	prior, now := base.screens[id], f.screens[id]
	if !now.Active || prior.activation != now.activation || len(prior.Widgets) != len(now.Widgets) {
		return nil
	}
	count := len(now.Widgets)
	oldMoved := make(map[int]bool, len(o.paint))
	var eyes []ScreenWidget
	for key := range o.paint {
		if key.Owner != id || key.help {
			return nil
		}
		w := prior.Widgets[key.Index]
		index, found := now.named[w.Name]
		if !found {
			return nil
		}
		other := now.Widgets[index]
		if w.allocation == other.allocation {
			if w.EndTurnButton {
				w.EndState, w.EndRevision = other.EndState, other.EndRevision
				w.HiddenEndState, w.HiddenEndRevision = other.HiddenEndState, other.HiddenEndRevision
				eyes = append(eyes, other)
			}

			if w != other {
				return nil
			}
			continue
		}
		if w.Parent != "" || w.Kind != "Label" || w.Hidden || !prior.retainedLeaf(key.Index) {
			return nil
		}
		w.Text, w.allocation, w.incarnation = other.Text, other.allocation, other.incarnation
		if w != other {
			return nil
		}
		oldMoved[key.Index] = true
	}
	start := count - len(oldMoved)
	if len(oldMoved) == 0 {
		return nil
	}
	for i := range oldMoved {
		if now.named[prior.Widgets[i].Name] < start {
			return nil
		}
	}
	order := &LabelOrder{Screen: id, Previous: make([]int, count), Labels: now.Widgets[start:], EndTurnStates: eyes}
	pos := 0
	for i, w := range prior.Widgets {
		if oldMoved[i] {
			order.Previous[now.named[w.Name]] = i
			continue
		}
		if pos >= start || now.Widgets[pos].allocation != w.allocation {
			return nil
		}
		order.Previous[pos] = i
		pos++
	}
	return order
}
