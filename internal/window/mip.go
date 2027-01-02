//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "unit_mesh.h"
*/
import "C"
import (
	"bonasusx5/internal/codec/bc"
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"math/bits"
	"strings"
	"unsafe"
)

func (w *Window) uploadDDS(width, height uint32, four string, levels uint32, payload []byte) (*C.x5_texture, error) {
	format, data, err := w.prepareDDSImage(width, height, four, levels, payload)
	if err != nil {
		return nil, err
	}
	return w.uploadNativeTexture(width, height, format, levels, data)
}

func (w *Window) prepareDDSImage(width, height uint32, four string, levels uint32, payload []byte) (int32, []byte, error) {
	var format int32
	var err error
	switch four {
	case "":
		format = 5
	case "DXT1":
		format = 5
		start := w.assetStart()
		inputBytes := len(payload)
		payload, err = bc.DecodeBC1(width, height, int(levels), payload)
		if err == nil {
			w.assetWork.Convert.record(start, inputBytes)
		}
	case "DXT3":
		format = 18
	case "DXT5":
		format = 19
	default:
		return 0, nil, fmt.Errorf("unsupported DDS compression %s", four)
	}
	return format, payload, err
}

func (w *Window) uploadNativeTexture(width, height uint32, format int32, levels uint32, payload []byte) (*C.x5_texture, error) {
	var mips C.int32_t
	if levels > 1 {
		mips = 1
	}
	var f C.x5_win_error
	start := w.assetStart()
	ref := C.x5_texture_dds(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(payload))), C.size_t(len(payload)), C.uint32_t(width), C.uint32_t(height), C.int32_t(format), mips, &f)
	if ref == nil {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	w.assetWork.Submit.record(start, len(payload))
	return ref, nil
}

func (w *Window) uploadLevels(h nap.DDSHeader, payload []byte) (base *C.x5_texture, extra []*C.x5_texture, err error) {
	levels := h.Levels()
	if levels == 1 || levels == uint32(bits.Len32(max(h.Width, h.Height))) {
		base, err = w.uploadDDS(h.Width, h.Height, h.FourCC, levels, payload)
		return
	}
	var held []*C.x5_texture
	defer func() {
		if err != nil {
			for _, p := range held {
				C.x5_texture_drop(p)
			}
		}
	}()
	width, height := h.Width, h.Height
	bytes := uint64(16)
	if h.FourCC == "DXT1" {
		bytes = 8
	}
	for i := uint32(0); i < levels; i++ {
		n := ((uint64(width) + 3) / 4) * ((uint64(height) + 3) / 4) * bytes
		if h.FourCC == "" {
			n = uint64(width) * uint64(height) * 4
		}
		if n > uint64(len(payload)) {
			return nil, nil, errors.New("incomplete source DDS mip")
		}
		ref, e := w.uploadDDS(width, height, h.FourCC, 1, payload[:n])
		if e != nil {
			return nil, nil, e
		}
		held = append(held, ref)
		payload = payload[n:]
		width = max(1, width/2)
		height = max(1, height/2)
	}
	return held[0], held[1:], nil
}
func mipShader(code string, tex cachedTexture, filter int) string {

	wrap := "repeat_enable"
	if len(tex.levels) != 0 {
		_, rest, found := strings.Cut(code, "sampler2D albedo_tex")
		if found {
			declaration, _, _ := strings.Cut(rest, ";")
			if strings.Contains(declaration, "repeat_disable") {
				wrap = "repeat_disable"
			}
		}
	}
	return spatialMips(code, tex, filter, "albedo_tex", "albedo", wrap)
}

func spatialMips(code string, tex cachedTexture, filter int, sampler, prefix, wrap string) string {
	return spatialMipLevels(code, len(tex.levels), tex.mipCount, filter, sampler, prefix, wrap)
}

