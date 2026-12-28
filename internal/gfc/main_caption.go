package gfc

func (f *Frame) MainRootText(name string) (string, bool) {
	if f != nil {
		for _, s := range f.screens {
			if s == nil || !s.mainSlot || !s.Active || s.RootHidden {
				continue
			}
			if i, ok := s.named[name]; ok {
				w := &s.Widgets[i]
				if w.Parent == "" && !w.Hidden {
					return w.Text, true
				}
			}
			break
		}
	}
	return "", false
}
