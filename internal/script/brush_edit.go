//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
	"errors"
)

func (r *Runtime) destroyEdit() error {
	b := r.brush
	if b.edit == 0 {
		return nil
	}
	if _, err := r.tabs.Invoke(b.edit, "destroy", nil); err != nil {
		return err
	}
	b.retired[b.edit] = false
	b.edit = 0
	return nil
}

type editPalette struct {
	page            session.BrushPage
	query, callback string
}

var cityLinks = []editPalette{
	{session.WBReligion, "WorldBuilderHasReligion", "WorldBuilderOnWBEditReligionSelected"},
	{session.WBHolyCity, "WorldBuilderHasHolyCity", "WorldBuilderOnWBEditHolyCitySelected"},
	{session.WBCorporation, "WorldBuilderHasCorporation", "WorldBuilderOnWBEditCorporationSelected"},
	{session.WBHeadquarters, "WorldBuilderHasHeadquarters", "WorldBuilderOnWBEditHeadquartersSelected"},
}

func (r *Runtime) readBrushChecks(query string, items []gfc.Brush) error {
	for i, item := range items {
		v, e := r.CallTupleInt("CvScreensInterface", query, int64(item.ID))
		if e != nil {
			return e
		}
		items[i].Checked = v != 0
	}
	return nil
}
func (r *Runtime) editLists(tab int32, defs []editPalette) error {
	lists := make([]gfc.BrushList, len(defs))
	for i, def := range defs {
		data, e := session.BrushPalette(r.provider, def.page)
		if e != nil {
			return e
		}
		if e = r.readBrushChecks(def.query, data[0]); e != nil {
			return e
		}
		lists[i] = gfc.BrushList{ID: int32(i), Items: data[0], Callback: def.callback, Sticky: true}
	}
	return r.tabs.AttachBrushes(r.brush.edit, tab, "", lists)
}

func (r *Runtime) fillEdit(unit bool) error {
	id := r.brush.edit
	if id == 0 {
		return nil
	}
	key := "TXT_KEY_WB_BUILDINGS"
	def := editPalette{session.WBCityBuilding, "WorldBuilderHasBuilding", "WorldBuilderOnWBEditBrushSelected"}
	if unit {
		key = "TXT_KEY_WB_PROMOTIONS"
		def = editPalette{session.WBPromotion, "WorldBuilderHasPromotion", "WorldBuilderOnWBEditBrushSelected"}
	}
	title, e := r.textCatalog.Plain(key)
	if e != nil {
		return e
	}
	tab, e := r.tabs.ToolSection(id, title)
	if e != nil {
		return e
	}
	if e = r.editLists(tab, []editPalette{def}); e != nil {
		return e
	}
	if !unit {
		if tab == 0 {
			return errors.New("city editor requires an authored form before its palette")
		}
		if e = r.editLists(0, cityLinks); e != nil {
			return e
		}
	}
	return r.tabs.ToolVisible(id, true)
}

func (r *Runtime) refreshEdit(name string, paired bool) error {
	index := 0
	if name == "refreshWBEditCtrlCorporationButtons" {
		index = 2
	}
	if paired {
		index++
	}
	id := r.brush.edit
	t, e := r.tabs.ToolState(id)
	if e != nil {
		return e
	}
	if len(t.Sections) == 0 || index >= len(t.Sections[0].Lists) {
		return errors.New("missing linked edit palette")
	}
	lists := t.Sections[0].Lists
	if e = r.readBrushChecks(cityLinks[index].query, lists[index].Items); e != nil {
		return e
	}
	return r.tabs.AttachBrushes(id, 0, "", lists)
}
