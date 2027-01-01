package nap

import (
	"bonasusx5/internal/assets"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
)

type AssetRef struct {
	Source assets.Source
	SHA256 string
}
type RestModel struct {
	AssetRef
	Records       int
	Shapes        []RestShape
	Markers       []NIFTransformRaw
	SceneOrder    []uint32
	MarkerIDs     []uint32
	markerOrigins []affine
}

func (m *RestModel) MarkerOriginPoint(index int, local NIFVec3) (NIFVec3, error) {
	if m == nil || index < 0 || index >= len(m.markerOrigins) {
		return NIFVec3{}, fmt.Errorf("missing attachment transform for marker %d", index)
	}
	return vertex(m.markerOrigins[index].apply(point(local)))
}

func (p *Pose) markerAtOrigin(id int) affine {
	frame := p.world[id]
	frame.t = [3]float64{}
	if parent := p.rig.graph[id].parent; parent >= 0 {
		frame.t = p.world[parent].t
	}
	return frame
}

func sourceBytes(c *assets.Catalog, name string) ([]byte, AssetRef, error) {
	f, src, err := c.OpenMountedAsset(name)
	if err != nil {
		return nil, AssetRef{}, err
	}
	return sourceBytesFromReader(f, src)
}

func readSourceFile(r io.Reader, size int64) ([]byte, error) {
	if size < bytes.MinRead || size > 8<<20 {
		return io.ReadAll(r)
	}
	b := bytes.NewBuffer(make([]byte, 0, int(size)+bytes.MinRead))
	_, err := b.ReadFrom(r)
	return b.Bytes(), err
}

func sourceBytesFromReader(f io.ReadCloser, src assets.Source) ([]byte, AssetRef, error) {
	data, err := readSourceFile(f, src.Size)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, AssetRef{}, err
	}
	if int64(len(data)) != src.Size {
		return nil, AssetRef{}, io.ErrUnexpectedEOF
	}
	return data, AssetRef{src, fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}
func LoadRest(c *assets.Catalog, path string) (*RestModel, error) {
	return LoadRestWithMarkers(c, path, nil)
}

func LoadRestWithMarkers(c *assets.Catalog, path string, markers []string) (*RestModel, error) {
	data, src, err := sourceBytes(c, path)
	if err != nil {
		return nil, err
	}
	m, err := DecodeGeometry(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	pose, err := m.restPose(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := &RestModel{AssetRef: src, Records: len(m.Walk.Records), Shapes: pose.Shapes}
	if len(markers) == 0 {
		return out, nil
	}
	if len(m.Walk.Roots) == 0 || m.Walk.Roots[0].Value < 0 {
		return nil, errors.New("missing NIF root for markers")
	}
	out.Markers = make([]NIFTransformRaw, len(markers))
	found := make([]bool, len(markers))
	stack := []int32{m.Walk.Roots[0].Value}
	out.MarkerIDs = make([]uint32, len(markers))
	out.markerOrigins = make([]affine, len(markers))
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		out.SceneOrder = append(out.SceneOrder, uint32(i))
		rec := m.Walk.Records[i]
		for j, name := range markers {
			if !found[j] && strings.EqualFold(rec.Name, name) && rec.Local != nil {
				out.Markers[j] = *rec.Local
				found[j] = true
				out.MarkerIDs[j] = uint32(i)
				out.markerOrigins[j] = pose.markerAtOrigin(int(i))
			}
		}
		for j := len(rec.References) - 1; j >= 0; j-- {
			link := rec.References[j]
			if link.Value >= 0 && strings.HasPrefix(link.Role, "child[") {
				stack = append(stack, link.Value)
			}
		}
	}
	for i, ok := range found {
		if !ok {
			return nil, fmt.Errorf("%s has no scene marker %q", path, markers[i])
		}
	}
	return out, nil
}

func KFMModel(c *assets.Catalog, name string) (string, AssetRef, error) {
	data, src, err := sourceBytes(c, name)
	if err != nil {
		return "", src, err
	}
	envelope, err := readKFMEnvelope(data)
	if err != nil {
		return "", src, err
	}
	var model string
	switch envelope.version {
	case "2.0.0.0b", "1.2.4b":
		model = envelope.reader.str()
		err = envelope.reader.err
	case "1.0":
		for s := range strings.SplitSeq(string(envelope.reader.data), "\n") {
			if token, found := strings.CutPrefix(strings.TrimSuffix(s, "\r"), "MODEL#"); found {
				model, _, _ = strings.Cut(token, "#")
				break
			}
		}
	}
	if err != nil {
		return "", src, err
	}
	if model == "" {
		return "", src, errors.New("KFM has no model declaration")
	}
	return RelativeResource(name, model), src, nil
}

func RelativeResource(owner, token string) string {
	token = strings.ReplaceAll(token, "\\", "/")
	owner = strings.ReplaceAll(owner, "\\", "/")
	return owner[:strings.LastIndexByte(owner, '/')+1] + strings.TrimPrefix(token, "./")
}
