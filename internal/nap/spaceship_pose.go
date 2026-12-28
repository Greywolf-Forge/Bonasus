// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type SpaceShipPose struct {
	Source   string
	Eye, Aim NIFVec3
	Lens     NIFCameraLens
	parts    []SpaceShipTransform
	lights   map[int]SpaceShipIllumination
}

type SpaceShipTransform struct {
	Record   int
	World    lsystem.DefinitionTransform
	Hidden   bool
	Material NIFMaterialPropertyRaw
	Mapped   bool
	Mapping  NIFTextureTransformRaw
	skin     *shipSkin
}

type shipSkin struct{ positions, normals []NIFVec3 }

func (v *SpaceShipPose) Len() int                          { return len(v.parts) }
func (v *SpaceShipPose) Part(index int) SpaceShipTransform { return v.parts[index] }

type SpaceShipProjection struct {
	origin   *CurrentImport
	source   string
	camera   CurrentCameraReference
	target   int
	eye, aim [3]float32
	pose     *Pose
	records  []int
	lights   map[int]int
}

func (a *CurrentAsset) ShipProjection(cameraNode string) (*SpaceShipProjection, error) {
	if a == nil || a.Origin == nil {
		return nil, errors.New("ship projection requires an acquired model")
	}
	i := a.Origin
	tree := i.Tree()
	root := tree.Find(i.Root(), cameraNode)
	if root < 0 {
		return nil, fmt.Errorf("missing spaceship camera node %q", cameraNode)
	}
	camera, err := tree.FindCurrentCameraReference(root)
	if err != nil {
		return nil, err
	}
	if camera.IsNull() {
		return nil, errors.New("spaceship camera node has no camera")
	}
	out := &SpaceShipProjection{origin: i, source: a.Reference.SHA256, camera: camera, target: -1, lights: make(map[int]int)}
	var findTarget func(int)
	findTarget = func(id int) {
		n := tree.nodes[id]
		if strings.Contains(avASCIIName(n.record.Name), ".target") {
			out.target = id
			return
		}
		for _, c := range n.children {
			if c >= 0 && out.target < 0 {
				findTarget(c)
			}
		}
	}
	findTarget(root)
	if out.target < 0 {
		return nil, errors.New("spaceship camera has no target")
	}
	view, err := i.View(-1, -1)
	if err != nil {
		return nil, err
	}
	out.pose, err = tree.Instance(view)
	if err != nil {
		return nil, err
	}
	records := make(map[int]int, len(i.records))
	for rec, objects := range i.records {
		for _, object := range objects {
			records[object] = rec
		}
		if i.rig.geometry.Walk.Records[rec].Light != nil {
			id, e := i.RecordObject(rec)
			if e != nil {
				return nil, e
			}
			out.lights[rec] = id
		}
	}
	var skin *SkinCPUProjection
	for index, sh := range out.pose.Shapes {
		record, ok := records[int(sh.Object)]
		if !ok || sh.Material == nil {
			return nil, fmt.Errorf("spaceship geometry %q has no material or record", sh.Name)
		}
		if sh.Bones != 0 && out.pose.rig.skins[index].indexed == nil {
			if skin == nil {
				skin = NewSkinCPUProjection()
			}
			if err := out.pose.EnableCurrentSkinLighting(index, skin); err != nil {
				return nil, err
			}
		}
		out.records = append(out.records, record)
	}
	eye, err := out.camera.World()
	if err != nil {
		return nil, err
	}
	aim, err := tree.World(out.target)
	if err != nil {
		return nil, err
	}
	out.eye, out.aim = eye.Translation, aim.Translation
	return out, nil
}

func (p *SpaceShipProjection) MoveCamera(delta, speed float32) error {
	eye, e := p.camera.World()
	if e != nil {
		return e
	}
	aim, e := p.origin.Tree().World(p.target)
	if e != nil {
		return e
	}
	f := min(float32(1), max(float32(0), min(delta*2.5, float32(.5))*speed))
	for j := range p.eye {
		p.eye[j] += f * (eye.Translation[j] - p.eye[j])
		p.aim[j] += f * (aim.Translation[j] - p.aim[j])
	}
	return nil
}

