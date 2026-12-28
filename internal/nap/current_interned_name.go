// SPDX-License-Identifier: MIT
package nap

type currentNameManager struct {
	process  *EffectIssuer
	buckets  []*currentAlphaListNode
	count    uint32
	ownsKeys bool
}

type currentNameKey struct {
	manager *currentNameManager
	storage []byte
	freed   bool
}

type currentNameOwner struct {
	manager  *currentNameManager
	key      *currentNameKey
	released bool
}

type currentNameInsertError struct {
	cause   error
	manager *currentNameManager
	entry   *currentAlphaListNode
}

func (e *currentNameInsertError) Error() string { return e.cause.Error() }
func (e *currentNameInsertError) Unwrap() error { return e.cause }

func newCurrentNameManager(process *EffectIssuer) *currentNameManager {
	return &currentNameManager{process: process, buckets: make([]*currentAlphaListNode, 647), ownsKeys: true}
}

func currentCStringHash(name string) uint32 {
	var hash uint32
	for i := 0; i < len(name) && name[i] != 0; i++ {
		hash = hash*33 + uint32(int32(int8(name[i])))
	}
	return hash
}

func (m *currentNameManager) lookup(value string) (*currentAlphaListNode, error) {
	if m == nil || m.process == nil || len(m.buckets) != 647 {
		return nil, unsupportedCurrent("interned name has no initialized process map")
	}
	value = sourceCString(value)
	for n := m.buckets[currentCStringHash(value)%uint32(len(m.buckets))]; n != nil; n = n.next {
		if n.nameKey == nil || n.nameKey.freed || n.nameKey.manager != m || len(n.nameKey.storage) == 0 {
			return nil, unsupportedCurrent("name lookup reached an unavailable canonical key")
		}
		if string(n.nameKey.storage[:len(n.nameKey.storage)-1]) == value {
			return n, nil
		}
	}
	return nil, nil
}

func (m *currentNameManager) insert(value string, refs int32) error {
	value = sourceCString(value)
	n, err := m.lookup(value)
	if err != nil {
		return err
	}
	fresh := n == nil
	if fresh {
		n, err = m.process.alphaListPool.take()
		if err != nil {
			return err
		}
	} else if m.ownsKeys {
		n.nameKey.freed = true
	}
	if uint64(len(value))+1 > uint64(^uint32(0)) {
		return &currentNameInsertError{cause: unsupportedCurrent("interned CString allocation exceeds its DWORD size"), manager: m, entry: n}
	}
	key := &currentNameKey{manager: m, storage: make([]byte, len(value)+1)}
	copy(key.storage, value)
	n.nameKey = key
	n.nameRefs.Store(refs)
	if fresh {
		bucket := currentCStringHash(value) % uint32(len(m.buckets))
		n.next = m.buckets[bucket]
		m.buckets[bucket] = n
		m.count++
	}
	return nil
}

func (m *currentNameManager) acquire(value string, present bool) (currentNameOwner, error) {
	if !present {
		return currentNameOwner{manager: m}, nil
	}
	n, err := m.lookup(value)
	if err != nil {
		return currentNameOwner{}, err
	}
	if n != nil {
		n.nameRefs.Add(1)
		return currentNameOwner{manager: m, key: n.nameKey}, nil
	}
	if err = m.insert(value, 1); err != nil {
		return currentNameOwner{}, err
	}
	n, err = m.lookup(value)
	if err != nil {
		return currentNameOwner{}, err
	}
	if n == nil {
		return currentNameOwner{}, unsupportedCurrent("name insertion has no second lookup result")
	}
	return currentNameOwner{manager: m, key: n.nameKey}, nil
}

func (m *currentNameManager) release(key *currentNameKey) (int32, error) {
	if key == nil {
		return 0, nil
	}
	if key.freed || key.manager != m || len(key.storage) == 0 {
		return 0, unsupportedCurrent("interned name release has no live key from this process")
	}
	value := string(key.storage[:len(key.storage)-1])
	n, err := m.lookup(value)
	if err != nil {
		return 0, err
	}
	if n == nil || n.nameKey != key {
		return 0, unsupportedCurrent("interned name release has no acquired canonical key")
	}
	count := n.nameRefs.Add(-1)
	if count != 0 {
		return count, nil
	}

	bucket := currentCStringHash(value) % uint32(len(m.buckets))
	var prev *currentAlphaListNode
	for current := m.buckets[bucket]; current != nil; current = current.next {
		if current.nameKey == nil || current.nameKey.freed {
			return 0, unsupportedCurrent("name removal reached an unavailable key")
		}
		if string(current.nameKey.storage[:len(current.nameKey.storage)-1]) != value {
			prev = current
			continue
		}
		if prev == nil {
			m.buckets[bucket] = current.next
		} else {
			prev.next = current.next
		}
		if m.ownsKeys {
			current.nameKey.freed = true
		}
		if err = m.process.alphaListPool.put(current); err != nil {
			return 0, err
		}
		m.count--
		return 0, nil
	}
	return 0, unsupportedCurrent("zero-reference name has no removal entry")
}

