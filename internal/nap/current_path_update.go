// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (p *currentTransformInterpolator) pathUpdateData(slot *CurrentKeyDataSlot, kind string) (*currentKeyData, error) {
	d := slot.data
	if slot.pendingRetain || slot.released {
		return nil, unsupportedCurrent("Path Update reached an incomplete owning %s slot", kind)
	}
	if d != nil && (d.life.kind != kind || d.life.snapshot != p.life.snapshot ||
		d.life.terminal || !d.loaded || d.freed) {
		return nil, unsupportedCurrent("Path Update reached unavailable %s", kind)
	}
	return d, nil
}

func (p *currentTransformInterpolator) samplePhysicalPath(at float32, matrix func() NIFMatrix3Raw, out *KFTransform, bank CurrentPathBankProcess) (bool, error) {
	if p == nil || p.path == nil || !p.loaded || p.life.terminal || out == nil {
		return false, unsupportedCurrent("Path Update lacks its completed physical input/output")
	}
	v := p.path
	if at == p.last {
		if p.value.Pose.Translation == ([3]float32{currentBlendUnset, currentBlendUnset, currentBlendUnset}) {
			out.Translation[0], out.Rotation[1], out.Scale = currentBlendUnset, currentBlendUnset, currentBlendUnset
			return false, nil
		}
		out.Translation = p.value.Pose.Translation
		if v.flags&0x20 != 0 {
			out.Rotation = p.value.Pose.Rotation
		}
		return true, nil
	}
	percent, err := p.pathUpdateData(&v.percent, "NiFloatData")
	if err != nil {
		return false, err
	}
	if percent == nil || !percent.payloadPresent {
		return false, nil
	}
	path, err := p.pathUpdateData(&v.path, "NiPosData")
	if err != nil {
		return false, err
	}
	if path == nil || !path.payloadPresent {
		return false, nil
	}
	left, right, u, err := p.locatePath(at, percent)
	if err != nil {
		return false, err
	}
	if v.flags&0x20 != 0 {
		frame, err := p.pathFollow(left, right, u, matrix, bank)
		if err != nil {
			return false, err
		}
		p.value.Pose.Rotation = lookAtQuaternion24(frame)
	}
	position, err := p.pathPosition(left, right, u)
	if err != nil {
		return false, err
	}
	p.value.Pose.Translation = position
	out.Translation = position
	if v.flags&0x20 != 0 {
		out.Rotation = p.value.Pose.Rotation
	}
	v.lastUpdate58 = at
	return true, nil
}

func (p *currentTransformInterpolator) locatePath(at float32, percent *currentKeyData) (left, right uint32, u float32, err error) {
	v := p.path

	source := currentFloatSource{keys: &percent.track, derived: percent.floatTCB}
	if len(percent.track.Keys) > 1 {
		stride, strideErr := currentKeyDataStride("NiFloatData", percent.track.Mode)
		if strideErr == nil && (!percent.strideKnown || percent.stride != stride) {
			return 0, 0, 0, unsupportedCurrent("Path Percent reached unqualified physical Float stride")
		}
		if percent.track.Mode == 3 && len(percent.floatTCB) != len(percent.track.Keys) {
			return 0, 0, 0, unsupportedCurrent("Path Percent lacks completed physical Float TCB coefficients")
		}
	}
	cursor := int(v.cursors[1])
	amount, err := source.sampleKeys(at, &cursor)
	v.cursors[1] = uint32(cursor)
	if err != nil {
		return 0, 0, 0, err
	}

	if v.flags&0x10 != 0 {
		left, right, u, err = p.pathConstantVelocity(amount)
		if err == nil {
			v.cursors[0] = left
		}
	} else {
		left, right, u, err = p.pathNonconstantVelocity(amount)
	}
	return left, right, u, err
}

