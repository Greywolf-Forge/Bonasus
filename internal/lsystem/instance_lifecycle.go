package lsystem

import "fmt"

type Instance struct {
	ID              int
	Owner           *InstanceOwner
	Definition      int
	Parent          *Instance
	Children        []*Instance
	Transform       DefinitionTransform
	Priority        InstancePriority
	ProductionIndex int32
	Listed          bool
	Excluded        bool
	Applied         bool
	Application     [4]uint32
	pool            *InstancePool
	leased          bool
	frontier        frontierLinks
}

type InstancePool struct {
	batch int
	all   []*Instance
	free  []*Instance
}

func NewInstancePool(batch int) (*InstancePool, error) {
	if batch < 1 {
		return nil, fmt.Errorf("unadmitted instance pool batch %d", batch)
	}
	return &InstancePool{batch: batch}, nil
}

func (p *InstancePool) Acquire() *Instance {
	if len(p.free) == 0 {
		for range p.batch {
			i := &Instance{ID: len(p.all), pool: p, Application: [4]uint32{0, ^uint32(0), ^uint32(0), 0xbf800000}}

			p.all = append(p.all, i)
			p.free = append(p.free, i)
		}
	}
	last := len(p.free) - 1
	i := p.free[last]
	p.free[last] = nil
	p.free = p.free[:last]
	i.leased = true
	return i
}

func (p *InstancePool) Release(i *Instance) error {
	if i == nil || i.pool != p || !i.leased {
		return fmt.Errorf("foreign or already released instance")
	}
	i.leased = false
	i.Owner, i.Parent, i.Children = nil, nil, nil
	i.frontier = frontierLinks{}
	p.free = append(p.free, i)
	return nil
}

type InstanceOwner struct {
	Root          *Instance
	detached      []*Instance
	pool          *InstancePool
	precision     DefinitionPrecision
	definition    *Definition
	first         *Instance
	frontierCount int
	enabled       bool
	failure       error
	queue         *InstanceQueue
}

func NewInstanceOwner(d *Definition, pool *InstancePool) (*InstanceOwner, error) {
	if d == nil || pool == nil || !d.Geometry.Precision.valid() || d.Bindings.Source.SHA256 != d.Geometry.Source.SHA256 || len(d.Bindings.Nodes) != len(d.Geometry.Nodes) || len(d.Bindings.Productions) != len(d.Geometry.Productions) {
		return nil, fmt.Errorf("incompatible instance definition or pool")
	}
	return &InstanceOwner{pool: pool, precision: d.Geometry.Precision, definition: d}, nil
}

func (o *InstanceOwner) FrontierEnabled() bool { return o.enabled }
func (o *InstanceOwner) Frontier() []*Instance {
	out := make([]*Instance, 0, o.frontierCount)
	for i := o.first; i != nil; i = i.frontier.next {
		out = append(out, i)
	}
	return out
}
func (o *InstanceOwner) Err() error { return o.failure }

func (o *InstanceOwner) fail(err error) error {
	if o.failure == nil {
		o.failure = err
	}
	return o.failure
}
func (o *InstanceOwner) admit(i *Instance) error {
	if o.failure != nil {
		return o.failure
	}
	if i == nil || i.Owner != o || i.pool != o.pool || !i.leased {
		return o.fail(fmt.Errorf("foreign or released owner instance"))
	}
	return nil
}

type InstanceScoreFunc func(*Instance) (float32, error)

func (o *InstanceOwner) score(i *Instance, evaluate InstanceScoreFunc) error {
	if evaluate == nil {
		return o.fail(fmt.Errorf("explicit instance priority policy required"))
	}
	value, err := evaluate(i)
	if err == nil {
		err = i.Priority.Set(value)
	}
	if err != nil {
		return o.fail(err)
	}
	return nil
}

func (o *InstanceOwner) NewRoot(definition int, pose *DefinitionTransform, evaluate InstanceScoreFunc) (*Instance, error) {
	if o.failure != nil {
		return nil, o.failure
	}
	if o.Root != nil || definition < 0 || definition >= len(o.definition.Bindings.Nodes) || evaluate == nil {
		return nil, o.fail(fmt.Errorf("invalid instance root initialization"))
	}
	i, e := o.newInstance(definition, pose, evaluate)
	if e != nil {
		return nil, e
	}
	o.Root = i
	return i, nil
}