func (o *currentNameOwner) release() error {
	if o == nil || o.key == nil {
		return nil
	}
	if o.released {
		return unsupportedCurrent("interned pointer location already consumed its reference")
	}
	if _, err := o.manager.release(o.key); err != nil {
		return err
	}
	o.released = true
	return nil
}
func (o currentNameOwner) value() (string, bool, error) {
	if o.key == nil {
		return "", false, nil
	}
	if o.released || o.key.freed || o.manager == nil || o.key.manager != o.manager || len(o.key.storage) == 0 {
		return "", false, unsupportedCurrent("interned name observation reached a released key")
	}
	return string(o.key.storage[:len(o.key.storage)-1]), true, nil
}

type currentNameInput struct {
	raw                         string
	key                         *currentNameKey
	present, borrowed, readable bool
}

func currentNameLiteral(value string, present bool) currentNameInput {
	return currentNameInput{raw: value, present: present, readable: true}
}
func (o currentNameOwner) borrow(present bool) currentNameInput {
	return currentNameInput{key: o.key, present: present, borrowed: true,
		readable: !o.released && present == (o.key != nil) && (o.key == nil || o.manager != nil && o.key.manager == o.manager)}
}
func (i currentNameInput) read(m *currentNameManager) (string, bool, error) {
	if !i.readable {
		return "", false, unsupportedCurrent("interned name argument has no owning provenance")
	}
	if !i.present {
		return "", false, nil
	}
	if !i.borrowed {
		return i.raw, true, nil
	}
	if i.key == nil || i.key.freed || i.key.manager != m || len(i.key.storage) == 0 {
		return "", false, unsupportedCurrent("interned name argument is no longer readable in this process")
	}
	return string(i.key.storage[:len(i.key.storage)-1]), true, nil
}

func (p *EffectIssuer) currentNames() *currentNameManager {
	if p == nil {
		return nil
	}
	return p.nameManager
}

func (m *currentNameManager) load(dst *currentNameOwner, input currentNameInput) error {
	if dst == nil {
		return unsupportedCurrent("interned name has no destination pointer location")
	}
	if dst.manager != m {
		return unsupportedCurrent("interned name Load mixes process owners")
	}
	value, present, err := input.read(m)
	if err != nil {
		return err
	}
	next, err := m.acquire(value, present)
	if err != nil {
		return err
	}
	*dst = next
	return nil
}

func (m *currentNameManager) replace(dst *currentNameOwner, input currentNameInput) error {
	if dst == nil {
		return unsupportedCurrent("interned name has no destination pointer location")
	}
	if dst.manager != m {
		return unsupportedCurrent("interned name replacement mixes process owners")
	}
	if err := dst.release(); err != nil {
		return err
	}
	return m.load(dst, input)
}

func (o currentNameOwner) physicalValue(present bool) (string, bool, error) {
	if present != (o.key != nil) {
		return "", false, unsupportedCurrent("physical name has no acquired pointer provenance")
	}
	return o.value()
}

func (c *nativeInlineCopy) copyName(dst *currentNameOwner, source currentNameOwner, present bool) (string, bool, error) {
	m := c.process.currentNames()
	if !present {
		if err := m.replace(dst, currentNameLiteral("", false)); err != nil {
			return "", false, err
		}
		return dst.value()
	}
	if !c.policy.known {
		return "", false, unsupportedCurrent("native ObjectNET non-NULL name requires actual process clone policy")
	}
	switch c.policy.mode {
	case 1:
		if err := m.replace(dst, source.borrow(true)); err != nil {
			return "", false, err
		}
	case 2:
		value, _, err := source.borrow(true).read(m)
		if err != nil {
			return "", false, err
		}
		if err = m.replace(dst, currentNameLiteral(value+string([]byte{c.policy.suffix}), true)); err != nil {
			return "", false, err
		}
	default:
		return "", false, nil
	}
	return dst.value()
}

func newCurrentNameLocations(m *currentNameManager, count int) []currentNameOwner {
	out := make([]currentNameOwner, count)
	for i := range out {
		out[i].manager = m
	}
	return out
}
