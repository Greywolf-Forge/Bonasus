// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
	"math/big"
)

func EntitySpatialDrawKey(class, priority int32) int32 {
	return int32(uint32(class)*100000 + uint32(priority))
}

type EntitySpatialConfig struct {
	Rectangle   [4]float32
	MaxDepth    int32
	Coefficient float32
}

func EntitySpatialMapConfig(width, height uint32, plotSize float32) (EntitySpatialConfig, error) {
	c := EntitySpatialConfig{MaxDepth: 8, Coefficient: 2}
	if !entitySpatialFinite(plotSize) {
		return c, errors.New("spatial map PLOT_SIZE is outside finite source scope")
	}

	dimension := func(n uint32) float64 {
		v := float64(int32(n))
		if int32(n) < 0 {
			v = pc24.Add(v, 4294967296)
		}
		return v
	}

	product := func(v float64) float64 {
		var out big.Float
		out.SetPrec(24).SetMode(big.ToNearestEven)
		out.Mul(new(big.Float).SetFloat64(v), new(big.Float).SetFloat64(float64(plotSize)))
		f, _ := out.Float64()
		return f
	}
	x, y, size := dimension(width), dimension(height), float64(plotSize)
	c.Rectangle[0] = float32(pc24.Sub(pc24.Mul(product(x), -.5), size))
	if !entitySpatialFinite(c.Rectangle[0]) {
		return c, errors.New("spatial map left store overflow")
	}
	c.Rectangle[1] = float32(pc24.Mul(pc24.Add(pc24.Mul(x, .5), 1), size))
	if !entitySpatialFinite(c.Rectangle[1]) {
		return c, errors.New("spatial map right store overflow")
	}
	c.Rectangle[2] = float32(pc24.Mul(pc24.Add(pc24.Mul(.5, y), 1), size))
	if !entitySpatialFinite(c.Rectangle[2]) {
		return c, errors.New("spatial map top store overflow")
	}
	c.Rectangle[3] = float32(pc24.Sub(pc24.Mul(product(y), -.5), size))
	if !entitySpatialFinite(c.Rectangle[3]) {
		return c, errors.New("spatial map bottom store overflow")
	}
	return c, nil
}

type EntitySpatialEntry struct {
	model      EntitySpatialModel
	descriptor *UnitSpatialDescriptor
	node       *entitySpatialNode
}

func NewEntitySpatialEntry(model EntitySpatialModel, descriptor *UnitSpatialDescriptor) (*EntitySpatialEntry, error) {
	if model == nil || descriptor == nil {
		return nil, errors.New("spatial entry requires its physical model and descriptor")
	}
	return &EntitySpatialEntry{model: model, descriptor: descriptor}, nil
}
func (e *EntitySpatialEntry) Model() EntitySpatialModel          { return e.model }
func (e *EntitySpatialEntry) Descriptor() *UnitSpatialDescriptor { return e.descriptor }

type EntitySpatialOwner struct {
	config   EntitySpatialConfig
	root     *entitySpatialNode
	maxSpan  float32
	count    uint32
	selected []*EntitySpatialEntry
}
type entitySpatialNode struct {
	owner       *EntitySpatialOwner
	parent      *entitySpatialNode
	children    [4]*entitySpatialNode
	center      [3]float32
	half, zHalf float32
	depth       int8
	entries     []*EntitySpatialEntry
}

func NewEntitySpatialOwner(config EntitySpatialConfig) (*EntitySpatialOwner, error) {
	for _, v := range config.Rectangle {
		if !entitySpatialFinite(v) {
			return nil, errors.New("spatial rectangle is outside finite source scope")
		}
	}
	if !entitySpatialFinite(config.Coefficient) {
		return nil, errors.New("spatial coefficient is outside finite source scope")
	}
	r := config.Rectangle
	y := pc24.Mul(pc24.Add(float64(r[2]), float64(r[3])), .5)
	x := float32(pc24.Mul(pc24.Add(float64(r[0]), float64(r[1])), .5))
	center := [3]float32{x, float32(y), 0}
	xSpan := math.Abs(pc24.Sub(float64(r[0]), float64(r[1])))
	xStored := float32(xSpan)
	yStored := float32(math.Abs(pc24.Sub(float64(r[2]), float64(r[3]))))
	span := xStored
	if xSpan < float64(yStored) {
		span = yStored
	}
	half := float32(pc24.Mul(float64(span), .5))
	if !entitySpatialFinite(center[0]) || !entitySpatialFinite(center[1]) || !entitySpatialFinite(span) {
		return nil, errors.New("spatial tree constructor store overflow")
	}
	o := &EntitySpatialOwner{config: config, maxSpan: span}
	o.root = &entitySpatialNode{owner: o, center: center, half: half, zHalf: 1}
	return o, nil
}
func (o *EntitySpatialOwner) Count() uint32      { return o.count }
func (o *EntitySpatialOwner) SelectedCount() int { return len(o.selected) }

func (o *EntitySpatialOwner) RegisterSpatial(e *EntitySpatialEntry) error {
	if err := o.entry(e); err != nil {
		return err
	}
	d := e.descriptor
	if !entitySpatialFinite(d.Center[0]) || !entitySpatialFinite(d.Center[1]) || !entitySpatialFinite(d.Radius) {
		return errors.New("spatial placement XY/radius is outside finite source scope")
	}
	if e.node == nil {
		o.count++
	}
	target := o.root
	r := o.config.Rectangle
	if d.Center[0] >= r[0] && d.Center[0] <= r[1] && d.Center[1] >= r[3] && d.Center[1] <= r[2] && d.Radius < o.maxSpan && d.Radius > math.Float32frombits(0x3dcccccd) {
		var err error
		target, err = target.place(d)
		if err != nil {
			return err
		}
	}

	return target.relocate(e)
}

