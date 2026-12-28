// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"
)

type WaterView struct {
	Camera         WorldFrame
	ClipPlane      [4]float32
	WorldToTexture [16]float64
	Distortion     float32
}

func (f WorldFrame) WaterViews(height float32) (reflection, refraction WaterView, err error) {
	h := float64(height)
	refracted, err := f.waterView(h, [4]float32{0, 0, -1, height + 5}, 100)
	if err != nil {
		return WaterView{}, WaterView{}, err
	}
	mirror := f
	mirror.Eye[2] = cameraWord(2*h - cameraWord(f.Eye[2]))
	mirror.Target[2] = 2*h - f.Target[2]
	mirror.Forward[2] = -f.Forward[2]
	for i := range 3 {
		mirror.Right[i] = -f.Right[i]
	}

	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		mirror.Up[i] = cameraWord(cameraWord(mirror.Right[j])*cameraWord(mirror.Forward[k]) - cameraWord(mirror.Right[k])*cameraWord(mirror.Forward[j]))
	}
	reflected, err := mirror.waterView(h, [4]float32{0, 0, 1, 4 - height}, 250)
	if err != nil {
		return WaterView{}, WaterView{}, err
	}
	return reflected, refracted, nil
}

func (f WorldFrame) waterView(h float64, clip [4]float32, numerator float64) (WaterView, error) {
	m, err := f.cameraProjection()
	if err != nil {
		return WaterView{}, err
	}

	camera := f.CurrentShaderDrawCamera()
	hit := func(x, y float32) [3]float32 {
		var ray, p [3]float32
		origin := camera.Eye
		for i := range ray {
			d, u, r := camera.Basis[3*i], camera.Basis[3*i+1], camera.Basis[3*i+2]
			if f.Orthographic {
				origin[i] = float32(origin[i]+float32(x*r)) + float32(y*u)
				ray[i] = d
				continue
			}
			ray[i] = float32(d+float32(x*r)) + float32(y*u)
		}
		t := (float32(h) - origin[2]) / ray[2]
		for i := range p {
			p[i] = origin[i] + float32(t*ray[i])
		}
		return p
	}
	frustum := camera.Frustum
	a, b := hit(frustum[1], frustum[2]), hit(frustum[0], frustum[3])
	var distance2 float64
	for i := range a {
		d := float64(a[i]) - float64(b[i])
		distance2 += d * d
	}
	scale := float32(numerator / math.Sqrt(distance2))
	if !(scale > 0) || math.IsInf(float64(scale), 0) {
		return WaterView{}, errors.New("water projection has no finite diagonal across the plane")
	}
	v := WaterView{Camera: f, ClipPlane: clip, Distortion: scale}

	for i := range 4 {
		w := float64(m[12+i])
		v.WorldToTexture[4*i] = cameraWord((w + float64(m[i])) * .5)
		v.WorldToTexture[4*i+1] = cameraWord((w - float64(m[4+i])) * .5)
		v.WorldToTexture[4*i+2] = cameraWord((w + float64(m[8+i])) * .5)
		v.WorldToTexture[4*i+3] = w
	}
	return v, nil
}
