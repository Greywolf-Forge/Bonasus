//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
	"errors"
	"fmt"
	"slices"
)

const (
	advancedBrush = iota
	playerBrush
	mapBrush
)

var toolTitles = [...]string{"TXT_KEY_GAME_OPTION_ADVANCED_START", "TXT_KEY_WB_PLAYER_MODE", "TXT_KEY_WB_MAP_MODE"}

type brushWindows struct {
	ids            [3]uint64
	edit           uint64
	diplomacy      uint64
	savedDiplomacy gfc.Rect
	retired        map[uint64]bool
	advanced       bool
	idsByName      map[string][]int32
}

func (r *Runtime) retireBrush(i int) error {
	b := r.brush
	if id := b.ids[i]; id != 0 {
		t, e := r.tabs.ToolState(id)
		if e != nil {
			return e
		}
		b.retired[id] = !t.Hidden
		if _, e = r.tabs.Invoke(id, "destroy", nil); e != nil {
			return e
		}
		b.ids[i] = 0
	}
	return nil
}
func (r *Runtime) createBrush(i int) error {
	b := r.brush
	title, e := r.textCatalog.Plain(toolTitles[i])
	if e != nil {
		return e
	}
	b.ids[i], e = r.tabs.CreateTool(title)
	return e
}
func (r *Runtime) placeBrushes() error {
	for i, id := range r.brush.ids {
		bounds := gfc.Rect{X: 0, Y: 0, Width: 315, Height: 235}
		if i == advancedBrush {
			bounds = gfc.Rect{X: 290, Y: r.tabs.ClientHeight() - 175, Width: 500, Height: 180}
		}
		if e := r.tabs.ToolBounds(id, bounds); e != nil {
			return e
		}
	}
	return nil
}
func (r *Runtime) builderPhase(phase session.BuilderPhase, advanced bool) error {
	return r.uiCall(func() error {
		switch phase {
		case session.OpenBuilder:
			if r.brush != nil {
				return errors.New("WorldBuilder tools already exist")
			}
			r.brush = &brushWindows{retired: map[uint64]bool{}, advanced: advanced, idsByName: make(map[string][]int32)}
			for i := range r.brush.ids {
				if e := r.createBrush(i); e != nil {
					return e
				}
			}
		case session.FillMapBrushes:
			if r.brush == nil {
				return errors.New("missing WorldBuilder tool owner")
			}
			return r.populateBrush(mapBrush)
		case session.CloseBuilder:
			if r.brush == nil {
				return nil
			}
			for _, id := range r.brush.ids {
				if _, e := r.tabs.Invoke(id, "destroy", nil); e != nil {
					return e
				}
			}
			if e := r.destroyEdit(); e != nil {
				return e
			}
			if e := r.destroyDiplomacy(); e != nil {
				return e
			}
			r.brush = nil
		}
		return nil
	})
}

type brushProducer struct {
	page        session.BrushPage
	getter, key string
	lists       []string
}

var brushPages = [...][]brushProducer{
	{{session.ASCity, "ASCity", "TXT_KEY_WB_AS_CITIES", []string{"ASCity", "ASBuildings", "ASAutomate"}}, {session.ASUnit, "ASUnit", "TXT_KEY_WB_AS_UNITS", nil}, {session.ASImprovement, "ASImprovements", "TXT_KEY_WB_AS_IMPROVEMENTS", []string{"ASRoutes", "ASImprovements"}}, {session.ASVisibility, "ASVisibility", "TXT_KEY_WB_AS_VISIBILITY", nil}, {session.ASTech, "ASTech", "TXT_KEY_WB_AS_TECH", nil}},
	{{session.WBUnit, "Unit", "TXT_KEY_WB_UNITS", nil}, {session.WBBuilding, "Building", "TXT_KEY_WB_BUILDINGS", nil}, {session.WBTech, "Technology", "TXT_KEY_WB_TECHNOLOGIES", nil}},
	{{session.WBImprovement, "Improvement", "TXT_KEY_WB_IMPROVEMENTS", []string{"Improvement"}}, {session.WBBonus, "Bonus", "TXT_KEY_WB_BONUSES", []string{"Bonus"}}, {session.WBTerrain, "Terrain", "TXT_KEY_WB_TERRAINS", []string{"Terrain", "Feature", "PlotType", "Route"}}, {session.WBTerritory, "Territory", "TXT_KEY_WB_TERRITORY", []string{"Territory"}}},
}
var brushSelected = [...]string{"WorldBuilderOnAdvancedStartBrushSelected", "WorldBuilderOnNormalPlayerBrushSelected", "WorldBuilderOnNormalMapBrushSelected"}

