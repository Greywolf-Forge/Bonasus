package nap

import (
	"bonasusx5/internal/assets"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type TileModel struct {
	Spatial  *SpatialModel
	Channels *InlineRig
	AssetRef
	Shapes   []RestShape
	Tracks   map[uint32][]TextureTrack
	Origin   NIFVec3
	Contours []NIFVec2
}

func LoadTile(c *assets.Catalog, path string, trees bool) (*TileModel, error) {
	return LoadTileSource(c, path, trees, false)
}

func LoadTileSource(c *assets.Catalog, path string, trees, channels bool) (*TileModel, error) {
	data, ref, e := sourceBytes(c, path)
	if e != nil {
		return nil, e
	}
	m, e := DecodeGeometry(data)
	if e != nil {
		return nil, e
	}
	if len(m.Walk.Roots) != 1 || m.Walk.Roots[0].Value < 0 {
		return nil, errors.New("tile requires one physical NIF root")
	}
	root := m.Walk.Records[m.Walk.Roots[0].Value]
	if root.Local == nil {
		return nil, errors.New("tile root lacks source transform")
	}
	if channels {
		rig, err := m.prepareRig(data)
		if err != nil {
			return nil, err
		}
		play, err := prepareInlineChannels(rig, m.Walk, true)
		if err != nil {
			return nil, err
		}
		return &TileModel{AssetRef: ref, Origin: root.Local.Translation, Channels: play}, nil
	}
	shapes, e := m.RestShapes(data)
	if e != nil {
		return nil, e
	}
	out := &TileModel{AssetRef: ref, Shapes: shapes, Origin: root.Local.Translation}
	for _, s := range shapes {
		if s.Shader != "Wave_Shader" {
			continue
		}
		if s.Texturing == nil {
			return nil, errors.New("wave mesh lacks its texture property")
		}
		tracks, e := s.TextureTracks(m.Walk.Records, false)
		if e != nil {
			return nil, e
		}
		if out.Tracks == nil {
			out.Tracks = make(map[uint32][]TextureTrack)
		}
		out.Tracks[s.Object] = tracks
	}
	if trees {
		out.Spatial, e = spatialModel(m.Walk.Records, int32(root.Index), shapes)
		if e != nil {
			return nil, e
		}
		var pending = []uint32{root.Index}
		seen := make(map[uint32]bool)
		for len(pending) > 0 {
			idx := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if seen[idx] {
				return nil, errors.New("repeated scene node during contour traversal")
			}
			seen[idx] = true
			node := m.Walk.Records[idx]
			for _, r := range node.References {
				if r.Value >= 0 && strings.HasPrefix(r.Role, "extra[") {
					a := m.Walk.Records[r.Value]
					if a.Name == "UserPropBuffer" {
						if a.Type != "NiStringExtraData" {
							return nil, errors.New("tile UserPropBuffer is not string data")
						}
						out.Contours, e = parseContours(a.ExtraString)
						if e != nil {
							return nil, e
						}
						return out, nil
					}
				}
			}
			for i := len(node.References) - 1; i >= 0; i-- {
				r := node.References[i]
				if strings.HasPrefix(r.Role, "child[") && r.Value >= 0 {
					pending = append(pending, uint32(r.Value))
				}
			}
		}

		return out, nil
	}
	return out, nil
}
func parseContours(text string) ([]NIFVec2, error) {
	var slots []NIFVec2
	count := -1
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "OFFSET") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, errors.New("invalid tree contour metadata")
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "OFFSETCOUNT" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 0 || count >= 0 {
				return nil, errors.New("invalid tree contour count")
			}
			count = n
			slots = append(slots, NIFVec2{})
			continue
		}
		if count < 0 || len(slots) > count || k != "OFFSET"+strconv.Itoa(len(slots)) {
			return nil, fmt.Errorf("unexpected tree offset %q", k)
		}
		sx, sy, ok := strings.Cut(v, ",")
		if !ok {
			return nil, errors.New("missing tree contour Y")
		}
		x, e := strconv.ParseFloat(strings.TrimSpace(sx), 32)
		if e != nil {
			return nil, e
		}
		y, e := strconv.ParseFloat(strings.TrimSpace(sy), 32)
		if e != nil {
			return nil, e
		}
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
			return nil, errors.New("nonfinite tree contour")
		}
		slots = append(slots, NIFVec2{float32(x), float32(y)})
	}
	if count < 0 || len(slots)-1 != count {
		return nil, errors.New("incomplete tree contour vector")
	}
	return slots, nil
}
