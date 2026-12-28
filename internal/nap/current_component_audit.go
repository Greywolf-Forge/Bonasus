// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
	"strings"
)

type KFComponentAudit struct {
	Path, Kind, SourceKind, RecordType, Execution, Issue string
	Record                                               int32
	Dimensions                                           int
	PosedBits                                            []uint32
	PosedBytes                                           []uint8
	SentinelKind                                         string
	SentinelComponents                                   []int
	PoseValidity                                         *bool
	KeyMode                                              uint32
	KeyModeName                                          string
	ImplicitMode                                         bool
	Keys                                                 int
	SourceElements                                       int
	KeyWindowBits                                        *[2]uint32
	Spline                                               *KFComponentSplineAudit
	References                                           []NIFRawReference
	Flags                                                uint16
	Target                                               int32
	TargetName                                           string
}
type KFComponentSplineAudit struct {
	Data, Basis                int32
	Handle                     uint32
	HandleAbsent               bool
	Compressed                 bool
	BasisCount                 uint32
	FloatScalars, ShortScalars int
	WindowBits                 [2]uint32
	BiasMultiplierBits         *[2]uint32
}

func auditKeyMode(mode uint32) string {
	switch mode {
	case 0:
		return "none"
	case 1:
		return "Linear"
	case 2:
		return "Quadratic-Bezier"
	case 3:
		return "TCB"
	case 4:
		return "XYZ"
	case 5:
		return "Step"
	}
	return fmt.Sprintf("unknown-%d", mode)
}

