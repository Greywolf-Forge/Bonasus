// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type detailManager struct {
	mode          uint32
	curves        map[string]*sourceDetailFader
	loaded        []*sourceDetailFader
	cameraMaximum float32
	refreshError  error
	curve         presentation.DetailCurve
	fader         float32
	faderObserved bool
	flagScale     float32
	changes       []detailChangeEntry
	reloads       []detailReloadEntry
	retired       bool
}

type sourceDetailFader struct {
	owner     *detailManager
	keys      *presentation.DetailCurve
	variables presentation.DetailVariables
	failure   error
}
type detailSourceLoader func(string) (presentation.DetailFaderSource, error)
type detailChangeCallback func(old, next uint32) error
type detailReloadCallback func() error

type detailCallbackID uint32

const (
	detailCameraReload detailCallbackID = iota + 1
	detailGlobeReload
	detailCityReload
	detailCityChange
)

type detailChangeEntry struct {
	entry    detailCallbackID
	argument uintptr
	call     detailChangeCallback
}

type detailReloadArgument struct {
	argument uintptr
	av       nap.CurrentAVReference
}

type detailReloadEntry struct {
	entry detailCallbackID
	detailReloadArgument
	call detailReloadCallback
}

func newDetailManager() *detailManager {

	return &detailManager{curves: make(map[string]*sourceDetailFader), cameraMaximum: math.Float32frombits(0x461c4000)}
}

func (m *detailManager) currentMode() (uint32, error) {
	if m == nil || m.retired {
		return 0, errors.New("DetailManager has no live constructor owner")
	}
	return m.mode, nil
}

func (f *sourceDetailFader) At(input float32) (float64, error) {
	if f == nil || f.owner == nil || f.owner.retired || f.keys == nil {
		return 0, errors.New("Detail fader retained after its physical owner")
	}
	if f.failure != nil {
		return 0, f.failure
	}
	return (*f.keys).SourceAt(input)
}
func (f *sourceDetailFader) keysNow() (presentation.DetailCurve, error) {
	if f == nil || f.owner == nil || f.owner.retired || f.keys == nil || len(*f.keys) == 0 {
		return nil, errors.New("Detail fader lacks live physical keys")
	}
	if f.failure != nil {
		return nil, f.failure
	}
	return *f.keys, nil
}

func (m *detailManager) lookup(name string, load detailSourceLoader) (*sourceDetailFader, error) {
	if _, err := m.currentMode(); err != nil {
		return nil, err
	}
	if f := m.curves[name]; f != nil {
		if f.failure != nil {
			return nil, f.failure
		}
		return f, nil
	}
	var keys *presentation.DetailCurve
	if name == "UNIT_SCALE" {
		keys = &m.curve
	} else {
		keys = new(presentation.DetailCurve)
	}
	var variables presentation.DetailVariables
	if len(*keys) == 0 {
		if load == nil {
			return nil, fmt.Errorf("Detail fader %s has no active XML loader", name)
		}
		source, err := load(name)
		if err != nil {
			return nil, err
		}
		if len(source.Keys) == 0 {
			return nil, fmt.Errorf("Detail fader %s has no authored keys", name)
		}
		*keys, variables = source.Keys, source.Variables
	}
	f := &sourceDetailFader{owner: m, keys: keys, variables: variables}

	f.failure = variables.Refresh(*keys, m.cameraMaximum)
	m.curves[name] = f
	m.loaded = append(m.loaded, f)
	if f.failure != nil {
		return nil, f.failure
	}
	return f, nil
}

func (m *detailManager) acceptSource(name string, source presentation.DetailFaderSource) (*sourceDetailFader, error) {
	return m.lookup(name, func(string) (presentation.DetailFaderSource, error) { return source, nil })
}

func (m *detailManager) refreshCameraMaximum(maximum float32) error {
	if _, err := m.currentMode(); err != nil {
		return err
	}
	if !(maximum > 0) || math.IsInf(float64(maximum), 0) {
		return errors.New("Detail variables require the current physical camera maximum")
	}
	if math.Float32bits(maximum) == math.Float32bits(m.cameraMaximum) {
		return m.refreshError
	}
	return m.storeCameraMaximumAndRefresh(maximum)
}

