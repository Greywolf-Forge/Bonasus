// SPDX-License-Identifier: MIT

package nap

import (
	"encoding/binary"
	"fmt"
	"math"
)

type NIFParticleDescription struct {
	Velocity                  NIFVec3
	Age, Lifespan, LastUpdate float32
	Generation, Code          uint16
}

type NIFParticleArrays struct {
	Radii, Sizes, Angles, RotationSpeeds []float32
	Rotations                            [][4]float32
	Axes                                 []NIFVec3
	Descriptions                         []NIFParticleDescription
}

type NIFParticleData struct {
	VersionCode uint32
	Geometry    NIFGeometryDataRaw
	NIFParticleArrays
	Active, Added, Base                                                           uint16
	RadiiFlag, SizesFlag, RotationsFlag, AnglesFlag, AxesFlag, RotationSpeedsFlag uint8
	Legacy                                                                        bool
	Mesh                                                                          *NIFMeshParticleData
	Old                                                                           *NIFOldParticleData

	DescriptionRotationAxes []NIFVec3
}

type NIFOldParticleData struct {
	Count                    *uint16
	Radius                   *float32
	SizesFlag, RotationsFlag uint32
	Rotations                [][4]float32
}

type NIFMeshParticleData struct {
	DefaultPool uint32
	FillPools   uint8
	Generations []uint32
	Meshes      int32
	HasPoolData bool
}

func particleOptional[T any](c *nifPayload, n int, label string, read func(*nifPayload, int, string) ([]T, error)) (uint8, []T, error) {
	flag, err := c.u8()
	if err != nil {
		return 0, nil, fmt.Errorf("%s presence: %w", label, err)
	}
	if flag == 0 {
		return 0, nil, nil
	}
	values, err := read(c, n, label)
	return flag, values, err
}

func particleQuats(c *nifPayload, n int, label string) ([][4]float32, error) {
	b, err := c.take(n * 16)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	out := make([][4]float32, n)
	for i := range out {
		for j := range out[i] {
			out[i][j] = math.Float32frombits(binary.LittleEndian.Uint32(b))
			b = b[4:]
		}
	}
	return out, nil
}

func particleDescriptions(c *nifPayload, n int, legacy bool) ([]NIFParticleDescription, []NIFVec3, error) {
	stride := 28
	if legacy {
		stride = 40
	}
	b, err := c.take(n * stride)
	if err != nil {
		return nil, nil, fmt.Errorf("particle descriptions: %w", err)
	}
	rows := make([]NIFParticleDescription, n)
	var axes []NIFVec3
	if legacy {
		axes = make([]NIFVec3, n)
	}
	f := func(off int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[off:])) }
	for i := range rows {

		tail := stride - 16
		rows[i] = NIFParticleDescription{
			Velocity: NIFVec3{f(0), f(4), f(8)}, Age: f(tail), Lifespan: f(tail + 4), LastUpdate: f(tail + 8),
			Generation: binary.LittleEndian.Uint16(b[tail+12:]), Code: binary.LittleEndian.Uint16(b[tail+14:]),
		}
		if legacy {
			axes[i] = NIFVec3{f(12), f(16), f(20)}
		}
		b = b[stride:]
	}
	return rows, axes, nil
}