func (r *Runtime) populateBrush(which int) error {
	b := r.brush
	id := b.ids[which]
	if which == playerBrush && b.advanced {
		return nil
	}
	ordinal := func(name string) (int32, error) {
		result, e := r.invokeSDK("CvScreensInterface", name, nil, session.ScalarCall)
		if e != nil {
			return -1, e
		}
		if !result.Written {
			return -1, nil
		}
		return result.Value, nil
	}
	for _, page := range brushPages[which] {
		tab, e := ordinal("WorldBuilderGet" + page.getter + "TabID")
		if e != nil {
			return e
		}
		if tab < 0 {
			label, e := r.textCatalog.Plain(page.key)
			if e != nil {
				return e
			}
			if tab, e = r.tabs.ToolSection(id, label); e != nil {
				return e
			}
		}
		data, e := session.BrushPalette(r.provider, page.page)
		if e != nil {
			return e
		}
		lists := make([]gfc.BrushList, max(1, len(page.lists)))
		for i := range lists {
			if i < len(page.lists) {
				lists[i].ID, e = ordinal("WorldBuilderGet" + page.lists[i] + "ListID")
				if e != nil {
					return e
				}
			}
			lists[i].Items = data[i]
			if page.page == session.WBTech {
				lists[i].Sticky = true
				if e = r.readBrushChecks("WorldBuilderHasTech", lists[i].Items); e != nil {
					return e
				}
			}
			if which == advancedBrush {
				name := ""
				switch {
				case page.page == session.ASUnit:
					name = "getASUnit"
				case page.page == session.ASCity && i == 1:
					name = "getASBuilding"
				case page.page == session.ASImprovement && i == 0:
					name = "getASRoute"
				case page.page == session.ASImprovement && i == 1:
					name = "getASImprovement"
				}
				if name != "" {
					values := make([]int32, len(data[i]))
					for j, item := range data[i] {
						values[j] = item.ID
					}
					b.idsByName[name] = values
				}
			}
		}
		if e = r.tabs.AttachBrushes(id, tab, brushSelected[which], lists); e != nil {
			return e
		}
	}
	if which == advancedBrush {
		for i, k := range b.ids {
			if e := r.tabs.ToolVisible(k, i == advancedBrush); e != nil {
				return e
			}
		}
	} else if !b.advanced {
		return r.tabs.ToolVisible(id, true)
	}
	return nil
}
func (r *Runtime) brushCall(id uint64, name string, args []any) (uint64, error) {
	switch name {
	case "getASUnit", "getASBuilding", "getASRoute", "getASImprovement":

		index := args[0].(int32)
		if index < 0 {
			return 0, errors.New("negative Advanced Start palette index")
		}
		if r.brush != nil {
			v := r.brush.idsByName[name]
			if int(index) < len(v) {
				return uint64(uint32(v[index])), nil
			}
		}
		return uint64(^uint32(0)), nil
	}
	if r.brush == nil {
		return 0, fmt.Errorf("WorldBuilder tool %s requested outside its manager", name)
	}
	b := r.brush
	switch name {
	case "initWBDiplomacyCtrl":

		if err := r.destroyDiplomacy(); err != nil {
			return 0, err
		}
		dialog, err := r.tabs.Invoke(0, "create", args)
		if err != nil {
			return 0, err
		}
		b.diplomacy = dialog
		return 0, nil
	case "destroyWBDiplomacyCtrl":
		return 0, r.destroyDiplomacy()
	case "getWBToolDiplomacyTabCtrl":
		return b.diplomacy, nil
	case "saveDiplomacySettings":

		bounds, err := r.tabs.TabWindowBounds(b.diplomacy)
		if err != nil {
			return 0, err
		}
		b.savedDiplomacy = bounds
		return 0, nil
	case "setDiplomacySettings":
		return 0, r.tabs.RestoreTabWindow(b.diplomacy, b.savedDiplomacy)
	case "initWBToolEditCtrl":
		if e := r.destroyEdit(); e != nil {
			return 0, e
		}
		title, e := r.textCatalog.Plain("TXT_KEY_WB_WORLD_BUILDER_EDIT_CONTROL")
		if e != nil {
			return 0, e
		}
		b.edit, e = r.tabs.CreateToolWithFlags(title, [2]bool{true, false})
		return 0, e
	case "getWBToolEditTabCtrl":
		return b.edit, nil
	case "initWBToolEditCtrlTab":
		return 0, r.fillEdit(args[0].(bool))
	case "refreshWBEditCtrlReligionButtons", "refreshWBEditCtrlCorporationButtons":
		return 0, r.refreshEdit(name, args[0].(bool))
	case "initWBToolPlayerControl":
		old, e := r.tabs.ToolState(b.ids[playerBrush])
		if e != nil {
			return 0, e
		}
		if e = r.retireBrush(playerBrush); e != nil {
			return 0, e
		}
		if e = r.createBrush(playerBrush); e != nil {
			return 0, e
		}
		return 0, r.tabs.ToolBounds(b.ids[playerBrush], old.Bounds)
	case "initWBToolAdvancedStartControl":
		clear(b.idsByName)
		for _, i := range []int{advancedBrush, mapBrush, playerBrush} {
			if e := r.retireBrush(i); e != nil {
				return 0, e
			}
		}
		for i := range b.ids {
			if e := r.createBrush(i); e != nil {
				return 0, e
			}
		}
		return 0, r.placeBrushes()
	case "getWBToolNormalPlayerTabCtrl":
		return b.ids[playerBrush], nil
	case "getWBToolNormalMapTabCtrl":
		return b.ids[mapBrush], nil
	case "getWBToolAdvancedStartTabCtrl":
		return b.ids[advancedBrush], nil
	case "addWBPlayerControlTabs":
		return 0, r.populateBrush(playerBrush)
	case "addWBAdvancedStartControlTabs":
		return 0, r.populateBrush(advancedBrush)
	case "setWBInitialCtrlTabPlacement":
		return 0, r.placeBrushes()
	}
	if id != 0 && id == b.diplomacy {
		if name == "destroy" {
			return 0, r.destroyDiplomacy()
		}
		return r.tabs.Invoke(id, name, args)
	}
	if id != 0 && id == b.edit {
		switch name {
		case "destroy":
			return 0, r.destroyEdit()
		case "setNumColumns", "addTabSection":
			return r.tabs.Invoke(id, name, args)
		}
	} else if !slices.Contains(b.ids[:], id) {
		if name == "destroy" {
			return r.tabs.Invoke(id, name, args)
		}
		if enabled, ok := b.retired[id]; ok && name == "isEnabled" {
			if enabled {
				return 1, nil
			}
			return 0, nil
		}
		return 0, errors.New("retired WorldBuilder control")
	}
	switch name {
	case "enable":
		return 0, r.tabs.ToolVisible(id, args[0].(bool))
	case "isEnabled", "getActiveTab":
		t, e := r.tabs.ToolState(id)
		if e != nil {
			return 0, e
		}
		if name == "getActiveTab" {
			return uint64(t.Active), nil
		}
		if !t.Hidden {
			return 1, nil
		}
		return 0, nil
	case "setNumColumns":
		return 0, r.tabs.ToolColumns(id, args[0].(int32))
	case "setActiveTab":
		return 0, r.tabs.ToolPage(id, args[0].(int32))
	case "addTabSection":
		v, e := r.tabs.ToolSection(id, args[0].(string))
		return uint64(v), e
	}
	return 0, fmt.Errorf("unknown WorldBuilder method %s", name)
}

func (r *Runtime) destroyDiplomacy() error {
	if id := r.brush.diplomacy; id != 0 {
		if _, err := r.tabs.Invoke(id, "destroy", nil); err != nil {
			return err
		}
		r.brush.diplomacy = 0
	}
	return nil
}
