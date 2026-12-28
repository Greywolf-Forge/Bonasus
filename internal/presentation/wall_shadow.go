// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

type WallShadowMesh struct {
	Vertices [][3]float32
	UV       [][2]float32
	Indices  []int32
}

func MakeWallShadow(path [][3]float32, sun [3]float32) (WallShadowMesh, error) {
	n := len(path)
	if n < 2 {
		return WallShadowMesh{}, errors.New("Great Wall shadow needs a directed edge")
	}
	if int64(n) > (int64(math.MaxInt32)+1)/3 {
		return WallShadowMesh{}, errors.New("Great Wall shadow exceeds the mesh index representation")
	}
	line := make([][2]float32, n)
	for i, p := range path {
		line[i] = [2]float32{p[0] + 16*sun[0], p[1] + 16*sun[1]}
		for _, a := range line[i] {
			if math.IsNaN(float64(a)) || math.IsInf(float64(a), 0) {
				return WallShadowMesh{}, errors.New("Great Wall shadow has a nonfinite projected position")
			}
		}
	}
	norm := func(v [2]float32) [2]float32 {
		length := float32(math.Sqrt(float64(float32(v[0]*v[0]) + float32(v[1]*v[1]))))
		if length <= math.Float32frombits(0x358637bd) {
			return [2]float32{}
		}
		inverse := 1 / length
		return [2]float32{v[0] * inverse, v[1] * inverse}
	}
	tangents, normals := make([][2]float32, n-1), make([][2]float32, n-1)
	for i := range tangents {
		t := norm([2]float32{line[i+1][0] - line[i][0], line[i+1][1] - line[i][1]})
		tangents[i] = t
		normals[i] = norm([2]float32{0 - t[1], t[0]})
	}
	closed := n > 3 && line[0] == line[n-1]
	mesh := WallShadowMesh{Vertices: make([][3]float32, 0, n*3), UV: make([][2]float32, 0, n*3), Indices: make([]int32, 0, 12*(n-1))}
	for i, p := range line {
		a, b := i-1, i
		end := i == 0 || i == n-1
		if end {
			a, b = n-2, 0
		}
		direction := normals[b]
		if !end || closed {
			direction = norm([2]float32{normals[a][0] + normals[b][0], normals[a][1] + normals[b][1]})
		} else if i == n-1 {
			direction = normals[a]
		}
		corner := i+1 < n && (i != 0 || closed)
		width := float32(10)
		if corner {
			dot := float32(-tangents[a][1]*tangents[b][1]) + float32(-tangents[a][0]*tangents[b][0])
			coefficient := float64(min(max(dot, -1), 1))
			root := pc24.Sqrt(pc24.Mul(pc24.Add(1, coefficient), pc24.Sub(1, coefficient)))
			var middle float32
			width, middle = pc24.Miter(root, coefficient, 10, 0, 1)
			if math.IsNaN(float64(middle)) {
				return WallShadowMesh{}, errors.New("Great Wall shadow has a reversing tangent")
			}
		}
		for j := 0; j < 3; j++ {
			offset := float32(1-j) * min(width, 20)
			mesh.Vertices = append(mesh.Vertices, [3]float32{p[0] + float32(direction[0]*offset), p[1] + float32(direction[1]*offset), 0})
			mesh.UV = append(mesh.UV, [2]float32{float32(j) * .5, float32(float64(i) / float64(n-1))})
		}
		if i < n-1 {
			base := int32(3 * i)
			mesh.Indices = append(mesh.Indices, base, base+1, base+3, base+3, base+1, base+4, base+1, base+2, base+4, base+4, base+2, base+5)
		}
	}
	return mesh, nil
}