func (m *detailManager) storeCameraMaximumAndRefresh(maximum float32) error {
	m.cameraMaximum = maximum
	m.refreshError = nil
	for _, f := range m.loaded {
		f.failure = f.variables.Refresh(*f.keys, m.cameraMaximum)

		m.refreshError = errors.Join(m.refreshError, f.failure)
	}
	return m.refreshError
}

func (m *detailManager) appendChange(callback detailChangeCallback) error {
	if _, err := m.currentMode(); err != nil {
		return err
	}
	if callback == nil {
		return errors.New("nil Detail mode callback")
	}
	m.changes = append(m.changes, detailChangeEntry{call: callback})
	return nil
}

func (m *detailManager) appendChangePair(entry detailCallbackID, argument uintptr, callback detailChangeCallback) error {
	if err := m.appendChange(callback); err != nil {
		return err
	}
	at := len(m.changes) - 1
	m.changes[at].entry, m.changes[at].argument = entry, argument
	return nil
}

func (m *detailManager) removeChangePair(entry detailCallbackID, argument uintptr) error {
	if _, err := m.currentMode(); err != nil {
		return err
	}
	for i, v := range m.changes {
		if v.entry == entry && v.argument == argument {
			copy(m.changes[i:], m.changes[i+1:])
			m.changes[len(m.changes)-1] = detailChangeEntry{}
			m.changes = m.changes[:len(m.changes)-1]
			break
		}
	}
	return nil
}

func (m *detailManager) appendReload(callback detailReloadCallback) error {
	if _, err := m.currentMode(); err != nil {
		return err
	}
	if callback == nil {
		return errors.New("nil Detail reload callback")
	}
	m.reloads = append(m.reloads, detailReloadEntry{call: callback})
	return nil
}

func (m *detailManager) appendReloadPair(entry detailCallbackID, argument uintptr, callback detailReloadCallback) error {
	return m.appendReloadArgument(entry, detailReloadArgument{argument: argument}, callback)
}

func (m *detailManager) removeReloadPair(entry detailCallbackID, argument uintptr) error {
	return m.removeReloadArgument(entry, detailReloadArgument{argument: argument})
}

func (m *detailManager) appendReloadAVPair(entry detailCallbackID, argument nap.CurrentAVReference, callback detailReloadCallback) error {
	if argument.IsNull() {
		return errors.New("Detail reload requires its actual AV argument")
	}
	return m.appendReloadArgument(entry, detailReloadArgument{av: argument}, callback)
}

func (m *detailManager) removeReloadAVPair(entry detailCallbackID, argument nap.CurrentAVReference) error {
	if argument.IsNull() {
		return errors.New("Detail reload removal requires its actual AV argument")
	}
	return m.removeReloadArgument(entry, detailReloadArgument{av: argument})
}

func (m *detailManager) appendReloadArgument(entry detailCallbackID, argument detailReloadArgument, callback detailReloadCallback) error {
	if err := m.appendReload(callback); err != nil {
		return err
	}
	at := len(m.reloads) - 1
	m.reloads[at].entry, m.reloads[at].detailReloadArgument = entry, argument
	return nil
}

func (m *detailManager) removeReloadArgument(entry detailCallbackID, argument detailReloadArgument) error {
	if _, err := m.currentMode(); err != nil {
		return err
	}
	for i, v := range m.reloads {
		if v.entry == entry && v.detailReloadArgument == argument {
			copy(m.reloads[i:], m.reloads[i+1:])
			m.reloads[len(m.reloads)-1] = detailReloadEntry{}
			m.reloads = m.reloads[:len(m.reloads)-1]
			break
		}
	}
	return nil
}

func (m *detailManager) reloadCallbacks() error {
	for index := 0; index < len(m.reloads); index++ {
		if err := m.reloads[index].call(); err != nil {
			return err
		}
	}
	return nil
}
func (m *detailManager) retire() {
	m.retired = true
	m.curves = nil
	m.loaded = nil
	m.curve = nil
	m.changes, m.reloads = nil, nil
}