func spatialMipLevels(code string, extra int, mipCount uint32, filter int, sampler, prefix, wrap string) string {

	words := currentOrdinaryFilterWords{min: 2, mag: 2, mip: 2}
	if filter == 0 || filter == 3 || filter == 4 {
		words.min, words.mag = 1, 1
	}
	if filter < 2 {
		words.mip = 0
	} else if filter == 3 || filter == 5 {
		words.mip = 1
	}
	return spatialMipLevelsWords(code, extra, mipCount, words, sampler, prefix, wrap, "")
}

func samplingLevelTaps(last int, nearest bool) string {
	var b strings.Builder
	b.WriteString("if(x5_sampling.z>0.){vec4 span=x5_footprint(uv,vec2(textureSize(albedo_tex,0)),x5_sample_bias(),x5_sampling.z);")
	if last < 0 {
		b.WriteString("float selected=max(floor(span.w+0.5),0.);")
	} else {
		fmt.Fprintf(&b, "float selected=clamp(span.w,0.,%.1f);", float64(last))
	}
	b.WriteString("vec4 total=vec4(0.);for(int tap=0;tap<int(span.z);tap++){vec2 at=uv+(float(tap)-0.5*(span.z-1.))*span.xy;")
	switch {
	case last < 0:
		b.WriteString("total+=textureLod(albedo_tex,at,selected);")
	case nearest:
		b.WriteString("total+=at_mip(int(floor(selected+0.5)),at);")
	default:
		b.WriteString("int lo=int(floor(selected));total+=mix(at_mip(lo,at),at_mip(lo+1,at),fract(selected));")
	}
	b.WriteString("}return total/span.z;}")
	return b.String()
}

func spatialMipLevelsWords(code string, extra int, mipCount uint32, words currentOrdinaryFilterWords, sampler, prefix, wrap, clampAxis string) string {
	count := extra + 1
	nearestLevel := words.mip == 1
	if count == 1 && clampAxis == "" && (mipCount <= 1 || !nearestLevel) {
		return code
	}
	before, fragment, ok := strings.Cut(code, "void fragment()")
	call := "texture(" + sampler + ","
	if !ok || !strings.Contains(fragment, call) {
		return code
	}
	fragment = strings.ReplaceAll(fragment, call, prefix+"_authored(")
	if count == 1 && clampAxis == "" {

		tuned := strings.ReplaceAll(samplingLevelTaps(-1, true), "albedo_tex", sampler)
		fn := fmt.Sprintf("vec4 %s_authored(vec2 uv){%svec2 p=vec2(textureSize(%s,0))*uv;float lod=0.5*log2(max(max(dot(dFdx(p),dFdx(p)),dot(dFdy(p),dFdy(p))),1e-20));return textureLod(%s,uv,max(floor(lod+0.5),0.));}\n", prefix, tuned, sampler, sampler)
		return before + fn + "void fragment()" + fragment
	}
	colorHint := ""
	if strings.Contains(code, sampler+":source_color,") {
		colorHint = "source_color,"
	}
	reader := authoredMipReader(extra, mipCount, words, sampler, prefix, wrap, clampAxis, colorHint, false)
	return before + reader + "void fragment()" + fragment
}