func (r *nifRecordReader) particleDataPrefix(physical *CurrentParticleDataReference) (NIFParticleData, error) {
	c := r.cursor
	data := NIFParticleData{VersionCode: r.version, Legacy: r.version <= 0x0a040001}
	geometry, err := decodeNIFGeometryDataRawInto(c, NIFContainerHeader{VersionCode: r.version, RecordCount: r.recordCount}, nil, physical)
	if err != nil {
		return data, err
	}
	data.Geometry = geometry
	n := int(geometry.VertexCount)
	if r.version <= 0x0a000100 {
		data.Old = &NIFOldParticleData{}
	}
	if r.version <= 0x04000002 {
		value, err := c.u16()
		if err != nil {
			return data, err
		}
		data.Old.Count = &value
	}
	if r.version <= 0x0a000100 {
		value, err := readNIFFloat32(c)
		if err != nil {
			return data, err
		}
		data.Old.Radius = &value
	} else {
		if data.RadiiFlag, data.Radii, err = particleOptional(c, n, "particle radii", readNIFFloat32Slice); err != nil {
			return data, err
		}
	}
	if data.Active, err = c.u16(); err != nil {
		return data, err
	}
	if data.Active > geometry.VertexCount {
		return data, fmt.Errorf("%d active particles exceed capacity %d", data.Active, n)
	}
	if r.version <= 0x04000002 {
		if data.Old.SizesFlag, err = c.u32(); err != nil {
			return data, err
		}
		if data.Old.SizesFlag != 0 {
			data.SizesFlag = 1
			if data.Sizes, err = readNIFFloat32Slice(c, n, "particle sizes"); err != nil {
				return data, err
			}
		}
	} else {
		if data.SizesFlag, data.Sizes, err = particleOptional(c, n, "particle sizes", readNIFFloat32Slice); err != nil {
			return data, err
		}
		if data.Old != nil {
			data.Old.SizesFlag = uint32(data.SizesFlag)
		}
	}
	if r.version >= 0x0a000100 {
		if data.RotationsFlag, data.Rotations, err = particleOptional(c, n, "particle rotations", particleQuats); err != nil {
			return data, err
		}
	}
	if r.version < 0x0a000110 && physical != nil {

		if err := physical.MaskConsistency(0x0fff, 0x8000); err != nil {
			return data, err
		}
	}
	if r.version >= 0x14000004 {
		if data.AnglesFlag, data.Angles, err = particleOptional(c, n, "particle angles", readNIFFloat32Slice); err != nil {
			return data, err
		}
		if data.AxesFlag, data.Axes, err = particleOptional(c, n, "particle axes", readNIFVec3Slice); err != nil {
			return data, err
		}
	}
	return data, nil
}

func (r *nifRecordReader) readNiPSysData(kind string) error {
	c := r.cursor
	var physical *CurrentParticleDataReference
	if r.sourceStream != nil {
		if r.sourceRecord < 0 || r.sourceRecord >= len(r.sourceStream.records) {
			return fmt.Errorf("ParticleData Load has no current SOURCE record")
		}
		ref := r.sourceStream.records[r.sourceRecord].particleData
		physical = &ref
	}
	data, err := r.particleDataPrefix(physical)
	if err != nil {
		return err
	}
	n := int(data.Geometry.VertexCount)
	if data.Descriptions, data.DescriptionRotationAxes, err = particleDescriptions(c, n, data.Legacy); err != nil {
		return err
	}
	if r.version >= 0x14000002 {
		if data.RotationSpeedsFlag, data.RotationSpeeds, err = particleOptional(c, n, "particle rotation speeds", readNIFFloat32Slice); err != nil {
			return err
		}
	}
	if data.Added, err = c.u16(); err != nil {
		return err
	}
	if data.Base, err = c.u16(); err != nil {
		return err
	}
	if kind == "NiMeshPSysData" {
		mesh := NIFMeshParticleData{HasPoolData: r.version >= 0x0a020000}
		if mesh.HasPoolData {
			if mesh.DefaultPool, err = c.u32(); err != nil {
				return err
			}
			if mesh.FillPools, err = c.u8(); err != nil {
				return err
			}
			count, err := c.u32()
			if err != nil {
				return err
			}
			if uint64(count)*4 > uint64(c.remaining()) {
				return fmt.Errorf("truncated mesh particle generation list (%d)", count)
			}
			mesh.Generations = make([]uint32, count)
			for i := range mesh.Generations {
				mesh.Generations[i], _ = c.u32()
			}
		}
		if err = r.readRef("particle-meshes"); err != nil {
			return err
		}
		mesh.Meshes = r.references[len(r.references)-1].Value
		data.Mesh = &mesh
	}
	r.particleData = &data
	return nil
}

func (r *nifRecordReader) readOldParticlesData(kind string) error {
	if r.sourceStream != nil {
		return r.readCurrentLegacyParticleData()
	}
	data, err := r.particleDataPrefix(nil)
	if err != nil {
		return err
	}
	if (kind == "NiRotatingParticlesData" || kind == "NiParticleMeshesData") && r.version <= 0x04020200 {
		if data.Old == nil {
			data.Old = &NIFOldParticleData{}
		}
		if r.version <= 0x04000002 {
			data.Old.RotationsFlag, err = r.cursor.u32()
		} else {
			var flag uint8
			flag, err = r.cursor.u8()
			data.Old.RotationsFlag = uint32(flag)
		}
		if err != nil {
			return err
		}
		if data.Old.RotationsFlag != 0 {
			data.Old.Rotations, err = particleQuats(r.cursor, int(data.Geometry.VertexCount), "old particle rotations")
			if err != nil {
				return err
			}
		}
	}
	r.particleData = &data
	return nil
}
