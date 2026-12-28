package gfc

func (f *Frame) RenderInterfaceOnly() bool {
	if f == nil {
		return false
	}
	for _, s := range f.screens {
		if !s.mainSlot && s.Active && s.InterfaceOnly {
			return true
		}
	}
	return false
}

func sameWidgetBranch(old, now *Screen, a, b ScreenWidget, hover bool) bool {

	if old.RootHidden || now.RootHidden || old.rootRevision != now.rootRevision || a.HitTest == 3 || b.HitTest == 3 {
		return false
	}
	for {
		if a.Hidden || b.Hidden || !hover && (a.Disabled || b.Disabled) || a.HitTest == 4 || b.HitTest == 4 || a.incarnation != b.incarnation || a.Parent != b.Parent {
			return false
		}
		if a.Parent == "" {
			return true
		}
		i, before := old.named[a.Parent]
		j, after := now.named[b.Parent]
		if a.Parent == "Background" {

			before = before && i < old.inputSlot(-1, a)
			after = after && j < now.inputSlot(-1, b)
			if !before || !after {
				return before == after
			}
		}
		if !before || !after {
			return false
		}
		a, b = old.Widgets[i], now.Widgets[j]
	}
}
