//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/nap"

	"fmt"
)

type MeshObservation struct {
	Object, Geometry            uint32
	Name                        string
	Vertices, Triangles, UVSets int
	Bones                       int
	Hidden                      bool
	Shader                      string `json:",omitempty"`
	Textures                    []string
}
type UnitGeometry struct {
	Tag, NIF, SHA256 string
	Source           assets.Source
	Records          int
	Shapes           []MeshObservation
}

func InspectUnitGeometry(c *assets.Catalog, art ArtResult, tag string) (v UnitGeometry, err error) {
	for _, a := range art.Units {
		if a.Tag != tag {
			continue
		}
		model, err := nap.LoadRest(c, a.NIF)
		if err != nil {
			return v, err
		}
		v = UnitGeometry{Tag: tag, NIF: a.NIF, SHA256: model.SHA256, Source: model.Source, Records: model.Records}
		for _, s := range model.Shapes {
			v.Shapes = append(v.Shapes, MeshObservation{Object: s.Object, Geometry: s.Data.RecordIndex, Name: s.Name, Vertices: len(s.Positions), Triangles: len(s.Data.TriangleIndices) / 3, UVSets: len(s.Data.UVSets), Bones: s.Bones, Hidden: s.Hidden, Textures: s.TextureFiles, Shader: s.Shader})
		}
		return v, nil
	}
	return v, fmt.Errorf("unknown SDK unit art tag %q", tag)
}