func (p *currentTransformInterpolator) pathConstantVelocity(amount float32) (uint32, uint32, float32, error) {
	v := p.path
	d, err := p.pathUpdateData(&v.path, "NiPosData")
	if err != nil {
		return 0, 0, 0, err
	}
	var count uint32
	if d != nil {
		if uint64(len(d.track.Keys)) > math.MaxUint32 {
			return 0, 0, 0, unsupportedCurrent("Path key count exceeds its physical DWORD")
		}
		count = uint32(len(d.track.Keys))
	}
	if amount == 0 {
		return 0, 1, 0, nil
	}
	if amount < 0 {
		amount = float32(currentX87Add(math.Mod(float64(amount), 1), 1))
	}
	if amount == 1 {
		return count - 2, count - 1, 1, nil
	}
	if amount > 1 {
		amount = float32(math.Mod(float64(amount), 1))
	}
	distance := float32(currentX87Mul(float64(amount), float64(v.totalLength)))
	var left, right uint32 = 0, 1
	var target float32
	u := distance
	found := false
	scan := v.cache
	for left < count-1 {
		if scan == nil || scan.freed || uint64(right) >= uint64(len(scan.values)) {
			return 0, 0, 0, unsupportedCurrent("Path constant-velocity scan reached unavailable cache word")
		}
		if distance <= scan.values[right] {
			cache := v.cache
			if cache == nil || cache.freed || uint64(right) >= uint64(len(cache.values)) {
				return 0, 0, 0, unsupportedCurrent("Path constant-velocity interval lost its cache")
			}
			target = float32(currentX87Sub(float64(distance), float64(cache.values[left])))
			span := currentX87Sub(float64(cache.values[right]), float64(cache.values[left]))
			u = float32(pc24.X87Div(float64(target), span))
			found = true
			break
		}
		left++
		right++
	}
	tolerance := float64(math.Float32frombits(0x38d1b717))
	for correction := 0; correction < 32; correction++ {
		length, err := p.pathSegment(left, right, u)
		if err != nil {
			return 0, 0, 0, err
		}

		if !found {
			return 0, 0, 0, unsupportedCurrent("constant speed path interval target is uninitialized")
		}
		residual := currentX87Sub(length, float64(target))
		storedResidual := float32(residual)
		if math.Abs(residual) <= tolerance {
			return left, right, u, nil
		}
		key, coefficients, err := p.pathQuadraticKey(left, "path derivative")
		if err != nil {
			return 0, 0, 0, err
		}
		tangent := currentPathQuadraticDerivative(u, key, coefficients)
		x, y, z := float64(tangent[0]), float64(tangent[1]), float64(tangent[2])
		square := currentX87Add(currentX87Add(currentX87Mul(x, x), currentX87Mul(z, z)), currentX87Mul(y, y))
		delta := pc24.X87Div(float64(storedResidual), pc24.Sqrt(square))
		u = float32(currentX87Sub(float64(u), delta))
	}
	return left, right, u, nil
}

func (p *currentTransformInterpolator) pathQuadraticKey(index uint32, table string) (*KFKey, currentPoint3Cubic, error) {
	d, err := p.pathUpdateData(&p.path.path, "NiPosData")
	if err != nil {
		return nil, currentPoint3Cubic{}, err
	}
	var mode uint32
	if d != nil {
		mode = d.track.Mode
	}
	if mode != 2 {
		return nil, currentPoint3Cubic{}, unsupportedCurrent("Path %s mode%d is not source-qualified", table, mode)
	}
	if !d.strideKnown || d.stride != 64 {
		return nil, currentPoint3Cubic{}, unsupportedCurrent("Path callback reached unqualified physical quadratic stride")
	}
	offset := index * uint32(d.stride)
	return currentPathQuadraticLeft(d, offset/64)
}

func (p *currentTransformInterpolator) pathPosition(left, right uint32, u float32) ([3]float32, error) {
	key, coefficients, err := p.pathQuadraticKey(left, "path value")
	if err != nil {
		return [3]float32{}, err
	}
	_ = right
	return sampleCurrentPoint3Cubic(key, coefficients, u), nil
}
