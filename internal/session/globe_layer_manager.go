// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type GlobeLayer struct {
	SDKType, Options          int
	Name, Help, Style         string
	GlobeRequired, ZoomCities bool
}

type globeLayerState struct {
	options    []int
	indicators *presentation.PlotIndicators
	current    int32
	rows       []GlobeLayer
	armed      bool
	savedMode  int32
	savedKnown bool

	lines *strategyLines

	textureCall *globeLayerTextureCall
}

func (m *globeLayerState) row(ordinal int32) (GlobeLayer, error) {
	if m == nil || ordinal < 0 || uint64(ordinal) >= uint64(len(m.rows)) {
		return GlobeLayer{}, fmt.Errorf("Globe layer ordinal%d has no physical registry entry", ordinal)
	}
	return m.rows[ordinal], nil
}

type globeLayerModeCalls struct {
	required      func(int32) (bool, error)
	enter, leave  func(int32) error
	interfaceMode func() int32
	setMode       func(int32) error
	isDirty       func(int32) bool
	dirty         func(int32, bool) error
}

func (m *globeLayerState) changeMode(old, next uint32, c globeLayerModeCalls) error {
	if m == nil {
		return errors.New("cannot enter globe mode before the layer manager is initialized")
	}
	if next != 8 && old != 8 {
		return nil
	}
	if m.current != -1 {
		if _, err := m.row(m.current); err != nil {
			return err
		}
		required, err := c.required(m.current)
		if err != nil {
			return err
		}
		if required {

			ordinal := m.current
			if _, err := m.row(ordinal); err != nil {
				return err
			}
			if next == 8 {
				err = c.enter(ordinal)
			} else {
				err = c.leave(ordinal)
			}
			if err != nil {
				return err
			}
		}
	}
	if next == 8 {
		if c.isDirty(2) {
			if err := c.dirty(2, false); err != nil {
				return err
			}
		}
	} else if c.interfaceMode() == 4 {
		if !m.savedKnown {
			return &nap.UnsupportedCurrent{Operation: "globe mode has no saved interface mode before strategy activation"}
		}
		if err := c.setMode(m.savedMode); err != nil {
			return err
		}
	}
	if m.lines != nil {
		m.lines.hidden = next != 8
	}
	for _, bit := range [...]int32{3, 6, 7, 24, 8, 16, 14} {
		if err := c.dirty(bit, true); err != nil {
			return err
		}
	}
	return nil
}

type globeStrategyCalls struct {
	detailMode    func() (uint32, error)
	option        func() int
	interfaceMode func() int32
	setMode       func(int32) error
}

func (m *globeLayerState) enterStrategy(c globeStrategyCalls) error {
	mode, err := c.detailMode()
	if err != nil {
		return err
	}
	if mode != 4 {
		mode, err = c.detailMode()
		if err != nil {
			return err
		}
		if mode != 8 {
			return nil
		}
	}
	if c.option() == 0 {
		return nil
	}
	m.savedMode, m.savedKnown = c.interfaceMode(), true
	if err := c.setMode(4); err != nil {
		return err
	}
	m.armed = true
	return nil
}

func (m *globeLayerState) leaveStrategy(c globeStrategyCalls) error {
	if !m.armed {
		return nil
	}
	if !m.savedKnown {
		return &nap.UnsupportedCurrent{Operation: "armed globe manager lost the previous interface mode"}
	}
	if err := c.setMode(m.savedMode); err != nil {
		return err
	}
	m.armed = false
	return nil
}

func (m *globeLayerState) finishStrategyInput() error {
	if m.lines == nil {
		return &nap.UnsupportedCurrent{Operation: "strategy view has no line manager"}
	}
	m.lines.finish()
	return nil
}

func availableMapLayer(rows []GlobeLayer, id, option int) bool {
	if id < 0 || id >= len(rows) {
		return false
	}
	n := rows[id].Options
	return n == 0 || (option >= 0 && option < n)
}

const (
	strategyView = iota
	strategyNewLine
	strategyNewSign
	strategyDelete
	strategyDeleteLines
)

func (m *globeLayerState) reselectSign(row GlobeLayer, option int, mode int32) bool {
	return row.SDKType < 0 && option == strategyNewSign && m.armed && mode == 0
}

func (m *globeLayerState) strategyTool() (int, error) {
	if m != nil && m.armed && m.savedKnown && m.current >= 0 && int(m.current) < len(m.options) {
		row, err := m.row(m.current)
		if err != nil {
			return 0, err
		}
		option := m.options[m.current]
		if row.SDKType < 0 && option < row.Options && option >= strategyNewLine && option <= strategyDeleteLines {
			return option, nil
		}
	}
	return 0, &nap.UnsupportedCurrent{Operation: "globe-layer input lacks an active strategy tool"}
}