func (o *InstanceOwner) newDetached(definition int, pose DefinitionTransform, evaluate InstanceScoreFunc) (*Instance, error) {
	if o.failure != nil {
		return nil, o.failure
	}
	if definition < 0 || definition >= len(o.definition.Bindings.Nodes) || evaluate == nil {
		return nil, o.fail(fmt.Errorf("invalid special instance definition %d", definition))
	}
	i, err := o.newInstance(definition, &pose, evaluate)
	if err != nil {
		return nil, err
	}
	o.detached = append(o.detached, i)
	return i, nil
}

func (o *InstanceOwner) newInstance(definition int, pose *DefinitionTransform, evaluate InstanceScoreFunc) (*Instance, error) {
	i := o.pool.Acquire()
	i.Owner, i.Definition, i.Parent, i.Children = o, definition, nil, nil
	if pose == nil {
		i.Listed, i.ProductionIndex = false, -1
		i.Transform = DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	} else {
		i.Excluded = false
		i.Transform = *pose
	}
	if err := o.score(i, evaluate); err != nil {
		return nil, err
	}
	i.Listed, i.Excluded, i.Applied, i.ProductionIndex = false, false, false, -1
	return i, nil
}

type frontierLinks struct {
	prev, next *Instance
}

func (o *InstanceOwner) addFrontier(i *Instance) {
	i.frontier = frontierLinks{next: o.first}
	if o.first != nil {
		o.first.frontier.prev = i
	}
	o.first = i
	o.frontierCount++
	i.Listed = true
}

func (o *InstanceOwner) removeFrontier(i *Instance) {
	if !i.Listed {
		return
	}
	prev, next := i.frontier.prev, i.frontier.next
	if prev != nil {
		prev.frontier.next = next
	} else {
		o.first = next
	}
	if next != nil {
		next.frontier.prev = prev
	}
	o.frontierCount--
	i.frontier = frontierLinks{}
	i.Listed = false
}

func (o *InstanceOwner) RegisterRootFrontier() error {
	if err := o.admit(o.Root); err != nil {
		return err
	}
	if o.Root.Listed || o.Root.frontier != (frontierLinks{}) {
		return o.fail(fmt.Errorf("instance root frontier registration already reached"))
	}
	if o.enabled {
		o.addFrontier(o.Root)
	} else {
		o.Root.Listed = false
	}
	return nil
}

func (o *InstanceOwner) SetFrontierEnabled(enabled bool) error {
	if o.failure != nil {
		return o.failure
	}
	if o.enabled == enabled {
		return nil
	}
	o.enabled = enabled
	if !enabled {
		for o.first != nil {
			o.removeFrontier(o.first)
		}
		return nil
	}
	if o.Root != nil {
		pending := []*Instance{o.Root}
		for index := 0; index < len(pending); index++ {
			i := pending[index]
			if len(i.Children) == 0 {
				o.addFrontier(i)
			} else {
				i.Listed = false
				pending = append(pending, i.Children...)
			}
		}
	}
	return nil
}

func (o *InstanceOwner) Expand(parent *Instance, ordinal int, evaluate InstanceScoreFunc) error {
	if err := o.admit(parent); err != nil {
		return err
	}
	if len(parent.Children) != 0 || ordinal < 0 || ordinal >= len(o.definition.Bindings.Nodes[parent.Definition].Productions) || evaluate == nil {
		return o.fail(fmt.Errorf("invalid instance expansion"))
	}
	index := o.definition.Bindings.Nodes[parent.Definition].Productions[ordinal]
	production := &o.definition.Bindings.Productions[index]
	transforms := o.definition.Geometry.Productions[index].Transforms
	if len(production.To) != len(transforms) {
		return o.fail(fmt.Errorf("inconsistent compiled production %d", index))
	}
	parent.ProductionIndex = int32(ordinal)
	wasListed := parent.Listed
	parent.Children = nil
	for n, to := range production.To {
		i := o.pool.Acquire()
		i.Owner, i.Definition, i.Parent, i.Children = o, to.Node, parent, nil
		i.Excluded, i.Listed, i.ProductionIndex = false, false, -1
		pose, err := ComposeInstanceTransform(parent.Transform, transforms[n], o.precision)
		if err != nil {
			return o.fail(err)
		}
		i.Transform, i.Applied = pose, false
		if err := o.score(i, evaluate); err != nil {
			return err
		}

		if n == 0 {
			parent.Children = make([]*Instance, 0, len(production.To))
		}
		parent.Children = append(parent.Children, i)
		if wasListed && o.enabled {
			o.addFrontier(i)
		}
	}
	o.removeFrontier(parent)
	return nil
}

