// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

type currentKFMBinaryFrame struct {
	tool                                                            *currentKFMTool
	reader                                                          *kfmReader
	metadata                                                        *KFMManager
	phase                                                           string
	action                                                          *currentKFMAction
	transition                                                      *currentKFMTransition
	pair                                                            *currentKFMTextPair
	target                                                          uint32
	chain                                                           currentKFMChain
	chainSequenceKnown, chainValueKnown                             bool
	stringSize                                                      uint32
	rawName                                                         *currentKFMRawName
	rawNameSize                                                     uint32
	rawNameSizeKnown                                                bool
	stringHeap                                                      bool
	stringStorage                                                   []byte
	stringScratch                                                   [1024]byte
	stringAllocated, stringTerminated, stringStored, stringFreed    bool
	actionCount, transitionCount, pairCount, chainCount, groupCount uint32
}

type currentKFMRawName struct {
	storage                    []byte
	read, terminated, released bool
}

func kfmBinaryDiscardedName(r *kfmReader, f *currentKFMBinaryFrame) (string, error) {
	if f == nil {
		value := r.str()
		return value, r.err
	}
	f.phase = "binary KFM: clear local name"
	f.rawName = nil
	f.rawNameSize, f.rawNameSizeKnown = 0, false
	f.phase = "binary KFM: read name length"
	size := r.word()
	if r.err != nil {
		return "", r.err
	}
	f.rawNameSize, f.rawNameSizeKnown = size, true

	if int32(size) <= 0 {
		f.phase = "binary KFM: set null name"
		f.rawName = nil
		f.phase = "binary KFM: release action name"
		return "", nil
	}
	f.phase = "binary KFM: allocate name"
	allocation := &currentKFMRawName{storage: make([]byte, int(size)+1)}
	f.phase = "binary KFM: store name pointer"
	f.rawName = allocation
	f.phase = "binary KFM: read name"
	data, err := r.take(int(size))
	if err != nil {
		r.err = err
		return "", err
	}
	copy(allocation.storage, data)
	allocation.read = true
	f.phase = "binary KFM: terminate name"
	allocation.storage[int(size)] = 0
	allocation.terminated = true

	wire := string(data)
	f.phase = "binary KFM: release action name"
	allocation.released = true
	return wire, nil
}

func (f *currentKFMBinaryFrame) mark(phase string) {
	if f != nil {
		f.phase = phase
	}
}
func kfmBinaryWord(r *kfmReader, f *currentKFMBinaryFrame, phase string) uint32 {
	f.mark(phase)
	return r.word()
}
func kfmBinaryCount(r *kfmReader, f *currentKFMBinaryFrame, phase string, minBytes int) uint32 {
	f.mark(phase)
	if f == nil {
		return uint32(r.count(minBytes))
	}

	return r.word()
}
func kfmBinaryString(r *kfmReader, f *currentKFMBinaryFrame, dst *currentKFMString, phase string) (string, error) {
	if f == nil {
		value := r.str()
		return value, r.err
	}
	m := f.tool.issuer.currentNames()
	f.phase = phase
	f.stringSize = r.word()
	if r.err != nil {
		return "", r.err
	}
	f.stringHeap = false
	f.stringStorage = nil
	f.stringAllocated, f.stringTerminated, f.stringStored, f.stringFreed = false, false, false, false

	if int32(f.stringSize) <= 0 {
		if err := dst.loadInterned(m, "", false); err != nil {
			return "", err
		}
		f.stringStored = true
		return "", nil
	}
	f.stringHeap = f.stringSize >= 1024
	if f.stringHeap {

		if uint64(f.stringSize) > uint64(r.remaining()) {
			return "", unsupportedCurrent("KFM long-string allocation for %d bytes exceeds retained source at %s", f.stringSize, phase)
		}
		f.stringStorage = make([]byte, int(f.stringSize)+1)
		f.stringAllocated = true
	}
	data, err := r.take(int(f.stringSize))
	if err != nil {
		r.err = err
		return "", err
	}
	var buffer []byte
	if f.stringHeap {
		buffer = f.stringStorage
	} else {
		buffer = f.stringScratch[:]
	}
	copy(buffer, data)
	buffer[int(f.stringSize)] = 0
	f.stringTerminated = true
	wire := string(data)
	if err := dst.loadInterned(m, wire, true); err != nil {
		return "", err
	}
	f.stringStored = true
	if f.stringHeap {
		f.stringFreed = true
	}
	return wire, nil
}
func (f *currentKFMBinaryFrame) beginAction(index int) {
	f.phase = "binary KFM: allocate action"
	a := &currentKFMAction{wireIndex: index, file: newCurrentKFMName(f.tool.issuer)}
	a.transitions.construct()
	f.action = a
}
func (f *currentKFMBinaryFrame) beginTransition(target, kind uint32) {
	f.target = target
	f.phase = "binary KFM: select transition"
	switch kind {
	case 4:
		f.transition = f.tool.defaults[0]
	case 5:
		f.transition = f.tool.defaults[1]
	default:
		f.phase = "binary KFM: allocate transition"
		f.transition = &currentKFMTransition{kind: kind, tag: 6}
	}
}
func (f *currentKFMBinaryFrame) finishTransition() error {
	f.phase = "binary KFM: index transition"
	if err := f.action.transitions.insert(f.target, f.transition); err != nil {
		return err
	}
	f.transition = nil
	return nil
}
func (f *currentKFMBinaryFrame) beginPair() {
	f.phase = "binary KFM: allocate text pair"
	f.pair = &currentKFMTextPair{first: newCurrentKFMName(f.tool.issuer), second: newCurrentKFMName(f.tool.issuer)}
}
func (f *currentKFMBinaryFrame) appendPair() error {
	f.phase = "binary KFM: append text pair"
	q := f.transition
	if q.pairsCount == q.pairsCapacity {
		capacity := uint32(1)
		if q.pairsCapacity != 0 {
			if q.pairsCapacity > math.MaxUint32/2 {
				return unsupportedCurrent("KFM text-pair capacity overflow")
			}
			capacity = q.pairsCapacity * 2
		}
		values := make([]*currentKFMTextPair, int(capacity))
		copy(values, q.pairs)
		q.pairs = values
		q.pairsCapacity = capacity
	}
	q.pairs[q.pairsCount] = f.pair
	q.pairsCount++
	f.pair = nil
	return nil
}
func (f *currentKFMBinaryFrame) appendChain() error {
	f.phase = "binary KFM: append transition record"
	q := f.transition
	if q.chainsCount == q.chainsCapacity {
		capacity := uint32(1)
		if q.chainsCapacity != 0 {
			if q.chainsCapacity > math.MaxUint32/2 {
				return unsupportedCurrent("KFM transition-record capacity overflow")
			}
			capacity = q.chainsCapacity * 2
		}
		values := make([]currentKFMChain, int(capacity))
		copy(values, q.chains)
		q.chains = values
		q.chainsCapacity = capacity
	}
	q.chains[q.chainsCount] = f.chain
	q.chainsCount++
	f.chainSequenceKnown, f.chainValueKnown = false, false
	return nil
}
func (f *currentKFMBinaryFrame) finishAction() error {
	f.phase = "binary KFM: index action"
	if err := f.tool.actions.insert(uint32(f.action.id), f.action); err != nil {
		return err
	}
	f.action = nil
	return nil
}
func (f *currentKFMBinaryFrame) stopped(cause error) error {
	if f == nil {
		return cause
	}
	return fmt.Errorf("physical KFM stopped at %s: %w", f.phase, cause)
}
