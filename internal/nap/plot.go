package nap

import (
	"bonasusx5/internal/assets"
	"errors"
	"fmt"
	"io/fs"
)

type PlotModel struct {
	Body, Freeze         *Rig
	BodyRef, FreezeRef   AssetRef
	BodyPath, FreezePath string
	FreezeSequence       *uint16
	Clip                 *Clip
	UnavailableAnimation string
	KFM, KF              AssetRef
	bindingRig           *Rig
}

func (m *PlotModel) Current(frozen bool) (*Rig, AssetRef, string, *Clip) {
	if frozen && m.Freeze != nil {
		return m.Freeze, m.FreezeRef, m.FreezePath, nil
	}
	return m.Body, m.BodyRef, m.BodyPath, m.Clip
}

func LoadWholeModel(c *assets.Catalog, selected string) (*PlotModel, error) {
	m := &PlotModel{BodyPath: selected}
	var e error
	m.Body, m.BodyRef, e = LoadRig(c, selected)
	if e != nil {
		return nil, e
	}
	return m, nil
}

type PlotAction struct {
	Manager     AssetRef
	Master      string
	File        *KFFile
	Sequence    *KFSequence
	Unavailable string
}

func LoadPlotAction(c *assets.Catalog, kfm string, id uint16) (*PlotAction, error) {
	result := new(PlotAction)
	if kfm == "" {
		return result, nil
	}
	manager, err := LoadKFM(c, kfm)
	if errors.Is(err, fs.ErrNotExist) {
		result.Unavailable = fmt.Sprintf("missing KFM %s", kfm)
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	result.Manager, result.Master = manager.AssetRef, manager.Master
	action, err := manager.Action(id)
	if errors.Is(err, ErrAbsentAction) {
		result.Unavailable = fmt.Sprintf("%s: %v", kfm, err)
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	result.File, result.Sequence, err = LoadKF(c, kfm, action)
	if errors.Is(err, fs.ErrNotExist) {
		result.Unavailable = fmt.Sprintf("missing KF %s for sequence %d", RelativeResource(kfm, action.File), id)
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

func LoadPlotModel(c *assets.Catalog, base, selected, kfm string, sequence uint16) (*PlotModel, error) {
	m, e := LoadWholeModel(c, selected)
	if e != nil {
		return nil, e
	}
	if len(base) < 4 {
		return nil, fmt.Errorf("invalid freeze source %q", base)
	}

	for _, i := range []uint16{sequence, 0} {
		name := fmt.Sprintf("%s_freeze%04d.nif", base[:len(base)-4], i)
		m.Freeze, m.FreezeRef, e = LoadRig(c, name)
		if e == nil {
			m.FreezePath = name
			value := i
			m.FreezeSequence = &value
			break
		}
		if !errors.Is(e, fs.ErrNotExist) {
			return nil, e
		}
		if i == 0 {
			break
		}
	}
	return m.bindPlotAction(c, kfm, sequence)
}

func LoadPlacedPlotModel(c *assets.Catalog, nif, kfm string, sequence uint16) (*PlotModel, error) {
	m := &PlotModel{BodyPath: nif}
	var e error
	m.Body, m.BodyRef, e = loadRig(c, nif, true)
	if e != nil {
		return nil, e
	}
	return m.bindPlotAction(c, kfm, sequence)
}

func (m *PlotModel) bindPlotAction(c *assets.Catalog, kfm string, sequence uint16) (*PlotModel, error) {
	action, e := LoadPlotAction(c, kfm, sequence)
	if e != nil {
		return nil, e
	}
	m.KFM, m.UnavailableAnimation = action.Manager, action.Unavailable
	if action.Sequence != nil {
		m.KF = action.File.AssetRef
		m.Clip, e = m.BindAction(action)
		if e != nil {
			return nil, e
		}
	}
	return m, nil
}

func (m *PlotModel) BindAction(action *PlotAction) (*Clip, error) {
	if m == nil || action == nil {
		return nil, errors.New("Plot action lacks its model or source")
	}
	if action.Sequence == nil {
		return nil, nil
	}
	rig := m.bindingRig
	if rig == nil {
		rig = m.Body
	}
	return rig.BindAt(action.Master, action.File, action.Sequence)
}