func (o *InstanceOwner) Collapse(parent *Instance) error {
	if err := o.admit(parent); err != nil {
		return err
	}
	parent.ProductionIndex = -1
	if len(parent.Children) == 0 {
		if parent.Listed {
			return nil
		}
		if o.enabled {
			o.addFrontier(parent)
		} else {
			parent.Listed = false
		}
		return nil
	}
	allListed := true
	for _, i := range parent.Children {
		allListed = allListed && i.Listed
		if err := o.release(i); err != nil {
			return err
		}
	}
	parent.Children = nil
	if allListed {
		if o.enabled {
			o.addFrontier(parent)
		} else {
			parent.Listed = false
		}
	}
	return nil
}

func (o *InstanceOwner) release(i *Instance) error {
	if len(i.Children) != 0 {
		if err := o.Collapse(i); err != nil {
			return err
		}
	}
	o.removeFrontier(i)
	if err := o.pool.Release(i); err != nil {
		return o.fail(err)
	}
	return nil
}

func (o *InstanceOwner) ReleaseRoot() error {
	if o.failure != nil {
		return o.failure
	}
	if o.Root != nil {
		if err := o.release(o.Root); err != nil {
			return err
		}
		o.Root = nil
	}
	for _, instance := range o.detached {
		if err := o.release(instance); err != nil {
			return err
		}
	}
	o.detached = nil
	return nil
}

func (o *InstanceOwner) ClearInstances() error {
	if o.failure != nil {
		return o.failure
	}
	for _, instance := range o.detached {
		if err := o.release(instance); err != nil {
			return err
		}
	}
	o.detached = nil
	if !o.enabled {
		if err := o.SetFrontierEnabled(true); err != nil {
			return err
		}
	}
	if o.Root != nil {
		if err := o.release(o.Root); err != nil {
			return err
		}
		o.Root = nil
	}
	o.first, o.frontierCount = nil, 0
	if o.queue != nil {

		o.queue.heap = PriorityQueue{}
		o.queue.instances = nil
		o.queue = nil
	}
	return nil
}

type InstanceQueue struct {
	heap      PriorityQueue
	instances map[*InstancePriority]*Instance
}

func (q *InstanceQueue) Pop() (*Instance, bool) {
	p, ok := q.heap.Pop()
	return q.instances[p], ok
}
func (q *InstanceQueue) Len() int { return q.heap.Len() }

func (o *InstanceOwner) PrepareQueue(evaluate InstanceScoreFunc) (*InstanceQueue, error) {
	if o.failure != nil {
		return nil, o.failure
	}
	if evaluate == nil {
		return nil, o.fail(fmt.Errorf("explicit instance priority policy required"))
	}
	q := &InstanceQueue{instances: make(map[*InstancePriority]*Instance)}
	o.queue = q
	for _, i := range o.Frontier() {
		if err := o.score(i, evaluate); err != nil {
			return nil, err
		}
		if !i.Excluded {
			if err := q.heap.Push(&i.Priority); err != nil {
				return nil, o.fail(err)
			}
			q.instances[&i.Priority] = i
		}
	}
	if o.enabled {
		if err := o.SetFrontierEnabled(false); err != nil {
			return nil, err
		}
	}
	return q, nil
}

func (o *InstanceOwner) Discard() {
	for _, i := range o.pool.all {
		if i.leased && i.Owner == o {
			o.pool.Release(i)
		}
	}
	o.Root = nil
	o.detached = nil
	o.queue = nil
	o.first, o.frontierCount = nil, 0
}