func AuditKFBlockComponents(file *KFFile, block KFBlock) []KFComponentAudit {
	if file == nil {
		return nil
	}
	var out []KFComponentAudit
	base := func(id int32, path, kind, source string, dimension int) KFComponentAudit {
		v := KFComponentAudit{Record: id, Path: path, Kind: kind, SourceKind: source, Dimensions: dimension, Execution: "unverified", Target: -1}
		if id >= 0 && int(id) < len(file.Records) {
			v.RecordType = file.Records[id].Type
		}
		return v
	}
	posed := func(id int32, path, kind string, values []float32, valid *bool) {
		v := base(id, path, kind, "posed", len(values))
		v.PoseValidity = valid
		for n, value := range values {
			v.PosedBits = append(v.PosedBits, math.Float32bits(value))
			if kind == "bool" && value >= 0 && value <= 255 && value == float32(uint8(value)) {
				v.PosedBytes = append(v.PosedBytes, uint8(value))
			}
			if kind == "bool" && value == 2 {
				v.SentinelComponents = append(v.SentinelComponents, n)
				v.SentinelKind = "bool-byte-2"
			}
			if math.Float32bits(value) == 0xff7fffff {
				v.SentinelKind = "-FLT_MAX"
				v.SentinelComponents = append(v.SentinelComponents, n)
			}
		}
		out = append(out, v)
	}
	track := func(id int32, path, kind string, t KFTrack, dimension int) {
		v := base(id, path, kind, "keys", dimension)
		v.KeyMode, v.KeyModeName, v.ImplicitMode, v.Keys = t.Mode, auditKeyMode(t.Mode), t.ImplicitMode, len(t.Keys)
		if len(t.Keys) > 0 {
			v.KeyWindowBits = &[2]uint32{math.Float32bits(t.Keys[0].Time), math.Float32bits(t.Keys[len(t.Keys)-1].Time)}
		}
		out = append(out, v)
	}
	pose := func(id int32, path string, p KFTransform) {
		var flags [3]*bool
		if p.Valid != nil {
			for j := range flags {
				flags[j] = &p.Valid[j]
			}
		}
		posed(id, path+".T", "point3", p.Translation[:], flags[0])
		posed(id, path+".R", "quaternion-WXYZ", p.Rotation[:], flags[1])
		posed(id, path+".S", "float", []float32{p.Scale}, flags[2])
	}
	spline := func(id int32, path, kind string, s KFSplineSource, handle uint32, dimension int, compressed bool, ranges *[2]float32) {
		v := base(id, path, kind, "bspline", dimension)
		a := &KFComponentSplineAudit{Data: s.Data, Basis: s.Basis, Handle: handle, HandleAbsent: handle == 0xffff, Compressed: compressed, WindowBits: [2]uint32{math.Float32bits(s.Start), math.Float32bits(s.Stop)}}
		if s.Basis >= 0 && int(s.Basis) < len(file.Records) {
			a.BasisCount = file.Records[s.Basis].BasisCount
		}
		if s.Data >= 0 && int(s.Data) < len(file.Records) {
			a.FloatScalars = len(file.Records[s.Data].FloatPoints)
			a.ShortScalars = len(file.Records[s.Data].ShortPoints)
		}
		if ranges != nil {
			a.BiasMultiplierBits = &[2]uint32{math.Float32bits(ranges[0]), math.Float32bits(ranges[1])}
		}
		v.Spline = a
		out = append(out, v)
	}
	active := map[int32]bool{}
	var visit func(int32, string)
	visit = func(id int32, path string) {
		if id < 0 {
			v := base(id, path, "null-input", "reference", 0)
			out = append(out, v)
			return
		}
		if int(id) >= len(file.Records) {
			v := base(id, path, "missing-reference", "reference", 0)
			v.Issue = "reference outside KF"
			out = append(out, v)
			return
		}
		if active[id] {
			v := base(id, path, "dependency-cycle", "reference", 0)
			v.Issue = "cyclic interpolator dependency"
			out = append(out, v)
			return
		}
		active[id] = true
		defer delete(active, id)
		r := &file.Records[id]
		handled := false
		if r.Controller != nil {
			handled = true
			v := base(id, path, "physical-controller", "controller", 0)
			v.References = r.References
			v.Flags = r.Controller.Flags
			v.Target = r.Controller.Target
			out = append(out, v)
			if r.Controller.Data >= 0 {
				visit(r.Controller.Data, path+".data")
			} else {
				visit(r.Controller.Interpolator, path+".input")
			}
		}
		if r.Compact != nil {
			handled = true
			v := r.Compact
			pose(id, path, v.Pose)
			for j, name := range []string{"T", "R", "S"} {
				ranges := [2]float32{v.Ranges[j*2], v.Ranges[j*2+1]}
				spline(id, path+"."+name, []string{"point3", "quaternion-WXYZ", "float"}[j], v.KFSplineSource, v.Handles[j], []int{3, 4, 1}[j], true, &ranges)
			}
		}
		if r.SplineTransform != nil {
			handled = true
			v := r.SplineTransform
			pose(id, path, v.Pose)
			for j, name := range []string{"T", "R", "S"} {
				spline(id, path+"."+name, []string{"point3", "quaternion-WXYZ", "float"}[j], v.KFSplineSource, v.Handles[j], []int{3, 4, 1}[j], false, nil)
			}
		}
		if r.SplineValue != nil {
			handled = true
			v := r.SplineValue
			dim, kind := 1, "float"
			if strings.Contains(r.Type, "Point3") {
				dim, kind = 3, "point3"
			}
			posed(id, path, kind, v.Value[:dim], nil)
			spline(id, path, kind, v.KFSplineSource, v.Handle, dim, false, nil)
		}
		if r.Interpolator != nil {
			handled = true
			v := r.Interpolator
			switch {
			case strings.Contains(r.Type, "Transform"):
				pose(id, path, v.Pose)
			case strings.Contains(r.Type, "Point3"):
				posed(id, path, "point3", v.Point[:], nil)
			case strings.Contains(r.Type, "Bool"):
				posed(id, path, "bool", []float32{v.Scalar}, nil)
			default:
				posed(id, path, "float", []float32{v.Scalar}, nil)
			}
			if v.Spline != nil {
				dim, kind := 1, "float"
				if strings.Contains(r.Type, "Point3") {
					dim, kind = 3, "point3"
				}
				ranges := [2]float32{v.Spline.Bias, v.Spline.Multiplier}
				spline(id, path, kind, v.Spline.KFSplineSource, v.Spline.Handle, dim, true, &ranges)
			} else if v.Data >= 0 {
				visit(v.Data, path)
			}
		}
		if r.Transform != nil {
			handled = true
			v := r.Transform
			track(id, path+".T", "point3", v.Translation, 3)
			if v.Rotation.Mode == 4 {
				mode := base(id, path+".R", "euler-XYZ", "rotation-mode", 3)
				mode.KeyMode, mode.KeyModeName = 4, "XYZ"
				out = append(out, mode)
				for j, name := range []string{"X", "Y", "Z"} {
					track(id, path+".R."+name, "euler-angle", v.Euler[j], 1)
				}
			} else {
				track(id, path+".R", "quaternion-WXYZ", v.Rotation, 4)
			}
			track(id, path+".S", "float", v.Scale, 1)
		}
		if r.Track != nil {
			handled = true
			dim, kind := 1, "float"
			switch r.Type {
			case "NiPosData":
				dim, kind = 3, "point3"
			case "NiColorData":
				dim, kind = 4, "color-RGBA"
			case "NiBoolData", "NiVisData":
				kind = "bool"
			}
			track(id, path, kind, *r.Track, dim)
		}
		if r.LookAt != nil {
			handled = true
			a := r.LookAt
			v := base(id, path+".R", "look-at", "dependency", 3)
			v.Flags, v.Target, v.TargetName = a.Flags, a.Target, a.TargetName
			v.References = r.References
			out = append(out, v)
			pose(id, path+".pose", a.Pose)
			visit(a.Translation, path+".T")
			visit(a.Roll, path+".roll")
			visit(a.Scale, path+".S")
		}
		if r.Path != nil {
			handled = true
			v := base(id, path, "path", "dependency", 3)
			v.Flags = r.Path.Flags
			v.References = r.References
			out = append(out, v)
			visit(r.Path.Path, path+".position")
			visit(r.Path.Percent, path+".percent")
		}
		if r.Blend != nil {
			handled = true
			a := r.Blend
			v := base(id, path, "blend", "dependency", 0)
			v.Flags = uint16(a.Flags)
			v.References = r.References
			out = append(out, v)
			if a.Pose != nil {
				pose(id, path+".pose", *a.Pose)
			} else {
				switch r.Type {
				case "NiBlendBoolInterpolator":
					posed(id, path+".pose", "bool", a.Value[:1], nil)
				case "NiBlendFloatInterpolator":
					posed(id, path+".pose", "float", a.Value[:1], nil)
				case "NiBlendPoint3Interpolator":
					posed(id, path+".pose", "point3", a.Value[:3], nil)
				}
			}
			if a.SingleInterpolator >= 0 {
				visit(a.SingleInterpolator, path+".single")
			}
			for j, item := range a.Items {
				visit(item.Interpolator, fmt.Sprintf("%s.input[%d]", path, j))
			}
		}
		if r.UV != nil {
			handled = true
			for j, name := range []string{"U-translation", "V-translation", "U-scale", "V-scale"} {
				track(id, path+"."+name, "float", r.UV[j], 1)
			}
		}
		if r.EmitterData != nil {
			handled = true
			track(id, path+".BirthRate", "float", r.EmitterData.BirthRate, 1)
			track(id, path+".EmitterActive", "bool", r.EmitterData.Active, 1)
		}
		if r.Morpher != nil {
			handled = true
			visit(r.Morpher.Data, path+".morph")
			for j, ref := range r.Morpher.Interpolators {
				visit(ref, fmt.Sprintf("%s.weight[%d]", path, j))
			}
		}
		if r.Morph != nil {
			handled = true
			for j, target := range r.Morph.Targets {
				name := fmt.Sprintf("%s.target[%d:%s]", path, j, target.Name)
				posed(id, name+".weight", "float", []float32{target.Weight}, nil)
				track(id, name+".weight", "float", target.Keys, 1)
				v := base(id, name+".vectors", "morph-geometry", "source", 3)
				v.SourceElements = len(target.Vectors)
				out = append(out, v)
			}
		}
		if !handled {
			v := base(id, path, "unclassified", "source", 0)
			v.References = r.References
			v.Issue = "typed component ledger not available; source retained"
			out = append(out, v)
		}
	}
	if block.Interpolator >= 0 {
		visit(block.Interpolator, "input")
	} else if block.Controller >= 0 {
		visit(block.Controller, "controller")
	} else {
		visit(-1, "input")
	}
	return out
}
