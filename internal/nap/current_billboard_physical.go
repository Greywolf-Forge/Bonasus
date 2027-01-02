// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type currentBillboardState struct {
	mode                 uint16
	time                 uint32
	modeKnown, timeKnown bool
}

func (n *plotCurrentAV) projectedBillboardMode() *uint16 {
	if n.replaced {
		return nil
	}
	if n.billboard.modeKnown {
		return &n.billboard.mode
	}
	return n.record.BillboardMode
}

func (n *plotCurrentAV) initCurrentBillboard() {
	n.billboard = currentBillboardState{mode: 9, time: 0, modeKnown: true, timeKnown: true}
}

func (r *nifRecordReader) readCurrentBillboardNode() error {
	if err := r.readNiNode(); err != nil {
		return err
	}
	mode := currentBillboardLegacyMode(r.version, r.nodeStreamFlags)
	var err error
	if r.version >= 0x0a000102 {
		mode, err = r.cursor.u16()
	}
	r.billboardMode = &mode
	if err != nil {
		return err
	}
	if r.sourceStream != nil {
		n := r.sourceStream.records[r.sourceRecord].av
		if n == nil || n.record == nil || n.record.Type != "NiBillboardNode" {
			return unsupportedCurrent("SOURCE Billboard Load has no actual factory receiver")
		}

		n.billboard.mode, n.billboard.modeKnown = mode, true
	}
	return nil
}

func (n *plotCurrentAV) storeCurrentBillboard50(at float32, controllers bool) error {
	return n.storeCurrentBillboardUpdate(at, controllers, "+50")
}

func (n *plotCurrentAV) storeCurrentBillboard54(at float32, controllers bool) error {
	return n.storeCurrentBillboardUpdate(at, controllers, "+54")
}

func (n *plotCurrentAV) storeCurrentBillboardUpdate(at float32, controllers bool, entry string) error {
	n.billboard.time, n.billboard.timeKnown = math.Float32bits(at), true
	if !n.billboard.modeKnown {
		return unsupportedCurrent("Billboard %s reached unknown D0 after its D4 store", entry)
	}
	n.billboard.mode &^= 8
	if controllers {
		n.billboard.mode |= 8
	}
	return nil
}

func composeCurrentBillboardWorld(parent, local lsystem.DefinitionTransform) lsystem.DefinitionTransform {
	var out lsystem.DefinitionTransform
	out.Scale = float32(currentX87Mul(float64(local.Scale), float64(parent.Scale)))
	out.Rotation = currentTextureMatrixProduct(parent.Rotation, local.Rotation)
	v := currentTextureMatrixVector(parent.Rotation, NIFVec3{X: local.Translation[0], Y: local.Translation[1], Z: local.Translation[2]})
	x := currentX87Mul(float64(parent.Scale), float64(v.X))
	y := float32(currentX87Mul(float64(parent.Scale), float64(v.Y)))
	z := float32(currentX87Mul(float64(parent.Scale), float64(v.Z)))
	out.Translation[0] = float32(currentX87Add(x, float64(parent.Translation[0])))
	out.Translation[1] = float32(currentX87Add(float64(y), float64(parent.Translation[1])))
	out.Translation[2] = float32(currentX87Add(float64(z), float64(parent.Translation[2])))
	return out
}

func currentBillboardTransposeVector(m [9]float32, v [3]float32) (out [3]float32) {
	for column := range out {
		product := func(row int) float64 { return currentX87Mul(float64(m[row*3+column]), float64(v[row])) }
		out[column] = float32(currentX87Add(currentX87Add(product(2), product(1)), product(0)))
	}
	return out
}

