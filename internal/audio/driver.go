package audio

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"bonasusx5/internal/pc24"
	"bonasusx5/internal/xmlhost"
)

const driverHandles = 128

type driverSlots struct {
	sample2D, sample3D int
	stream2D, stream3D int
}

type driverConfig struct {
	slots     driverSlots
	loadTypes sourceOrdinals
	err       error
}

func readDriverConfig(root xmlhost.Cursor) (cfg driverConfig) {
	cfg.loadTypes, cfg.err = readSourceOrdinals(root, "LoadTypes", "LoadType")
	if cfg.err != nil {
		return
	}
	if root.ChildrenByTag("AudioSystemInit") != 1 || !root.ChildByTag("AudioSystemInit") {
		cfg.err = errors.New("required one AudioDefines/AudioSystemInit")
		return
	}
	var counts [4]int
	for i, tag := range []string{"iNum2DSamples", "iNum3DSamples", "iNum2DStreams", "iNum3DStreams"} {
		value, err := field(root, tag)
		if err != nil {
			cfg.err = err
			return
		}
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < 0 {
			cfg.err = fmt.Errorf("invalid %s %q", tag, value)
			return
		}
		counts[i] = int(n)
	}
	value, err := field(root, "fPercentSamplesFor3D")
	if err != nil {
		cfg.err = err
		return
	}
	fraction, err := strconv.ParseFloat(value, 32)
	if err != nil || math.IsNaN(fraction) || fraction < 0 || fraction > 1 {
		cfg.err = fmt.Errorf("invalid fPercentSamplesFor3D %q", value)
		return
	}
	cfg.slots, cfg.err = distributeDriverSlots(counts[0], counts[1], counts[2], counts[3], fraction)
	return
}

func distributeDriverSlots(flat, spatial, streams2D, streams3D int, fraction float64) (driverSlots, error) {
	spatial = min(spatial, driverHandles)
	flat = min(flat, driverHandles-spatial)
	s2 := min(streams2D, driverHandles)
	s3 := min(streams3D, driverHandles-s2)
	samples := spatial + flat - s2 - s3
	if samples < 0 {
		return driverSlots{}, errors.New("AudioSystemInit streams exceed available driver handles")
	}
	n3 := min(spatial, int(pc24.Mul(float64(samples), fraction)))
	return driverSlots{sample2D: samples - n3, sample3D: n3, stream2D: s2, stream3D: s3}, nil
}
