package gfc

import (
	"encoding/binary"
	"errors"
)

var errControlRuntimePropertyCache = errors.New("Control property cache requires the existing physical cache, known native32 addresses and valid borrowed storage")

type controlRuntimePropertyCacheNode struct {
	address uint32
	bytes   []byte
}

func (n controlRuntimePropertyCacheNode) valid() bool {
	return n.address != 0 && n.address < 0xffffff88 && len(n.bytes) >= 40
}
func (n controlRuntimePropertyCacheNode) word(offset uint32) uint32 {
	return binary.LittleEndian.Uint32(n.bytes[offset : offset+4])
}
func (n controlRuntimePropertyCacheNode) store(offset, value uint32) {
	binary.LittleEndian.PutUint32(n.bytes[offset:offset+4], value)
}

type controlRuntimePropertyCacheStorage interface {
	BorrowRuntimePropertyCacheNode(address uint32) (controlRuntimePropertyCacheNode, error)
	BorrowRuntimePropertyCacheValue(address, size uint32) ([]byte, error)
	FreeRuntimePropertyCacheValue(address uint32) error
	FreeRuntimePropertyCacheNode(address uint32) error
}

type controlRuntimePropertyCache struct {
	header  []byte
	storage controlRuntimePropertyCacheStorage
}

func (c *controlRuntimePropertyCache) valid() bool {
	return c != nil && len(c.header) >= 20 && c.storage != nil
}
func (c *controlRuntimePropertyCache) word(offset uint32) uint32 {
	return binary.LittleEndian.Uint32(c.header[offset : offset+4])
}
func (c *controlRuntimePropertyCache) store(offset, value uint32) {
	binary.LittleEndian.PutUint32(c.header[offset:offset+4], value)
}
func (c *controlRuntimePropertyCache) node(address uint32) (controlRuntimePropertyCacheNode, error) {
	if !c.valid() || address == 0 || address >= 0xffffff88 {
		return controlRuntimePropertyCacheNode{}, errControlRuntimePropertyCache
	}
	n, err := c.storage.BorrowRuntimePropertyCacheNode(address)
	if err != nil {
		return controlRuntimePropertyCacheNode{}, err
	}
	if !n.valid() || n.address != address {
		return controlRuntimePropertyCacheNode{}, errControlRuntimePropertyCache
	}
	return n, nil
}

type controlRuntimePropertyCacheKey [8]byte

func makeControlRuntimePropertyCacheKey(style, property uint16, anchor uint32) (key controlRuntimePropertyCacheKey) {
	binary.LittleEndian.PutUint16(key[0:2], style)
	binary.LittleEndian.PutUint16(key[2:4], property)
	binary.LittleEndian.PutUint32(key[4:8], anchor)
	return
}
func (k controlRuntimePropertyCacheKey) packedChainArguments() (style, property uint32) {
	return binary.LittleEndian.Uint32(k[0:4]), binary.LittleEndian.Uint32(k[2:6])
}

func (k controlRuntimePropertyCacheKey) hash() uint32 {
	anchor := binary.LittleEndian.Uint32(k[4:8])
	return ((anchor>>10)^anchor)>>10 ^ uint32(binary.LittleEndian.Uint16(k[0:2])) ^
		uint32(binary.LittleEndian.Uint16(k[2:4])) ^ anchor
}

func (k controlRuntimePropertyCacheKey) matches(n controlRuntimePropertyCacheNode) bool {
	return binary.LittleEndian.Uint16(n.bytes[2:4]) == binary.LittleEndian.Uint16(k[2:4]) &&
		n.word(4) == binary.LittleEndian.Uint32(k[4:8]) &&
		binary.LittleEndian.Uint16(n.bytes[0:2]) == binary.LittleEndian.Uint16(k[0:2])
}

func constructControlRuntimePropertyCacheNode(n controlRuntimePropertyCacheNode, key controlRuntimePropertyCacheKey, next uint32) error {
	if !n.valid() {
		return errControlRuntimePropertyCache
	}
	binary.LittleEndian.PutUint16(n.bytes[0:2], 0)
	binary.LittleEndian.PutUint16(n.bytes[2:4], 0)
	n.store(4, 0)
	n.store(0, binary.LittleEndian.Uint32(key[0:4]))
	n.store(4, binary.LittleEndian.Uint32(key[4:8]))
	n.store(8, next)
	return nil
}
