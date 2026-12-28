//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"math"
	"strings"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

type rigidPoseProgram struct {
	center, extent [3]float64
	bound          [3]float32
	page           *rigidPage
	row            int
	packedNormals  bool
	normalPasses   []rigidNormalPass
	cpuOnly        bool
}

type rigidNormalPass struct {
	material nodeRef
	packed   bool
	unlit    bool
}

func (part *spatialPart) recordNormalPass(material nodeRef, code string) {
	if p := part.rigidPose; p != nil {
		layout := rigidNormalPass{material: material, packed: strings.Contains(code, "uniform mat4 x5_normal_rows;")}
		layout.unlit = !layout.packed && (!strings.Contains(code, "current_normal") || strings.Contains(code, rigidPageUniforms))
		p.normalPasses = append(p.normalPasses, layout)
	}
}

func (part *spatialPart) normalPass(material nodeRef) (packed, unlit bool) {
	p := part.rigidPose
	if p == nil {
		return false, false
	}
	if material == part.material {
		return p.packedNormals, p.page != nil
	}
	for _, layout := range p.normalPasses {
		if layout.material == material {
			return layout.packed, layout.unlit
		}
	}
	return false, false
}

var rigidPoseLighting = strings.NewReplacer(
	currentNormalUniforms, "\nuniform mat4 x5_normal_rows;\n",
	"current_normal_x", "x5_normal_rows[0].xyz",
	"current_normal_y", "x5_normal_rows[1].xyz",
	"current_normal_z", "x5_normal_rows[2].xyz",
	"current_normalize", "(x5_normal_rows[3].w != 0.0)",
).Replace(currentVertexLighting)

func rigidPoseNormalShader(code string) (string, bool) {
	if strings.Count(code, currentVertexLighting) != 1 {
		return code, false
	}
	return strings.Replace(code, currentVertexLighting, rigidPoseLighting, 1), true
}

const rigidPoseDeclaration = "global uniform vec4 x5_unit_clock;\nuniform mat4 x5_previous_local;\n"

const rigidPoseVertex = "\n    if (x5_unit_clock.w < 1.0 && " + rigidPoseMix
const rigidPoseMix = `x5_unit_clock.xyz == vec3(
        x5_previous_local[0].w, x5_previous_local[1].w, x5_previous_local[2].w)) {
        vec3 previous_vertex = (x5_previous_local * vec4(VERTEX, 1.0)).xyz;
        VERTEX = mix(previous_vertex, VERTEX, x5_unit_clock.w);
    }
`

func rigidPoseShader(code string) (string, bool) {
	const vertex = "void vertex(){"
	if strings.Count(code, "void fragment()") != 1 || strings.Count(code, vertex) > 1 ||
		strings.Count(code, "void vertex") != strings.Count(code, vertex) {
		return code, false
	}

	operands := code
	for _, read := range []string{
		"fog_uv=projected_map_fog((MODEL_MATRIX*vec4(VERTEX,1.)).xyz);",
		"fog_uv=projected_map_fog((MODEL_MATRIX*vec4(VERTEX,1.0)).xyz);",
		"vec3 delta=CAMERA_POSITION_WORLD-(MODEL_MATRIX*vec4(VERTEX,1.0)).xyz;",
	} {
		if at := strings.Index(code, read); at >= 0 {
			start := strings.Index(code, vertex)
			if start < 0 || at < start || strings.Contains(code[start:at], "}") {
				return code, false
			}
			operands = strings.Replace(operands, read, "", 1)
		}
	}
	for _, token := range []string{"VERTEX", "POSITION", "MODEL_MATRIX", "MODELVIEW_MATRIX", "world_vertex_coords", "skip_vertex_transform", "x5_previous_local", "x5_unit_clock"} {
		if strings.Contains(operands, token) {
			return code, false
		}
	}
	if at := strings.Index(code, vertex); at >= 0 {
		return code[:at] + rigidPoseDeclaration + vertex + rigidPoseVertex + code[at+len(vertex):], true
	}
	return code + "\n" + rigidPoseDeclaration + vertex + rigidPoseVertex + "}\n", true
}

func (w *Window) rigidPoseCompanion(part *spatialPart, code string) (string, error) {
	p := part.rigidPose
	if p == nil || p.cpuOnly {
		return code, nil
	}
	if extended, ok := rigidPoseShader(code); ok {
		if p.page != nil {
			packed, _ := rigidPoseNormalShader(extended)
			paged, ok, err := w.admitRigidPage(packed)
			if err != nil {
				return "", err
			}
			if ok {
				return paged, nil
			}
			p.cpuOnly = true
			return code, nil
		}
		if packed, changed := rigidPoseNormalShader(extended); changed {
			if err := w.checkSpatialMaterialBudget(packed); err == nil {
				return packed, nil
			} else if _, unsupported := err.(*nap.UnsupportedCurrent); !unsupported {
				return "", err
			}
		}
		if err := w.checkSpatialMaterialBudget(extended); err == nil {
			return extended, nil
		} else if _, unsupported := err.(*nap.UnsupportedCurrent); !unsupported {
			return "", err
		}
	}
	p.cpuOnly = true
	return code, nil
}

