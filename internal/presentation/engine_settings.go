package presentation

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

type EngineSettings struct {
	mu     sync.RWMutex
	values map[string]string
	serial uint64
}

var usedEngineSettings = map[string]bool{
	"AirInterceptClip":        true,
	"AirMissionFigureHide":    true,
	"AirMissionFigureOpacity": true,
	"AirMissionSingleFigure":  true,
	"AqueductSource":          true,
	"BillboardIconScale":      true,
	"BillboardSizeScale":      true,
	"BillboardTextScale":      true,
	"BridgeArtKeys":           true,
	"BystanderReaction":       true,
	"CameraMaxDistanceFlip":   true,
	"CameraScrollKeys":        true,
	"CityBillboardWidth":      true,
	"CityBucket":              true,
	"CultureBorderPalette":    true,
	"CultureBorderPattern":    true,
	"DiplomacyScreenScale":    true,
	"FlagArtKeys":             true,
	"FlagLeaderBadge":         true,
	"FlagStackCount":          true,
	"TextureSampling":         true,
	"FrameCap":                true,
	"FrontEndBottomBarHeight": true,
	"LSystemCropAreaOffset":   true,
	"LSystemPlotJitter":       true,
	"MessageBullet":           true,
	"PediaAmphibModelOrder":   true,
	"PlotHelpWidth":           true,
	"PlotIndicatorBounds":     true,
	"SetupScreenSize":         true,
	"SignScale":               true,
	"TableRowHeight":          true,
	"ToolTipWidth":            true,
	"WallOutline":             true,
	"WorldPickerScale":        true,
}

func (s *EngineSettings) ArtKey(name string, index int, stock string) (string, error) {
	list, ok := s.Text(name)
	if !ok {
		return stock, nil
	}
	for i := 0; i <= index; i++ {
		key, rest, more := strings.Cut(list, "|")
		if i == index && strings.TrimSpace(key) != "" {
			return key, nil
		}
		if !more {
			break
		}
		list = rest
	}
	return "", fmt.Errorf("engine setting %s has no art key at index %d", name, index)
}

var retailEngineSettings = map[string]string{
	"EventMessageWidth":   "60",
	"PopupContentReserve": "200",
	"PopupHeaderFont":     "4",
	"PopupHeaderWrap":     "0",
	"PopupRightMargin":    "20",
}

func EngineSettingUsed(name, value string) bool {
	return usedEngineSettings[name] || value != "" && retailEngineSettings[name] == value
}

func (s *EngineSettings) Set(name, value string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.values[name]; ok && old == value {
		return false
	}
	if s.values == nil {
		s.values = make(map[string]string)
	}
	s.values[name] = value
	s.serial++
	return true
}

func (s *EngineSettings) Serial() uint64 {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.serial
}

func (s *EngineSettings) Text(name string) (string, bool) {
	if s == nil {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.values[name]
	return value, ok
}

func (s *EngineSettings) Integers(name string, dst []int32) (bool, error) {
	text, ok := s.Text(name)
	if !ok {
		return false, nil
	}
	fields := strings.Fields(text)
	if len(fields) != len(dst) {
		return false, fmt.Errorf("invalid %s %q: expected %d integers", name, text, len(dst))
	}
	for i, field := range fields {
		v, err := strconv.ParseInt(field, 10, 32)
		if err != nil {
			return false, fmt.Errorf("invalid %s argument %d: %w", name, i, err)
		}
		dst[i] = int32(v)
	}
	return true, nil
}

func (s *EngineSettings) Toggle(name string) (bool, error) {
	var v [1]int32
	if _, err := s.Integers(name, v[:]); err != nil {
		return false, err
	}
	if v[0] != 0 && v[0] != 1 {
		return false, fmt.Errorf("invalid %s switch %d", name, v[0])
	}
	return v[0] == 1, nil
}

func (s *EngineSettings) Numbers(name string, count int) ([]float64, bool) {
	text, ok := s.Text(name)
	if !ok {
		return nil, false
	}
	return settingNumbers(text, count)
}

func settingFloats(name string, dst []float32, fields []string) error {
	if len(fields) != len(dst) {
		return fmt.Errorf("wrong number of %s parameters", name)
	}
	for i, field := range fields {
		v, err := strconv.ParseFloat(field, 32)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("invalid %s parameter %q", name, field)
		}
		dst[i] = float32(v)
	}
	return nil
}

func settingNumbers(text string, count int) ([]float64, bool) {
	fields := strings.Fields(text)
	if len(fields) != count {
		return nil, false
	}
	numbers := make([]float64, count)
	for i, field := range fields {
		value, err := strconv.ParseFloat(field, 64)
		if err != nil {
			return nil, false
		}
		numbers[i] = value
	}
	return numbers, true
}

func (s *EngineSettings) Int(name string, retail int) int {
	if numbers, ok := s.Numbers(name, 1); ok {
		return int(numbers[0])
	}
	return retail
}
