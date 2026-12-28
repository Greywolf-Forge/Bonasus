//go:build libgodot && linux && amd64 && cgo

package window

import (
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func worldBodyPriority(sh *nap.RestShape, class int) int {
	return worldBodyPriorityMode(sh, class, false)
}

func worldBodyPriorityMode(sh *nap.RestShape, class int, deferAlpha bool) int {
	var alpha *nap.NIFAlphaPropertyRaw
	if sh != nil {
		alpha = sh.Alpha
	}
	return worldBodyPriorityAlphaMode(alpha, class, deferAlpha)
}

func worldBodyPriorityAlpha(alpha *nap.NIFAlphaPropertyRaw, class int) int {
	return worldBodyPriorityAlphaMode(alpha, class, false)
}

func deferredWorldAlpha(alpha *nap.NIFAlphaPropertyRaw, deferAlpha bool) bool {
	return deferAlpha && alpha != nil && alpha.Flags&0x2001 == 1
}

func worldBodyPriorityAlphaMode(alpha *nap.NIFAlphaPropertyRaw, class int, deferAlpha bool) int {
	if deferredWorldAlpha(alpha, deferAlpha) {
		return 127
	}
	return immediateWorldPriority(class)
}

const landClass = 1
const landPriority = 100

func relativeToLand(class int, minor int32, priority int) int {
	if class != landClass || priority != immediateWorldPriority(class) {
		return priority
	}
	key := presentation.EntitySpatialDrawKey(int32(class), minor)
	ground := presentation.EntitySpatialDrawKey(landClass, landPriority)
	if key < ground {
		return mappedTerrainPriority - 1
	}
	if key == ground {
		return mappedTerrainPriority
	}
	return priority
}

func immediateWorldPriority(class int) int {
	if class < 0 {
		return -128
	}
	return 2 * class
}

func worldMaterialOrder(code string, sh *nap.RestShape, class int) (string, int) {
	return worldMaterialOrderMode(code, sh, class, false)
}

func worldMaterialOrderMode(code string, sh *nap.RestShape, class int, deferAlpha bool) (string, int) {
	return worldMaterialOrderValuesMode(code, sh.Alpha, sh.Raster.Depth, class, deferAlpha)
}

func worldMaterialOrderValues(code string, alpha *nap.NIFAlphaPropertyRaw, depth *nap.NIFZBufferPropertyRaw, class int) (string, int) {
	return worldMaterialOrderValuesMode(code, alpha, depth, class, false)
}

func worldMaterialOrderValuesMode(code string, alpha *nap.NIFAlphaPropertyRaw, depth *nap.NIFZBufferPropertyRaw, class int, deferAlpha bool) (string, int) {
	if deferredWorldAlpha(alpha, deferAlpha) {
		return code, 127
	}
	if alpha == nil || alpha.Flags&1 == 0 {

		if !strings.Contains(code, "depth_draw_") {
			depthMode := "depth_draw_always"
			if d := depth; d != nil && d.Flags&2 == 0 {
				depthMode = "depth_draw_never"
			}
			code = strings.Replace(code, "render_mode ", "render_mode "+depthMode+",", 1)
		}
		if d := depth; d != nil && d.Flags&1 == 0 && !strings.Contains(code, "depth_test_disabled") {
			code = strings.Replace(code, "render_mode ", "render_mode depth_test_disabled,", 1)
		}

		if !strings.Contains(code, "ALPHA=") {
			code = strings.Replace(code, "void fragment(){", "void fragment(){ALPHA=1.;", 1)
		}
	}
	return code, worldBodyPriorityAlphaMode(alpha, class, deferAlpha)
}

func (s *scene) orderWorldPass(node nodeRef, rank int) {
	s.set(node, "set_sorting_use_aabb_center", false)
	s.set(node, "set_sorting_offset", float64(rank))
}
