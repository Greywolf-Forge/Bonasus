// SPDX-License-Identifier: MIT
package nap

import (
	"sync"
	"sync/atomic"
)

type currentAlphaListNode struct {
	next, prev *currentAlphaListNode
	geometry   CurrentAccumulatorGeometry
	nameKey    *currentNameKey
	nameRefs   atomic.Int32
}
type currentAlphaListPool struct {
	mu           sync.Mutex
	free, blocks *currentAlphaListNode
	records      uint32
}
type currentAlphaGeometryArray struct {
	values []CurrentAccumulatorGeometry
	freed  bool
}
type currentAlphaDepthArray struct {
	values []float32
	freed  bool
}

func (p *currentAlphaListPool) take() (*currentAlphaListNode, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	node := p.free
	if node == nil {
		n := p.records

		if n < 2 || n > ^uint32(0)/12 {
			return nil, unsupportedCurrent("Alpha list pool has an unsupported wrapped allocation size")
		}
		block := make([]currentAlphaListNode, int(n))
		n = p.records
		if n < 2 || uint64(n) > uint64(len(block)) {
			return nil, unsupportedCurrent("Alpha list pool growth changed beyond its allocated block")
		}
		block[n-1].next = nil
		for i := uint32(1); i < n-1; i++ {
			block[i].next = &block[i+1]
		}
		p.free = &block[1]
		old := p.blocks
		p.blocks = &block[0]
		block[0].next = old
		node = p.free
	}
	next := node.next
	node.geometry = CurrentAccumulatorGeometry{}
	node.nameKey = nil
	node.nameRefs.Store(0)
	node.next, node.prev = nil, nil
	p.free = next
	return node, nil
}
func (p *currentAlphaListPool) put(node *currentAlphaListNode) error {
	if node == nil {
		return unsupportedCurrent("Alpha list free reached NULL")
	}
	node.geometry = CurrentAccumulatorGeometry{}
	node.nameRefs.Store(0)
	p.mu.Lock()
	defer p.mu.Unlock()
	node.next, node.prev = p.free, nil
	node.nameKey = nil
	p.free = node
	return nil
}
func freeCurrentAlphaGeometry(a *currentAlphaGeometryArray) error {
	if a == nil {
		return nil
	}
	if a.freed {
		return unsupportedCurrent("Alpha geometry array reached a second free")
	}
	a.values = nil
	a.freed = true
	return nil
}
func freeCurrentAlphaDepth(a *currentAlphaDepthArray) error {
	if a == nil {
		return nil
	}
	if a.freed {
		return unsupportedCurrent("Alpha depth array reached a second free")
	}
	a.values = nil
	a.freed = true
	return nil
}
func newCurrentAlphaGeometry(n uint32) (*currentAlphaGeometryArray, error) {
	if n > ^uint32(0)/4 {
		return nil, unsupportedCurrent("Alpha geometry DWORD byte count wraps")
	}
	return &currentAlphaGeometryArray{values: make([]CurrentAccumulatorGeometry, int(n))}, nil
}
func newCurrentAlphaDepth(n uint32) (*currentAlphaDepthArray, error) {
	if n > ^uint32(0)/4 {
		return nil, unsupportedCurrent("Alpha depth DWORD byte count wraps")
	}
	return &currentAlphaDepthArray{values: make([]float32, int(n))}, nil
}
func (a *currentAlphaAccumulator) geometryAt(index uint32) (CurrentAccumulatorGeometry, error) {
	if a.geometry == nil || a.geometry.freed || uint64(index) >= uint64(len(a.geometry.values)) {
		return CurrentAccumulatorGeometry{}, unsupportedCurrent("Alpha draw reached unavailable geometry-array storage")
	}
	return a.geometry.values[index], nil
}

func (a *currentAlphaAccumulator) drain() error {
	for a.count != 0 {
		node := a.head
		if node == nil {
			return unsupportedCurrent("Alpha list count reached unavailable head")
		}
		a.head = node.next
		if a.head != nil {
			a.head.prev = nil
		} else {
			a.tail = nil
		}
		if err := a.process.alphaListPool.put(node); err != nil {
			return err
		}
		a.count--
	}
	return nil
}

func (a *currentAlphaAccumulator) destroyBase() error {
	if a.life.phase == 0 {
		if err := freeCurrentAlphaGeometry(a.geometry); err != nil {
			return err
		}
		a.life.phase = 1
	}
	if a.life.phase == 1 {
		if err := freeCurrentAlphaDepth(a.depths); err != nil {
			return err
		}
		a.life.phase = 2
	}
	if a.life.phase == 2 {
		if err := a.drain(); err != nil {
			return err
		}
		a.life.phase = 3
	}
	if a.life.phase == 3 {

		for next := a.head; next != nil; {
			node := next
			next = node.next
			if err := a.process.alphaListPool.put(node); err != nil {
				return err
			}
		}
		a.count = 0
		a.head = nil
		a.tail = nil
		a.life.phase = 4
	}
	return nil
}

func (a *currentAlphaAccumulator) destroy() error {
	if err := a.destroyBase(); err != nil {
		return err
	}

	a.life.retired = true
	return nil
}
