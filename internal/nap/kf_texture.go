package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type uvBinding struct {
	controller   int32
	property     int32
	slot, member int
}

func (r *Rig) textureBinding(node int, id string) (*uvBinding, error) {
	family, tail, ok := strings.Cut(id, "-")
	slotText, operation, ok2 := strings.Cut(tail, "-")
	slot, e := strconv.Atoi(slotText)
	if !ok || !ok2 || family != "0" || e != nil || slot < 0 || strconv.Itoa(slot) != slotText {
		return nil, fmt.Errorf("unsupported texture ControllerID %q", id)
	}
	member := slices.Index([]string{"TT_TRANSLATE_U", "TT_TRANSLATE_V", "TT_ROTATE", "TT_SCALE_U", "TT_SCALE_V"}, operation)
	if member < 0 {
		return nil, fmt.Errorf("unknown texture operation %q", operation)
	}
	records := r.geometry.Walk.Records
	owner := r.localProperty(node, "NiTexturingProperty")
	if owner < 0 {
		return nil, nil
	}
	head := int32(-1)
	for _, ref := range records[owner].References {
		if ref.Role == "controller" {
			head = ref.Value
			break
		}
	}
	seen := make(map[int32]bool)
	for head >= 0 {
		if int(head) >= len(records) || seen[head] {
			return nil, errors.New("broken managed texture controller chain")
		}
		seen[head] = true
		rec := records[head]
		if t := rec.TextureMotion; t != nil && !t.ShaderMap && t.Target == owner && t.Slot == uint32(slot) && t.Member == uint32(member) {

			if _, err := bindCurrentTextureController(records, owner, head); err != nil {
				return nil, err
			}
			return &uvBinding{controller: head, property: owner, slot: slot, member: member}, nil
		}
		next := int32(-1)
		for _, ref := range rec.References {
			if ref.Role == "next" {
				next = ref.Value
				break
			}
		}
		head = next
	}
	return nil, nil
}
func (r *Rig) localProperty(node int, kind string) int32 {
	records := r.geometry.Walk.Records

	refs := records[node].References
	for index := len(refs) - 1; index >= 0; index-- {
		ref := refs[index]
		if strings.HasPrefix(ref.Role, "property[") && ref.Value >= 0 && records[ref.Value].Type == kind {
			return ref.Value
		}
	}
	return -1
}
func (p *Pose) ownTexture(id int32) {
	var source *NIFTexturingPropertyRaw
	for _, shape := range p.Shapes {
		if shape.Texturing != nil && shape.texturingID == id {
			source = shape.Texturing
			break
		}
	}
	p.ownTextureSource(id, source)
}

func (p *Pose) ownTextureSource(id int32, source *NIFTexturingPropertyRaw) {
	if p.textures == nil {
		p.textures = make(map[int32]*NIFTexturingPropertyRaw)
	}
	v := p.textures[id]
	if v == nil && source != nil {
		copy := *source
		copy.Textures = slices.Clone(copy.Textures)
		copy.ShaderTextures = slices.Clone(copy.ShaderTextures)
		loadCurrentTextureProperty(&copy)
		v = &copy
		p.textures[id] = v
	}
	if v == nil {
		return
	}
	for i := range p.Shapes {
		s := &p.Shapes[i]
		if s.Texturing == nil || s.texturingID != id {
			continue
		}
		s.Texturing = v
	}
}
func (b uvBinding) apply(p *Pose, v float32) error {
	if v == -math.MaxFloat32 {
		return errors.New("texture write requires a successful scalar sample")
	}
	if !finite32(v) || b.slot < 0 || b.member < 0 || b.member > 4 {
		return errors.New("invalid texture controller write")
	}
	prop := p.textures[b.property]
	if prop == nil || b.slot >= len(prop.Textures) || !prop.Textures[b.slot].Enabled {
		return nil
	}
	d := &prop.Textures[b.slot]
	return setCurrentTextureMember(d, uint32(b.member), v)
}