type detailModePorts struct {
	camera           func() (presentation.WorldFrame, error)
	globeEnabled     func() (bool, error)
	globeRenderer    func() (bool, error)
	curve            detailSourceLoader
	disableCloseZoom func() (bool, error)
	dirty            func(int32) error
	layers           func(old, next uint32) error
	scale            func() error
}

func (m *detailManager) updateMode(p detailModePorts) error {
	if _, err := m.currentMode(); err != nil {
		return err
	}
	frame, err := p.camera()
	if err != nil {
		return err
	}
	enabled, err := p.globeEnabled()
	if err != nil {
		return err
	}
	old := m.mode
	distance, err := frame.DetailModeDistance()
	if err != nil {
		return err
	}
	next := uint32(2)
	if enabled {
		present, err := p.globeRenderer()
		if err != nil {
			return err
		}
		if present {
			detail, err := m.lookup("DF_DETAIL", p.curve)
			if err != nil {
				return err
			}
			keys, err := detail.keysNow()
			if err != nil {
				return err
			}
			close := false
			if distance < keys[len(keys)-1].At {
				disabled, err := p.disableCloseZoom()
				if err != nil {
					return err
				}
				close = !disabled
			}
			if close {
				next = 1
			} else {
				sky, err := m.lookup("DF_SKY", p.curve)
				if err != nil {
					return err
				}
				keys, err := sky.keysNow()
				if err != nil {
					return err
				}
				if distance >= keys[0].At {
					morph, err := m.lookup("DF_GLOBE_MORPH", p.curve)
					if err != nil {
						return err
					}
					keys, err := morph.keysNow()
					if err != nil {
						return err
					}
					if distance < keys[0].At {
						next = 4
					} else {
						next = 8
					}
				}
			}
		}
	}
	if next != old {
		if old == 1 || next == 1 {
			if err := p.dirty(20); err != nil {
				return err
			}
			if err := p.dirty(21); err != nil {
				return err
			}
		}
		m.mode = next
		if err := p.layers(old, next); err != nil {
			return err
		}
		for index := 0; index < len(m.changes); index++ {
			if err := m.changes[index].call(old, next); err != nil {
				return err
			}
		}
	}
	return p.scale()
}

type detailCurrentPorts struct {
	ordinaryDistance func() (float32, error)
	globeDistance    func() (float32, error)
	curve            detailSourceLoader
}

func (m *detailManager) currentValue(name string, p detailCurrentPorts) (float64, error) {
	mode, err := m.currentMode()
	if err != nil {
		return 0, err
	}
	var distance float32
	if mode == 4 || mode == 8 {
		distance, err = p.globeDistance()
	} else {
		distance, err = p.ordinaryDistance()
	}
	if err != nil {
		return 0, err
	}
	fader, err := m.lookup(name, p.curve)
	if err != nil {
		return 0, err
	}
	return fader.At(distance)
}

type detailScalePorts struct {
	current    func(string) (float64, error)
	singleUnit func() (bool, error)
	extraScale func() (float32, error)
}

func (m *detailManager) updateScales(p detailScalePorts) error {
	wide, err := p.current("UNIT_SCALE")
	if err != nil {
		return err
	}
	unit := float32(wide)
	single, err := p.singleUnit()
	if err != nil {
		return err
	}
	if single {
		extra, err := p.extraScale()
		if err != nil {
			return err
		}
		unit = float32(pc24.Mul(float64(extra), float64(unit)))
	}
	wide, err = p.current("FLAG_SCALE")
	if err != nil {
		return err
	}
	flag := float32(wide)
	if math.IsNaN(float64(unit)) || math.IsInf(float64(unit), 0) || math.IsNaN(float64(flag)) || math.IsInf(float64(flag), 0) {
		return errors.New("Detail scale global store exceeds finite F32 admission")
	}
	m.flagScale = flag
	m.fader, m.faderObserved = unit, true
	return nil
}
