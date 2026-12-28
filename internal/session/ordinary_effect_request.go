// SPDX-License-Identifier: MIT
package session

type TriggeredEffect struct {
	Sequence          uint64
	ID                int
	Type, Path        string
	Scale, UpdateRate float32
	Projectile        bool
	Point             [3]float32
	Rotation          float32
}
