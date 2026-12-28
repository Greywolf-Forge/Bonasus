//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "font.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
)

type fontCharMetric struct {
	FontID  uint64
	Size    vec2
	Present bool
}

func (s *scene) boundFontCharMetric(face *screenFont, unit uint16) (fontCharMetric, error) {
	if s == nil || s.w == nil {
		return fontCharMetric{}, errors.New("bound Font metric needs a scene owner")
	}
	if err := s.w.check(); err != nil {
		return fontCharMetric{}, err
	}
	var result C.x5_font_char_metric
	err := s.guardedNativeCall(func() error {
		if err := s.w.check(); err != nil {
			return err
		}
		if face == nil || face.resource == nil || face.info.Face.Size <= 0 || face.info.Face.Size > math.MaxInt32 {
			return errors.New("bound Font metric needs a retained face and valid pixel size")
		}
		var failure C.x5_win_error
		if C.x5_font_read_char_metric(s.w.native, face.resource, C.uint32_t(unit),
			C.int(face.info.Face.Size), &result, &failure) == 0 {
			return fmt.Errorf("read bound Font metric for %04x: %s", unit, C.GoString(&failure.text[0]))
		}
		return nil
	})
	if err != nil {
		return fontCharMetric{}, err
	}
	return fontCharMetric{
		FontID:  uint64(result.font_id),
		Size:    vec2{float32(result.width), float32(result.height)},
		Present: result.present != 0,
	}, nil
}
