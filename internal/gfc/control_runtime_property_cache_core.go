package gfc

import (
	"encoding/binary"
	"errors"
)

func (c *controlRuntimePropertyCache) lookup(key controlRuntimePropertyCacheKey) (position controlRuntimePropertyCacheNode, found bool, err error) {
	if !c.valid() {
		return position, false, errControlRuntimePropertyCache
	}
	address := c.word(8) + (key.hash()&(c.word(4)-1))*40
	bucket, err := c.node(address)
	if err != nil {
		return position, false, err
	}
	if bucket.word(8) >= 0xffffffb0 {
		return bucket, false, nil
	}
	for node := bucket; ; {
		if key.matches(node) {
			return node, true, nil
		}
		next := node.word(8)
		if next >= 0xffffff88 {
			return bucket, false, nil
		}
		node, err = c.node(next)
		if err != nil {
			return position, false, err
		}
	}
}

func (c *controlRuntimePropertyCache) copyHit(node controlRuntimePropertyCacheNode, borrowOutput func(uint32) ([]byte, error)) (accepted bool, err error) {
	if !c.valid() || !node.valid() {
		return false, errControlRuntimePropertyCache
	}
	length := node.word(0x14)
	if length != 0 {
		if borrowOutput == nil {
			return false, errControlRuntimePropertyCache
		}
		var src []byte
		if int32(length) > 16 {
			pointer := node.word(0x18)
			if pointer == 0 {
				return false, errControlRuntimePropertyCache
			}
			src, err = c.storage.BorrowRuntimePropertyCacheValue(pointer, length)
			if err != nil {
				return false, err
			}
		} else {
			src = node.bytes[0x18:0x28]
		}
		dst, borrowErr := borrowOutput(length)
		if borrowErr != nil {
			return false, borrowErr
		}
		if uint64(length) > uint64(len(src)) || uint64(length) > uint64(len(dst)) {
			return false, errControlRuntimePropertyCache
		}
		copy(dst[:length], src[:length])
		accepted = true
	}
	if node.address == c.word(0x0c) {
		return accepted, nil
	}
	previous, err := c.node(node.word(0x0c))
	if err != nil {
		return accepted, err
	}
	previous.store(0x10, node.word(0x10))
	next := node.word(0x10)
	if next != 0 {
		nextNode, err := c.node(next)
		if err != nil {
			return accepted, err
		}
		nextNode.store(0x0c, node.word(0x0c))
	} else {
		c.store(0x10, node.word(0x0c))
	}
	head, err := c.node(c.word(0x0c))
	if err != nil {
		return accepted, err
	}
	head.store(0x0c, node.address)
	headAddress := c.word(0x0c)
	node.store(0x0c, 0)
	node.store(0x10, headAddress)
	c.store(0x0c, node.address)
	return accepted, nil
}

func (c *controlRuntimePropertyCache) evictTail() (err error) {
	if !c.valid() {
		return errControlRuntimePropertyCache
	}
	tailAddress := c.word(0x10)
	if tailAddress == 0 {
		return nil
	}
	tail, err := c.node(tailAddress)
	if err != nil {
		return err
	}
	var key controlRuntimePropertyCacheKey
	copy(key[:], tail.bytes[:8])
	bucketAddress := c.word(8) + (key.hash()&(c.word(4)-1))*40
	bucket, err := c.node(bucketAddress)
	if err != nil {
		return err
	}
	if tail.address != c.word(0x0c) {
		previous, e := c.node(tail.word(0x0c))
		if e != nil {
			return e
		}
		previous.store(0x10, 0)
		freshTail, e := c.node(c.word(0x10))
		if e != nil {
			return e
		}
		c.store(0x10, freshTail.word(0x0c))
	} else {
		c.store(0x0c, 0)
		c.store(0x10, 0)
	}
	if int32(tail.word(0x14)) > 16 {
		err = errors.Join(err, c.storage.FreeRuntimePropertyCacheValue(tail.word(0x18)))
	}
	if bucket.address == tail.address {
		replacementAddress := bucket.word(8)
		if replacementAddress >= 0xffffff88 {
			bucket.store(8, 0xffffffb0)
			binary.LittleEndian.PutUint16(bucket.bytes[0:2], 0)
			binary.LittleEndian.PutUint16(bucket.bytes[2:4], 0)
			bucket.store(4, 0)
		} else {
			replacement, e := c.node(replacementAddress)
			if e != nil {
				return errors.Join(err, e)
			}
			bucket.store(0, replacement.word(0))
			bucket.store(4, replacement.word(4))
			bucket.store(0x10, replacement.word(0x10))
			bucket.store(0x0c, replacement.word(0x0c))
			bucket.store(0x14, replacement.word(0x14))
			copy(bucket.bytes[0x18:0x28], replacement.bytes[0x18:0x28])
			bucket.store(8, replacement.word(8))
			if replacement.address == c.word(0x0c) {
				c.store(0x0c, bucket.address)
			} else {
				previous, e := c.node(bucket.word(0x0c))
				if e != nil {
					return errors.Join(err, e)
				}
				previous.store(0x10, bucket.address)
			}
			if replacement.address == c.word(0x10) {
				c.store(0x10, bucket.address)
			} else {
				next, e := c.node(bucket.word(0x10))
				if e != nil {
					return errors.Join(err, e)
				}
				next.store(0x0c, bucket.address)
			}
			err = errors.Join(err, c.storage.FreeRuntimePropertyCacheNode(replacement.address))
		}
	} else {
		previous := bucket
		for previous.word(8) != tail.address {
			next, e := c.node(previous.word(8))
			if e != nil {
				return errors.Join(err, e)
			}
			previous = next
		}
		previous.store(8, tail.word(8))
		err = errors.Join(err, c.storage.FreeRuntimePropertyCacheNode(tail.address))
	}
	c.store(0, c.word(0)-1)
	return err
}
