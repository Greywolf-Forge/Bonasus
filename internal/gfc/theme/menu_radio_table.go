package theme

import "fmt"

type RadioTableStyle struct {
	Table, Radio Style
	Art          Style
}

func (m MainStartTheme) RadioTable() (out RadioTableStyle, err error) {
	for _, entry := range []struct {
		name string
		dst  *Style
	}{
		{"Table_MainMenu_Style", &out.Table},
		{"Button_ToggleRadio_Style", &out.Radio},
	} {
		st, e := m.Panel.registry.Lookup(entry.name)
		if e != nil {
			return out, e
		}
		if st == nil {
			return out, fmt.Errorf("menu radio Table requires %s", entry.name)
		}
		*entry.dst = *st
	}
	return out, nil
}
