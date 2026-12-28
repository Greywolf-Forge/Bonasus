// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"fmt"
	"sync"
)

type meshStripsCache struct {
	mu           sync.Mutex
	issuer       *nap.EffectIssuer
	used         bool
	readPoint    func(int) (uint16, error)
	key, last    uint16
	points       []uint16
	offset       int
	local, strip uint16
}

func newMeshStripsCache() *meshStripsCache {
	return &meshStripsCache{key: 0xffff, last: 0xffff}
}

func (s *meshStripsCache) triangle(key uint16, lengths, points []uint16, index uint32, output *[3]uint16) error {
	return s.triangleRead(key, func(index uint16) (uint16, error) {
		if int(index) >= len(lengths) {
			return 0, fmt.Errorf("mesh Strips length read %d outside physical allocation %d", index, len(lengths))
		}
		return lengths[index], nil
	}, points, nil, index, output)
}

func (s *meshStripsCache) triangleRead(key uint16, readLength func(uint16) (uint16, error), points []uint16, readPoint func(int) (uint16, error), index uint32, output *[3]uint16) error {
	if output == nil {
		return fmt.Errorf("mesh Strips has no caller output")
	}
	s.used = true
	requested := uint16(index)
	if s.key == key && uint32(s.last)+1 == uint32(requested) {
		s.local++
	} else {
		s.key = key
		s.strip = 0
		s.points, s.readPoint = points, readPoint
		s.offset = 0
		s.local = requested
	}
	for {
		length, err := readLength(s.strip)
		if err != nil {
			return err
		}
		extent := length - 2
		if s.local < extent {
			break
		}
		s.local -= extent
		s.strip++
		s.offset += int(length)
	}
	first, second := int(s.local), int(s.local)+1
	if s.local&1 != 0 {
		first, second = second, first
	}
	for i, delta := range [3]int{first, second, int(s.local) + 2} {
		at := s.offset + delta
		if s.readPoint != nil {
			value, err := s.readPoint(at)
			if err != nil {
				return err
			}
			output[i] = value
		} else {
			if at < 0 || at >= len(s.points) {
				return fmt.Errorf("mesh Strips index read %d outside cached allocation %d", at, len(s.points))
			}
			output[i] = s.points[at]
		}
	}
	s.last = requested
	return nil
}

func (p *ParticleProcess) meshTriangleFromStrips(key uint16, lengths, points []uint16, index uint32, output *[3]uint16) error {
	if p == nil || p.meshStrips == nil {
		return fmt.Errorf("mesh Strips has no physical process owner")
	}
	p.meshStrips.mu.Lock()
	defer p.meshStrips.mu.Unlock()
	return p.meshStrips.triangle(key, lengths, points, index, output)
}

func (s *meshStripsCache) CurrentTriStripsIssuer() *nap.EffectIssuer {
	if s == nil {
		return nil
	}
	return s.issuer
}
func (s *meshStripsCache) CurrentTriStripsTriangle(data nap.CurrentTriStripsBorrow, index uint32, output *[3]uint16) error {
	if s == nil || s.issuer == nil || data.Process() != s.issuer {
		return fmt.Errorf("mesh Strips physical Data belongs to another process")
	}
	key, err := data.Key()
	if err != nil {
		return err
	}
	points := data.Points()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.triangleRead(key, data.ReadLength, nil, points.ReadWord, index, output)
}

func (p *ParticleProcess) BindCurrentGeometryDataProcess(issuer *nap.EffectIssuer) error {
	if p == nil || p.meshStrips == nil || issuer == nil {
		return fmt.Errorf("mesh Strips binding lacks its process owners")
	}
	issuer.SetNormalTable(p.WithCurrentNormalTable)
	if p.geometryIssuer != nil {
		if p.geometryIssuer != issuer {
			return fmt.Errorf("mesh Strips process cannot change its constructor issuer")
		}
		return nil
	}
	candidate := p.meshStrips
	candidate.mu.Lock()
	if candidate.used {
		candidate.mu.Unlock()
		return fmt.Errorf("mesh Strips must bind before its first access")
	}
	candidate.issuer = issuer
	candidate.mu.Unlock()
	borrowed, err := issuer.BorrowTriStripsProcess(candidate)
	if err != nil {
		return err
	}
	shared, ok := borrowed.(*meshStripsCache)
	if !ok {
		return fmt.Errorf("mesh Strips process has a different accessor implementation")
	}
	p.meshStrips, p.geometryIssuer = shared, issuer
	return nil
}
