package gfc

import (
	"encoding/binary"
	"errors"
)

type controlRuntimePropertyCacheValue struct {
	address uint32
	bytes   []byte
}

type controlRuntimePropertyCacheMissStorage interface {
	controlRuntimePropertyCacheStorage
	AllocateRuntimePropertyCacheValue(size uint32) (controlRuntimePropertyCacheValue, error)
	AllocateRuntimePropertyCacheNode40() (controlRuntimePropertyCacheNode, error)
}

func fillControlRuntimePropertyCache(host controlRuntimePropertyCacheRouteHost, self ActivityRef, cache *controlRuntimePropertyCache, key controlRuntimePropertyCacheKey, anchor controlRuntimePropertyFields, context, output any) (result controlRuntimePropertyCallResult, err error) {
	if host == nil || !cache.valid() || output == nil {
		return result, errControlRuntimePropertyCache
	}
	memory, ok := cache.storage.(controlRuntimePropertyCacheMissStorage)
	if !ok {
		return result, errControlRuntimePropertyCache
	}
	var localHeap, localNode uint32
	defer func() {
		if localNode != 0 {
			err = errors.Join(err, memory.FreeRuntimePropertyCacheNode(localNode))
		}
		if localHeap != 0 {
			err = errors.Join(err, memory.FreeRuntimePropertyCacheValue(localHeap))
		}
		result, err = finishControlRuntimePropertyCacheCall(host, self, result, err)
	}()
	owner := controlRuntimePropertyChainRun{host: host, self: self}
	live, err := owner.after(nil)
	if err != nil || !live {
		return result, err
	}
	size, err := queryControlRuntimePropertyTypeSize(host, binary.LittleEndian.Uint16(key[2:4]))
	if err != nil {
		return result, err
	}
	scratch, err := host.BorrowRuntimePropertyCacheScratch16()
	if err != nil {
		return result, err
	}
	if scratch.address == 0 || len(scratch.bytes) < 16 {
		return result, errControlRuntimePropertyCache
	}
	scratch.bytes = scratch.bytes[:16]
	value := scratch
	if int32(size) > 16 {
		value, err = memory.AllocateRuntimePropertyCacheValue(size)
		localHeap = value.address
		if err != nil {
			return result, err
		}
		if value.address == 0 || uint64(len(value.bytes)) < uint64(size) {
			return result, errControlRuntimePropertyCache
		}
		binary.LittleEndian.PutUint32(scratch.bytes[:4], value.address)
	}
	if anchor == nil {
		return controlRuntimePropertyCallResult{Completed: true}, nil
	}
	style, property := key.packedChainArguments()
	chain, callErr := queryControlRuntimePropertyChain(host, self, anchor, style, property, context, &value)
	live, err = owner.after(callErr)
	if err != nil || !live || !chain.Completed {
		return result, err
	}
	length := size
	if !chain.Accepted {
		if localHeap != 0 {
			address := localHeap
			localHeap = 0
			if err := memory.FreeRuntimePropertyCacheValue(address); err != nil {
				return result, err
			}
		}
		length = 0
	}

	position, _, err := cache.lookup(key)
	if err != nil {
		return result, err
	}
	node := position
	if position.word(8) >= 0xffffffb0 {
		position.store(8, 0xffffff88)
		position.store(0, binary.LittleEndian.Uint32(key[:4]))
		position.store(4, binary.LittleEndian.Uint32(key[4:8]))
	} else {
		node, err = memory.AllocateRuntimePropertyCacheNode40()
		localNode = node.address
		if err != nil {
			return result, err
		}
		if node.address == 0 {
			position.store(8, 0)
			return result, errControlRuntimePropertyCache
		}
		if !node.valid() {
			return result, errControlRuntimePropertyCache
		}
		if err := constructControlRuntimePropertyCacheNode(node, key, position.word(8)); err != nil {
			return result, err
		}
		position.store(8, node.address)
		localNode = 0
	}
	node.store(0x14, length)
	if length != 0 {
		copy(node.bytes[0x18:0x28], scratch.bytes)
		localHeap = 0
		dst, err := host.BorrowRuntimePropertyOutput(output, length)
		if err != nil {
			return result, err
		}
		if uint64(length) > uint64(len(value.bytes)) || uint64(length) > uint64(len(dst)) {
			return result, errControlRuntimePropertyCache
		}
		copy(dst[:length], value.bytes[:length])
	}
	headAddress := cache.word(0x0c)
	if headAddress != 0 {
		head, err := cache.node(headAddress)
		if err != nil {
			return result, err
		}
		head.store(0x0c, node.address)
	} else {
		cache.store(0x10, node.address)
	}
	headAddress = cache.word(0x0c)
	node.store(0x0c, 0)
	node.store(0x10, headAddress)
	cache.store(0, cache.word(0)+1)
	count, capacity := cache.word(0), cache.word(4)
	cache.store(0x0c, node.address)
	if count == capacity {
		err = cache.evictTail()
	}
	if length != 0 {
		result.AL = 1
	}
	result.Completed = err == nil
	return result, err
}