func (o *EntitySpatialOwner) Relocate(e *EntitySpatialEntry, center [3]float32) error {
	if err := o.entry(e); err != nil {
		return err
	}
	e.descriptor.Center = center
	return o.RegisterSpatial(e)
}

func (o *EntitySpatialOwner) Remove(e *EntitySpatialEntry) error {
	if err := o.entry(e); err != nil {
		return err
	}
	if e.node != nil {
		e.node.remove(e)
		o.count--
	}
	o.selected = entitySpatialErase(o.selected, e)
	return nil
}
func (o *EntitySpatialOwner) entry(e *EntitySpatialEntry) error {
	if o == nil || o.root == nil || e == nil || e.descriptor == nil {
		return errors.New("spatial operation lacks its physical owner/entry/descriptor")
	}
	if e.node != nil && e.node.owner != o {
		return errors.New("spatial entry belongs to another physical tree")
	}
	return nil
}

func (n *entitySpatialNode) place(d *UnitSpatialDescriptor) (*entitySpatialNode, error) {
	next := int32(n.depth) + 1
	if next >= n.owner.config.MaxDepth {
		return n, nil
	}
	wideHalf := pc24.Mul(float64(n.half), .5)
	half := float32(wideHalf)
	xBit, yBit := 0, 0
	xStep, yStep := -wideHalf, -wideHalf
	if d.Center[0] > n.center[0] {
		xBit, xStep = 1, wideHalf
	}
	if d.Center[1] > n.center[1] {
		yBit, yStep = 1, wideHalf
	}
	center := [3]float32{float32(pc24.Add(xStep, float64(n.center[0]))), float32(pc24.Add(yStep, float64(n.center[1]))), n.center[2]}
	loose := float32(pc24.Mul(float64(n.owner.config.Coefficient), float64(half)))
	if !entitySpatialFinite(center[0]) || !entitySpatialFinite(center[1]) || !entitySpatialFinite(loose) {
		return nil, errors.New("spatial child placement store overflow")
	}
	if !entitySpatialFits(d, center, loose) {
		return n, nil
	}
	index := xBit + 2*yBit
	if n.children[index] == nil {

		n.children[index] = &entitySpatialNode{owner: n.owner, parent: n, center: center, half: half, zHalf: 1, depth: int8(next)}
	}
	return n.children[index].place(d)
}

func entitySpatialFits(d *UnitSpatialDescriptor, center [3]float32, half float32) bool {
	for axis := 0; axis < 2; axis++ {
		min := pc24.Sub(float64(center[axis]), float64(half))
		if min >= pc24.Sub(float64(d.Center[axis]), float64(d.Radius)) {
			return false
		}

		max := pc24.Add(float64(center[axis]), float64(half))
		if max < pc24.Add(float64(d.Center[axis]), float64(d.Radius)) {
			return false
		}
	}
	return true
}

func (n *entitySpatialNode) relocate(e *EntitySpatialEntry) error {
	if e.node == n {
		return nil
	}
	if e.node != nil {
		e.node.remove(e)
	}
	n.entries = append(n.entries, e)
	e.node = n
	z, radius := e.descriptor.Center[2], e.descriptor.Radius
	if !entitySpatialFinite(z) {
		return errors.New("spatial attached descriptor Z is outside finite source scope")
	}
	max := float32(pc24.Add(float64(z), float64(radius)))
	min := float32(pc24.Sub(float64(z), float64(radius)))
	changed, err := n.expandZ(min, max)
	if err != nil || !changed {
		return err
	}
	for parent := n.parent; parent != nil && changed; parent = parent.parent {

		max = float32(pc24.Add(float64(n.center[2]), float64(n.zHalf)))
		min = float32(pc24.Sub(float64(n.center[2]), float64(n.zHalf)))
		changed, err = parent.expandZ(min, max)
		if err != nil {
			return err
		}
	}
	return nil
}

func (n *entitySpatialNode) expandZ(min, max float32) (bool, error) {
	oldMax := float32(pc24.Add(float64(n.center[2]), float64(n.zHalf)))
	low := pc24.Sub(float64(n.center[2]), float64(n.zHalf))
	high, changed := oldMax, false
	if max > high {
		high, changed = max, true
	}
	if float64(min) < low {
		low, changed = float64(min), true
	}
	if !changed {
		return false, nil
	}
	wideHalf := pc24.Mul(pc24.Sub(float64(high), low), .5)
	n.zHalf = float32(wideHalf)
	n.center[2] = float32(pc24.Add(wideHalf, low))
	if !entitySpatialFinite(n.zHalf) || !entitySpatialFinite(n.center[2]) {
		return true, errors.New("spatial node Z stores overflowed after attachment")
	}
	return true, nil
}
func (n *entitySpatialNode) remove(e *EntitySpatialEntry) {
	n.entries = entitySpatialErase(n.entries, e)
	e.node = nil
}
func entitySpatialErase(entries []*EntitySpatialEntry, remove *EntitySpatialEntry) []*EntitySpatialEntry {
	write := 0
	for _, entry := range entries {
		if entry != remove {
			entries[write] = entry
			write++
		}
	}
	clear(entries[write:])
	return entries[:write]
}
func entitySpatialFinite(v float32) bool { return math.Float32bits(v)&0x7f800000 != 0x7f800000 }

func (o *EntitySpatialOwner) Contains(entry *EntitySpatialEntry) bool {
	if o == nil || o.root == nil || entry == nil || entry.node == nil || entry.node.owner != o {
		return false
	}
	for _, current := range entry.node.entries {
		if current == entry {
			return true
		}
	}
	return false
}
