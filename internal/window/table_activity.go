//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func (t *DialogTree) paintTableActivity(ref gfc.ActivityRef, activity theme.TableActivity) error {
	if !t.current() {
		return errDialogTreeRetired
	}
	if ref.Screen == 0 || ref.Allocation == 0 || activity == theme.TableActivityUnknown || activity > theme.TableActive {
		return fmt.Errorf("invalid table activity projection %v/%d", ref, activity)
	}
	s := scene{w: t.window, tree: t}
	for _, inner := range t.tableInners {
		if inner.ref != ref || inner.activity == activity {
			continue
		}
		layers, pending, err := inner.style.ResolveTableInner(activity, inner.disabled)
		if err != nil {
			return err
		}
		if pending == inner.pending && slices.Equal(layers, inner.layers) && inner.paintedActivity == inner.activity {
			inner.activity, inner.paintedActivity = activity, activity
			continue
		}
		inner.activity, inner.layers, inner.pending, inner.dirty = activity, layers, pending, true
		if err := inner.refresh(&s); err != nil {
			return err
		}
		if !t.current() {
			return errDialogTreeRetired
		}
	}
	for _, table := range t.tableViews {
		if table.activityRef() != ref || table.activity == activity {
			continue
		}
		if table.refreshing {
			return fmt.Errorf("recursive table activity paint %v", ref)
		}
		table.activity, table.dirty = activity, true
		if err := table.refresh(&s); err != nil {
			return err
		}
		if !t.current() {
			return errDialogTreeRetired
		}
	}
	for _, row := range t.textListRows {
		if row.ref != ref || row.state.activity == activity {
			continue
		}
		key := row.state
		key.activity = activity
		if err := row.setState(&s, key); err != nil {
			return err
		}
		if !t.current() {
			return errDialogTreeRetired
		}
	}
	for _, g := range t.tableInks {
		if g.ref != ref {
			continue
		}
		previous, wasPending := g.ink.TextSourceAlpha, g.pending != ""
		if err := g.resolve(activity); err != nil {
			return err
		}
		for _, v := range g.labels {
			label := v.node
			if !t.current() {
				return errDialogTreeRetired
			}
			if g.pending != "" {
				s.set(label, "set_self_modulate", rgba{})
				continue
			}
			if wasPending || previous != g.ink.TextSourceAlpha {
				g.format(&s, v)
				if s.err != nil {
					return s.err
				}
				if !t.current() {
					return errDialogTreeRetired
				}
			}
			s.paintTableInk(label, g.ink)
			s.set(label, "set_self_modulate", rgba{1, 1, 1, 1})
		}
	}
	return s.err
}