func (p *SpaceShipProjection) Snapshot() (*SpaceShipPose, error) {
	cam, e := p.camera.State()
	if e != nil {
		return nil, e
	}
	if cam.Orthographic {
		return nil, errors.New("spaceship requires a perspective camera")
	}
	v := &SpaceShipPose{Source: p.source, Eye: shipVec(p.eye), Aim: shipVec(p.aim), Lens: NIFCameraLens{Frustum: cam.Frustum}, parts: make([]SpaceShipTransform, len(p.records)), lights: make(map[int]SpaceShipIllumination, len(p.lights))}
	p.pose.Viewpoint = &v.Eye
	if e := p.pose.applyGraph(nil); e != nil {
		return nil, e
	}
	for j, record := range p.records {
		sh := &p.pose.Shapes[j]
		world, e := p.pose.CurrentDrawWorld(sh.Object)
		if e != nil {
			return nil, e
		}
		material := *sh.Material
		material.current = nil
		v.parts[j] = SpaceShipTransform{Record: record, World: world, Hidden: p.pose.hidden[sh.Object], Material: material}
		if tex := sh.Texturing; tex != nil && len(tex.Textures) > 0 && tex.Textures[0].HasTransform {
			mapping := tex.Textures[0].Transform
			mapping.current = currentTextureTransformState{}
			v.parts[j].Mapped, v.parts[j].Mapping = true, mapping
		}
		if sh.Bones != 0 {
			if e := p.pose.materializeShape(j); e != nil {
				return nil, e
			}
			deformed := &shipSkin{positions: slices.Clone(sh.Positions), normals: slices.Clone(sh.Normals)}

			if p.pose.current.litSkins[j] != nil {
				for k, n := range deformed.normals {
					deformed.normals[k] = shipVec(pc24.TransformPoint(world.Rotation, [3]float32{n.X, n.Y, n.Z}, nil))
				}
			}
			v.parts[j].skin = deformed
		}
	}
	for rec, id := range p.lights {
		light, e := p.origin.Tree().CurrentLight(id)
		if e != nil {
			return nil, e
		}
		world, e := p.origin.Tree().World(id)
		if e != nil {
			return nil, e
		}
		l := light.Value
		emission := SpaceShipIllumination{Position: shipVec(world.Translation), Direction: light.Direction}
		if l.Enabled && l.Dimmer >= .01 {
			emission.Ambient = scaledShipColor(l.Ambient, l.Dimmer)
			emission.Diffuse = scaledShipColor(l.Diffuse, l.Dimmer)
		}
		v.lights[rec] = emission
	}
	return v, nil
}

func (pose SpaceShipTransform) Apply(sh *RestShape) error {
	w := pose.World
	if int(sh.Object) != pose.Record || len(sh.Positions) != len(sh.Data.Vertices) || len(sh.Normals) != len(sh.Data.Normals) || len(sh.Positions) != len(sh.Normals) {
		return errors.New("ship placement does not match the retained shape")
	}
	if pose.skin != nil {
		if sh.Bones == 0 || len(pose.skin.positions) != len(sh.Positions) || len(pose.skin.normals) != len(sh.Normals) {
			return errors.New("ship skin does not match the retained geometry")
		}
		copy(sh.Positions, pose.skin.positions)
		copy(sh.Normals, pose.skin.normals)
		return nil
	}
	if sh.Bones != 0 {
		return errors.New("ship skin is missing its deformed streams")
	}
	if w.Scale == 0 {
		return errors.New("singular spaceship shape")
	}
	matrix := pc24.ScaledRotation(w.Rotation, w.Scale)
	for j, vertex := range sh.Data.Vertices {
		n := sh.Data.Normals[j]
		sh.Positions[j] = shipVec(pc24.TransformPoint(matrix, [3]float32{vertex.X, vertex.Y, vertex.Z}, &w.Translation))
		normal := pc24.TransformPoint(w.Rotation, [3]float32{n.X, n.Y, n.Z}, nil)
		if w.Scale < 0 {
			for k := range normal {
				normal[k] = -normal[k]
			}
		}
		sh.Normals[j] = shipVec(normal)
	}
	return nil
}

type SpaceShipIllumination struct{ Position, Direction, Ambient, Diffuse NIFVec3 }

func scaledShipColor(v NIFVec3, dimmer float32) NIFVec3 {
	return NIFVec3{v.X * dimmer, v.Y * dimmer, v.Z * dimmer}
}

func (v *SpaceShipPose) Light(record int) (SpaceShipIllumination, bool) {
	light, ok := v.lights[record]
	return light, ok
}

func (r *Rig) SpaceShipParts(pose *SpaceShipPose) ([]SpaceShipPart, error) {
	if pose == nil || len(r.shapes) != pose.Len() {
		return nil, errors.New("mismatched spaceship surface count")
	}
	worlds, _, err := r.shipWorlds("")
	if err != nil {
		return nil, err
	}
	shapes := make(map[int]*RestShape, len(r.shapes))
	for j := range r.shapes {
		sh := &r.shapes[j]
		shapes[int(sh.Object)] = sh
	}
	parts := make([]SpaceShipPart, pose.Len())
	for j, t := range pose.parts {
		sh := shapes[t.Record]
		if sh == nil {
			return nil, fmt.Errorf("unknown or repeated spaceship geometry record %d", t.Record)
		}
		delete(shapes, t.Record)
		part, err := r.shipPart(sh, worlds, t, true)
		if err != nil {
			return nil, fmt.Errorf("spaceship geometry %d: %w", t.Record, err)
		}
		parts[j] = part
	}
	return parts, nil
}