func (s *CurrentTree) updateCurrentBillboardFacing(id int, camera NIFTransformRaw) error {
	if s == nil || !s.valid(id) {
		return unsupportedCurrent("billboard: scene node is missing or retired")
	}
	n := s.nodes[id]
	if n.replaced || n.effectSnapshot || n.record == nil || n.record.Type != "NiBillboardNode" {
		return unsupportedCurrent("billboard: expected a billboard node")
	}
	var parent lsystem.DefinitionTransform
	if n.parent >= 0 {
		if !s.valid(n.parent) {
			return unsupportedCurrent("billboard: parent transform is missing")
		}
		parent = s.nodes[n.parent].world
	} else {
		if s.ownerSet && id == s.root {
			return unsupportedCurrent("billboard: unsupported external parent reference")
		}
		if s.effects == nil || s.effects.next.Load() < 1 {
			return unsupportedCurrent("billboard: world setup requires initialized transform defaults")
		}

		profile := s.effects.ConstructionProfile()
		parent = plotIdentity()
		parent.Translation = [3]float32{profile.AVOrigin.X, profile.AVOrigin.Y, profile.AVOrigin.Z}
	}
	next := composeCurrentBillboardWorld(parent, n.local)
	if !n.billboard.modeKnown {
		return unsupportedCurrent("billboard: mode is unknown before the world transform")
	}
	mode := byte(n.billboard.mode)
	n.world = next
	if s.effects == nil || s.effects.next.Load() < 1 {
		return unsupportedCurrent("billboard: orientation requires initialized facing parameters")
	}

	adjustment := s.effects.ConstructionProfile().TextureMatrix
	switch mode & 7 {
	case 0, 3:
		var axes currentBillboardCameraAxes
		if mode&7 == 3 {
			var ok bool
			var err error
			axes, ok, err = s.currentBillboardFaceCenter(camera, n.world.Translation)
			if err != nil {
				return err
			}
			if !ok {
				break
			}
		} else {
			r := camera.Rotation
			axes = currentBillboardCameraAxes{
				forward: [3]float32{-r[0], -r[3], -r[6]},
				up:      [3]float32{r[1], r[4], r[7]},
				right:   [3]float32{r[2], r[5], r[8]},
			}
		}
		forward := currentBillboardTransposeVector(n.world.Rotation, axes.forward)
		up := currentBillboardTransposeVector(n.world.Rotation, axes.up)
		right := currentBillboardTransposeVector(n.world.Rotation, axes.right)
		length := pc24.Sqrt(currentX87Add(currentX87Mul(float64(up[1]), float64(up[1])), currentX87Mul(float64(right[1]), float64(right[1]))))
		if !(length > float64(math.Float32frombits(0x358637bd))) {

			for row := range 3 {
				adjustment[row*3], adjustment[row*3+1], adjustment[row*3+2] = -right[row], -up[row], forward[row]
			}
		} else {
			inverse := pc24.X87Div(1, length)
			a := currentX87Mul(float64(up[1]), inverse)
			b := -currentX87Mul(inverse, float64(right[1]))
			for row := range 3 {
				adjustment[row*3] = float32(currentX87Add(currentX87Mul(float64(up[row]), b), currentX87Mul(float64(right[row]), a)))
				adjustment[row*3+1] = float32(currentX87Sub(currentX87Mul(float64(up[row]), a), currentX87Mul(float64(right[row]), b)))
				adjustment[row*3+2] = forward[row]
			}
		}
	case 1:

		delta := [3]float32{
			float32(currentX87Sub(float64(camera.Translation.X), float64(n.world.Translation[0]))),
			float32(currentX87Sub(float64(camera.Translation.Y), float64(n.world.Translation[1]))),
			float32(currentX87Sub(float64(camera.Translation.Z), float64(n.world.Translation[2]))),
		}
		eye := currentBillboardTransposeVector(n.world.Rotation, delta)
		if n.world.Scale == 0 && n.faceCollapsedBillboard(eye, &adjustment) {
			break
		}
		inverseScale := pc24.X87Div(1, float64(n.world.Scale))
		x := float32(currentX87Mul(float64(eye[0]), inverseScale))
		wideZ := currentX87Mul(float64(eye[2]), inverseScale)
		z := float32(wideZ)
		length := pc24.Sqrt(currentX87Add(currentX87Mul(wideZ, float64(z)), currentX87Mul(float64(x), float64(x))))
		if !(length < float64(math.Float32frombits(0x2b8cbccc))) {

			inverseLength := float32(pc24.X87Div(1, length))
			a := currentX87Mul(float64(x), float64(inverseLength))
			b := float32(currentX87Mul(float64(z), float64(inverseLength)))
			adjustment = [9]float32{b, 0, float32(a), 0, 1, 0, float32(-a), 0, b}
		}
	case 2, 4:
		var axes currentBillboardCameraAxes
		if mode&7 == 4 {
			var ok bool
			var err error
			axes, ok, err = s.currentBillboardFaceCenter(camera, n.world.Translation)
			if err != nil {
				return err
			}
			if !ok {
				break
			}
		} else {
			r := camera.Rotation
			axes = currentBillboardCameraAxes{
				forward: [3]float32{-r[0], -r[3], -r[6]},
				up:      [3]float32{r[1], r[4], r[7]},
				right:   [3]float32{r[2], r[5], r[8]},
			}
		}

		forward := currentBillboardTransposeVector(n.world.Rotation, axes.forward)
		up := currentBillboardTransposeVector(n.world.Rotation, axes.up)
		right := currentBillboardTransposeVector(n.world.Rotation, axes.right)
		for row := range 3 {
			adjustment[row*3], adjustment[row*3+1], adjustment[row*3+2] = right[row], up[row], forward[row]
		}
	default:
		return unsupportedCurrent("billboard: unsupported orientation mode %d", mode&7)
	}
	n.world.Rotation = currentTextureMatrixProduct(n.world.Rotation, adjustment)

	if !n.childStorageKnown {
		return unsupportedCurrent("billboard: child array is missing")
	}
	for slot := 0; slot < len(n.children); slot++ {
		childID := n.children[slot]
		if childID < 0 {
			continue
		}
		if !n.billboard.modeKnown {
			return unsupportedCurrent("Billboard child callback reached unknown D0")
		}
		controllers := n.billboard.mode&8 != 0
		child, err := currentAVChild(n, childID)
		if err != nil {
			return err
		}
		if child == nil || child.effectSnapshot || child.effectLifetime == nil || child.record == nil {
			return unsupportedCurrent("Billboard child +50 has no physical typed receiver")
		}
		if !n.billboard.timeKnown {
			return unsupportedCurrent("Billboard child callback reached unknown D4")
		}

		if err := s.Update(childID, CurrentUpdate{Time: math.Float32frombits(n.billboard.time), VisitHidden: true, Controllers: controllers}); err != nil {
			return err
		}
	}
	return nil
}

func (n *plotCurrentAV) faceCollapsedBillboard(eye [3]float32, adjustment *[9]float32) bool {
	origin := n.currentDrawImport()
	if origin == nil || origin.extensionReport == nil {
		return false
	}
	x, z := float64(eye[0]), float64(eye[2])
	length := math.Hypot(x, z)
	if math.IsInf(length, 0) || math.IsNaN(length) {
		return false
	}
	if length > 0 {
		signed := math.Copysign(length, float64(n.world.Scale))
		a, b := float32(x/signed), float32(z/signed)
		*adjustment = [9]float32{b, 0, a, 0, 1, 0, -a, 0, b}
	}
	if origin.zeroScaleBillboards == nil {
		origin.zeroScaleBillboards = make(map[uint32]bool)
	}
	if record := n.record.Index; !origin.zeroScaleBillboards[record] {
		origin.zeroScaleBillboards[record] = true
		origin.extensionReport(fmt.Sprintf("Bonasus extension: %q axial billboard #%d reached zero world scale, preserved the collapsed transform without dividing by scale", origin.SourceModelPath(), record))
	}
	return true
}