func (w *Window) prepareRigidPose(part *spatialPart, code string) (string, error) {
	if !silvestris.GPU() || part.resident == nil || len(part.points) == 0 {
		return code, nil
	}
	extended, ok := rigidPoseShader(code)
	if !ok {
		return code, nil
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return "", err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return code, nil
	}
	extended, packed := rigidPoseNormalShader(extended)
	if err = w.checkSpatialMaterialBudget(extended); err != nil {
		if _, unsupported := err.(*nap.UnsupportedCurrent); unsupported {
			return code, nil
		}
		return "", err
	}
	if err = w.ensureUnitPoseClock(); err != nil {
		return "", err
	}
	part.rigidPose = rigidPoseBounds(part.points)
	part.rigidPose.packedNormals = packed
	if packed && w.recordPosePages {
		if paged, ok, e := w.admitRigidPage(extended); e != nil {
			return "", e
		} else if ok {
			if err := w.reserveRigidRow(part.rigidPose); err != nil {
				return "", err
			}
			return paged, nil
		}
	}
	return extended, nil
}

func rigidPoseBounds(points [][3]float32) *rigidPoseProgram {
	p := new(rigidPoseProgram)
	low, high := points[0], points[0]
	for _, v := range points[1:] {
		for j := range v {
			low[j] = min(low[j], v[j])
			high[j] = max(high[j], v[j])
		}
	}
	for j := range low {
		p.center[j] = (float64(low[j]) + float64(high[j])) * .5
		p.extent[j] = (float64(high[j]) - float64(low[j])) * .5
	}
	return p
}

func rigidPoseRelative(a, b [12]float32) (out [16]float32, ok bool) {
	var m [9]float64
	var scale float64
	for i := range m {
		m[i] = float64(b[i])
		scale = max(scale, math.Abs(m[i]))
	}
	inv := [9]float64{
		m[4]*m[8] - m[5]*m[7], m[2]*m[7] - m[1]*m[8], m[1]*m[5] - m[2]*m[4],
		m[5]*m[6] - m[3]*m[8], m[0]*m[8] - m[2]*m[6], m[2]*m[3] - m[0]*m[5],
		m[3]*m[7] - m[4]*m[6], m[1]*m[6] - m[0]*m[7], m[0]*m[4] - m[1]*m[3],
	}
	det := m[0]*inv[0] + m[1]*inv[3] + m[2]*inv[6]
	if !(math.Abs(det) > 1e-6*scale*scale*scale) {
		return out, false
	}
	for col := 0; col < 4; col++ {
		var x, y, z float64
		if col == 3 {
			x, y, z = float64(a[9])-float64(b[9]), float64(a[10])-float64(b[10]), float64(a[11])-float64(b[11])
		} else {
			x, y, z = float64(a[col]), float64(a[col+3]), float64(a[col+6])
		}
		for j := 0; j < 3; j++ {
			f := (inv[j*3]*x + inv[j*3+1]*y + inv[j*3+2]*z) / det
			if !(math.Abs(f) <= math.MaxFloat32) {
				return out, false
			}
			out[col*4+j] = float32(f)
		}
	}
	out[15] = 1
	return out, true
}

func (p *rigidPoseProgram) sweep(m [16]float32) (bound [3]float32, box [6]float32, ok bool) {
	for j := 0; j < 3; j++ {
		shift := float64(m[12+j]) - p.center[j]
		radius := 0.
		for k := 0; k < 3; k++ {
			f := float64(m[k*4+j])
			shift += f * p.center[k]
			radius += math.Abs(f) * p.extent[k]
		}
		needed := max(p.extent[j], math.Abs(shift)+radius)
		needed += 1e-5 * max(1, math.Abs(p.center[j]), needed)
		bound[j] = p.bound[j]
		if needed > float64(bound[j]) {
			bound[j] = float32(needed * 1.125)
		}
		if !(math.Abs(p.center[j])+float64(bound[j]) < math.MaxFloat32 && bound[j] < math.MaxFloat32/2) {
			return bound, box, false
		}
		box[j] = float32(p.center[j] - float64(bound[j]))
		box[j+3] = 2 * bound[j]
	}
	return bound, box, true
}

func (p *rigidPoseProgram) sample(track *unitPosePart, buf *unitPoseScratch) (bool, error) {
	relative, ok := rigidPoseRelative(track.from, track.to)
	if !ok {
		return false, nil
	}
	bound, box, ok := p.sweep(relative)
	if !ok {
		return false, nil
	}
	mesh, node := track.id.native()
	if bound != p.bound {
		if C.x5_unit_mesh_source_bounds(mesh, node, (*C.float)(unsafe.Pointer(&box[0])), &buf.failure) == 0 {
			return false, errors.New(C.GoString(&buf.failure.text[0]))
		}
		p.bound = bound
	}
	if p.page != nil {
		p.setPagePose(uint64(buf.sample), relative)
		return true, nil
	}
	buf.relative = relative
	if C.x5_unit_rigid_pose_sample(mesh, buf.sample, (*C.float)(unsafe.Pointer(&buf.relative[0])), &buf.failure) == 0 {
		return false, errors.New(C.GoString(&buf.failure.text[0]))
	}
	return true, nil
}