func authoredMipReader(extra int, mipCount uint32, words currentOrdinaryFilterWords, sampler, prefix, wrap, clampAxis, colorHint string, gradients bool) string {
	count := extra + 1
	nearestLevel := words.mip == 1
	within := "filter_linear"
	if words.min == 1 {
		within = "filter_nearest"
	}
	var names, fn strings.Builder
	for i := 1; i < count; i++ {
		fmt.Fprintf(&names, "uniform sampler2D %s_mip_%d:%s%s,%s;\n", prefix, i, colorHint, within, wrap)
	}
	last := count - 1
	fn.WriteString("vec4 at_mip(int n, vec2 uv){")
	if count == 1 {

		last = int(mipCount) - 1
		fmt.Fprintf(&fn, "int level=min(n,%d);", last)
		if clampAxis != "" {
			fn.WriteString(spatialTexelClamp("albedo_tex", "level", "uv", clampAxis))
		}
		fn.WriteString("return textureLod(albedo_tex,uv,float(level));}")
	} else {

		for i := range count {
			name := "albedo_tex"
			if i > 0 {
				name = fmt.Sprintf("albedo_mip_%d", i)
			}
			if i == 0 {
				fn.WriteString("if(n<=0)")
			} else if i < count-1 {
				fmt.Fprintf(&fn, "if(n==%d)", i)
			}
			if clampAxis != "" {
				if i < count-1 {
					fn.WriteString("{")
				}
				fn.WriteString(spatialTexelClamp(name, "0", "uv", clampAxis))
			}
			fmt.Fprintf(&fn, "return textureLod(%s,uv,0.);", name)
			if clampAxis != "" && i < count-1 {
				fn.WriteString("}")
			}
		}
		fn.WriteString("}\n")
	}
	if gradients {
		fn.WriteString("vec4 authored(vec2 uv,vec2 dx,vec2 dy){")
	} else {
		fn.WriteString("vec4 authored(vec2 uv){")
	}
	if words.mip == 0 {
		fn.WriteString("return at_mip(0,uv);}")
	} else {
		if gradients {
			fmt.Fprintf(&fn, "vec2 size=vec2(textureSize(albedo_tex,0));vec2 x=dx*size;vec2 y=dy*size;float lod=clamp(0.5*log2(max(max(dot(x,x),dot(y,y)),1e-20)),0.,%.1f);", float64(last))
		} else {
			fn.WriteString(samplingLevelTaps(last, nearestLevel))
			fmt.Fprintf(&fn, "vec2 p=vec2(textureSize(albedo_tex,0))*uv;float lod=clamp(0.5*log2(max(max(dot(dFdx(p),dFdx(p)),dot(dFdy(p),dFdy(p))),1e-20)),0.,%.1f);", float64(last))
		}
		if nearestLevel {
			fn.WriteString("return at_mip(int(floor(lod+0.5)),uv);}")
		} else {
			fn.WriteString("int i=int(floor(lod));return mix(at_mip(i,uv),at_mip(i+1,uv),fract(lod));}")
		}
	}
	body := strings.NewReplacer("albedo_tex", sampler, "albedo_mip_", prefix+"_mip_", "at_mip", prefix+"_at_mip", "authored", prefix+"_authored").Replace(fn.String())
	return names.String() + body + "\n"
}

func bindSpatialTexture(part *spatialPart, name string, tex cachedTexture) error {
	return bindSpatialMaterialTexture(part, part.material, name, name, tex)
}

func bindSpatialMaterialTexture(part *spatialPart, material nodeRef, name, prefix string, tex cachedTexture) error {
	if err := tex.checkUpload(); err != nil {
		return err
	}
	if e := bindSpatialMaterialTextureLevel(part, material, name, tex.ref); e != nil {
		return e
	}
	for i, level := range tex.levels {
		if e := bindSpatialMaterialTextureLevel(part, material, fmt.Sprintf("%s_mip_%d", prefix, i+1), level); e != nil {
			return e
		}
	}
	return nil
}

func bindSpatialMaterialTextureLevel(part *spatialPart, material nodeRef, uniform string, texture *C.x5_texture) error {

	var buf *sceneCallBuffer
	if w := part.displayTarget.owner; w != nil {
		buf = w.borrowSceneCall(uniform, 0)
		defer w.releaseSceneCall(buf)
	} else {
		buf = &sceneCallBuffer{method: append([]byte(uniform), 0)}
	}
	name := (*C.char)(unsafe.Pointer(&buf.method[0]))
	if C.x5_spatial_material_texture(part.mesh, unsafe.Pointer(material), texture, name, &buf.failure) == 0 {
		return errors.New(C.GoString(&buf.failure.text[0]))
	}
	return nil
}
