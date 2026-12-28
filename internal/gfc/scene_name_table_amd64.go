// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type sceneNameTable struct {
	bucketCount uint32
	buckets     *sceneNameTableBuckets
	count       uint32
	ownsKeys    bool
	dispatch    sceneNameTableDispatch
	closeCall   *sceneNameTableCloseCall
	retired     bool
}

type sceneNameTableDispatch uint8

const (
	sceneNameTableBase sceneNameTableDispatch = iota
	sceneNameTableKeyOwner
	sceneNameTableValues
	sceneNameTableFinal
)

type sceneNameTableBuckets struct {
	heads   []*sceneNameTableEntry
	retired bool
}

type sceneNameTableKey struct {
	bytes   []byte
	retired bool
}

type sceneNameTableEntry struct {
	next    *sceneNameTableEntry
	key     *sceneNameTableKey
	value   nap.CurrentAVReference
	retired bool
}

func newSceneManagerNameTable() *sceneNameTable {
	t := &sceneNameTable{}
	t.bucketCount = 37
	t.dispatch = sceneNameTableBase
	t.count = 0
	t.buckets = &sceneNameTableBuckets{heads: make([]*sceneNameTableEntry, t.bucketCount)}
	t.ownsKeys = true
	t.dispatch = sceneNameTableKeyOwner
	t.dispatch = sceneNameTableFinal
	return t
}

func (b *sceneNameTableBuckets) head(index uint32) (*sceneNameTableEntry, error) {
	if b == nil || b.retired || uint64(index) >= uint64(len(b.heads)) {
		return nil, errors.New("scene name table reached an unavailable bucket")
	}
	return b.heads[index], nil
}

func (k *sceneNameTableKey) release() error {
	if k == nil {
		return nil
	}
	if k.retired {
		return errors.New("scene name table reached an already freed key")
	}
	k.bytes = nil
	k.retired = true
	return nil
}

func (e *sceneNameTableEntry) release() error {
	if e == nil || e.retired {
		return errors.New("scene name table reached an unavailable node")
	}

	e.value = nap.CurrentAVReference{}
	e.retired = true
	return nil
}

func (b *sceneNameTableBuckets) release() error {
	if b == nil {
		return nil
	}
	if b.retired {
		return errors.New("scene name table buffer was already freed")
	}
	b.heads = nil
	b.retired = true
	return nil
}

type sceneNameTableCloseCall struct {
	phase            uint8
	ownsKeys         bool
	keyIndex         uint32
	keyLoaded        bool
	keyBucketEntered bool
	keyNode          *sceneNameTableEntry
	keyCaptured      bool
	key              *sceneNameTableKey
	keyNext          *sceneNameTableEntry
	clear            *sceneNameTableClearCall
	buffer           *sceneNameTableBuckets
}

func (t *sceneNameTable) destroy() error {
	if t == nil {
		return errors.New("scene name table terminal has no receiver")
	}
	if t.closeCall == nil {
		if t.retired {
			return errors.New("scene name table terminal reached retired storage")
		}

		t.closeCall = &sceneNameTableCloseCall{ownsKeys: t.ownsKeys}
		t.dispatch = sceneNameTableKeyOwner
	}
	c := t.closeCall
	for {
		switch c.phase {
		case 0:
			if c.ownsKeys {
				if err := c.releaseKeys(t); err != nil {
					return err
				}
			}
			c.phase = 1
		case 1:
			t.dispatch = sceneNameTableValues
			c.clear = &sceneNameTableClearCall{}
			c.phase = 2
		case 2:
			if err := c.clear.run(t); err != nil {
				return err
			}
			c.phase = 3
		case 3:
			t.dispatch = sceneNameTableBase
			c.clear = &sceneNameTableClearCall{}
			c.phase = 4
		case 4:
			if err := c.clear.run(t); err != nil {
				return err
			}
			c.phase = 5
		case 5:
			c.buffer = t.buckets
			c.phase = 6
		case 6:
			if err := c.buffer.release(); err != nil {
				return err
			}

			c.phase = 7
		case 7:
			t.retired = true
			c.phase = 8
		case 8:
			return nil
		}
	}
}

func (c *sceneNameTableCloseCall) releaseKeys(t *sceneNameTable) error {
	for c.keyBucketEntered || c.keyIndex < t.bucketCount {
		c.keyBucketEntered = true
		if !c.keyLoaded {
			var err error
			c.keyNode, err = t.buckets.head(c.keyIndex)
			if err != nil {
				return err
			}
			c.keyLoaded = true
		}
		for c.keyNode != nil {
			if !c.keyCaptured {
				if c.keyNode.retired {
					return errors.New("scene name table key traversal reached a freed node")
				}
				c.key, c.keyNext = c.keyNode.key, c.keyNode.next
				c.keyCaptured = true
			}
			if err := c.key.release(); err != nil {
				return err
			}
			c.keyNode = c.keyNext
			c.keyCaptured = false
		}
		c.keyIndex++
		c.keyLoaded = false
		c.keyBucketEntered = false
	}
	return nil
}

type sceneNameTableClearCall struct {
	bucketEntered bool
	index         uint32
	phase         uint8
	node          *sceneNameTableEntry
	done          bool
}

func (c *sceneNameTableClearCall) run(t *sceneNameTable) error {
	if c.done {
		return nil
	}
	for c.bucketEntered || c.index < t.bucketCount {
		switch c.phase {
		case 0:
			c.bucketEntered = true
			buffer := t.buckets
			node, err := buffer.head(c.index)
			if err != nil {
				return err
			}
			if node == nil {
				c.index++
				c.bucketEntered = false
				continue
			}
			if node.retired {
				return errors.New("scene name table clear reached a freed node")
			}
			c.node = node
			buffer.heads[c.index] = node.next
			c.phase = 1
		case 1:
			switch t.dispatch {
			case sceneNameTableValues, sceneNameTableBase:

			default:
				return errors.New("scene name table clear has no bound v10")
			}
			c.phase = 2
		case 2:
			switch t.dispatch {
			case sceneNameTableValues:
				if err := c.node.release(); err != nil {
					return err
				}
			case sceneNameTableBase:
				return errors.New("scene name table base clear reached MSVCR71!_purecall")
			default:
				return errors.New("scene name table clear has no bound v18")
			}
			c.node = nil
			c.phase = 0
		}
	}
	t.count = 0
	c.done = true
	return nil
}
