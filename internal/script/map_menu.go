//go:build bts319 && linux && amd64 && cgo

package script

import (
	"fmt"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/session"
)

type MapMenuEntry struct {
	Name, Description, Error    string
	Advanced, Climate, SeaLevel bool
	Hidden                      int
	Options                     []MapOption
}

func (r *Runtime) MapMenu(c *assets.Catalog, inspectAdvanced bool) ([]MapMenuEntry, error) {
	sources, e := c.MapSources()
	if e != nil {
		return nil, e
	}
	var items []MapMenuEntry
	for _, src := range sources {
		item := MapMenuEntry{Name: src.Name}
		if err := r.mapProperties(&item, src, c, inspectAdvanced); err != nil {
			item.Error = err.Error()
		}
		if err := session.Check(r.provider); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}
func (r *Runtime) mapProperties(m *MapMenuEntry, src assets.MapSource, c *assets.Catalog, inspectAdvanced bool) error {
	f, actual, e := c.PythonModule(m.Name)
	if e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if actual.Layer != src.Layer || actual.Path != src.Path {
		return fmt.Errorf("map module %s resolves to %s/%s", m.Name, actual.Layer, actual.Path)
	}
	if e = r.Import(m.Name); e != nil {
		return e
	}
	desc, e := r.invokeSDK(m.Name, "getDescription", nil, session.WideCall)
	if e != nil {
		return e
	}
	if desc.Written {
		m.Description = string(desc.Values)
		if strings.HasPrefix(m.Description, "TXT_KEY_") {
			m.Description, e = r.textCatalog.Plain(m.Description)
			if e != nil {
				return e
			}
		}
	}
	advanced, e := r.invokeSDK(m.Name, "isAdvancedMap", nil, session.ScalarCall)
	if e != nil {
		return e
	}
	m.Advanced = !advanced.Written || advanced.Value != 0
	if m.Advanced && !inspectAdvanced {
		return nil
	}
	if e := r.mapCapabilities(m); e != nil {
		return e
	}
	m.Options, m.Hidden, e = r.menuMapOptions(m.Name)
	return e
}

func (r *Runtime) StagingMap(c *assets.Catalog, name string) (MapMenuEntry, error) {
	var entry MapMenuEntry
	err := r.WithMap(c, name, func(m session.MapSettings) error {
		entry.Name, entry.Hidden = m.Module, m.Hidden
		if m.Hidden < 0 || m.Hidden > len(m.Defaults) {
			return fmt.Errorf("%s reports %d hidden out of %d options", name, m.Hidden, len(m.Defaults))
		}
		if err := r.mapCapabilities(&entry); err != nil {
			return err
		}
		var err error
		entry.Options, err = r.describeMapOptions(m.Module, int32(len(m.Defaults)), func(i int32) (int32, error) {
			return m.Defaults[i], nil
		})
		return err
	})
	return entry, err
}

func (r *Runtime) mapCapabilities(m *MapMenuEntry) error {
	for _, v := range []struct {
		key    string
		target *bool
	}{{"isClimateMap", &m.Climate}, {"isSeaLevelMap", &m.SeaLevel}} {
		res, e := r.invokeSDK(m.Name, v.key, nil, session.ScalarCall)
		if e != nil {
			return e
		}
		*v.target = !res.Written || res.Value != 0
	}
	return nil
}
