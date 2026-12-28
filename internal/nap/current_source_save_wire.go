// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

func (s *currentSourceStream) saveBytes(value []byte) error {
	if s == nil || s.saveWriter == nil {
		return errors.New("SOURCE Save has no physical writer")
	}
	n, err := s.saveWriter.Write(value)
	if err != nil {
		return err
	}
	if n != len(value) {
		return io.ErrShortWrite
	}
	return nil
}
func (s *currentSourceStream) saveByte(value byte) error { return s.saveBytes([]byte{value}) }
func (s *currentSourceStream) saveU16(value uint16) error {
	var raw [2]byte
	binary.LittleEndian.PutUint16(raw[:], value)
	return s.saveBytes(raw[:])
}
func (s *currentSourceStream) saveU32(value uint32) error {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	return s.saveBytes(raw[:])
}
func (s *currentSourceStream) saveFloat(value float32) error {
	return s.saveU32(math.Float32bits(value))
}

func (s *currentSourceStream) saveRawCString(value *currentRawCString) error {
	var n uint32
	if value != nil {
		var err error
		n, err = value.strlen()
		if err != nil {
			return err
		}
	}
	if err := s.saveU32(n); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	raw, err := value.span(n)
	if err != nil {
		return err
	}
	return s.saveBytes(raw)
}

func (s *currentSourceStream) saveCString(value string) error {
	value = sourceCString(value)
	if uint64(len(value)) > math.MaxUint32 {
		return unsupportedCurrent("SOURCE Save C string exceeds its DWORD length")
	}
	if err := s.saveU32(uint32(len(value))); err != nil {
		return err
	}
	if len(value) != 0 {
		return s.saveBytes([]byte(value))
	}
	return nil
}

func (s *currentSourceStream) saveInternedName(owner currentNameOwner, present bool) error {
	input := owner.borrow(present)
	value, _, err := input.read(owner.manager)
	if err != nil {
		return err
	}
	n := len(sourceCString(value))
	if uint64(n) > math.MaxUint32 {
		return unsupportedCurrent("SOURCE interned name Save exceeds its DWORD length")
	}
	if err = s.saveU32(uint32(n)); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	if _, _, err = input.read(owner.manager); err != nil {
		return err
	}
	if len(input.key.storage) < n {
		return unsupportedCurrent("SOURCE interned name Save lost its initial byte span")
	}
	return s.saveBytes(input.key.storage[:n])
}

func (s *currentSourceStream) saveLink(value currentSourceRootReference) error {
	id := uint32(math.MaxUint32)
	if !value.isNull() {
		if found, ok := s.saveIDs[value]; ok {
			id = uint32(found)
		}
	}
	return s.saveU32(id)
}

func (s *currentSourceStream) saveQuaternion(q *[4]float32) error {
	return s.saveQuaternionWithReadGuard(q, nil)
}

func (s *currentSourceStream) saveQuaternionWithReadGuard(q *[4]float32, guard func() error) error {
	if q == nil {
		return errors.New("SOURCE quaternion Save lost its receiver")
	}
	if guard != nil {
		if err := guard(); err != nil {
			return err
		}
	}
	const threshold = uint32(0x322bcc77)
	for _, i := range [...]int{1, 2, 3, 0} {
		bits := math.Float32bits(q[i])
		magnitude := bits & 0x7fffffff
		if magnitude != 0 && magnitude <= threshold {
			q[i] = 0
		}
	}
	for i := range q {
		if guard != nil {
			if err := guard(); err != nil {
				return err
			}
		}
		if err := s.saveFloat(q[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) savePose(pose *KFTransform) error {
	return s.savePoseWithReadGuard(pose, nil)
}

func (s *currentSourceStream) savePoseWithReadGuard(pose *KFTransform, guard func() error) error {
	if pose == nil {
		return errors.New("SOURCE transform Save lost its receiver")
	}
	for i := range pose.Translation {
		if guard != nil {
			if err := guard(); err != nil {
				return err
			}
		}
		if err := s.saveFloat(pose.Translation[i]); err != nil {
			return err
		}
	}
	if err := s.saveQuaternionWithReadGuard(&pose.Rotation, guard); err != nil {
		return err
	}
	if guard != nil {
		if err := guard(); err != nil {
			return err
		}
	}
	return s.saveFloat(pose.Scale)
}

func (s *currentSourceStream) saveKeyArray(keys []KFKey, mode uint32, dimension int) error {
	return s.saveKeyArrayWithReadGuard(keys, mode, dimension, nil)
}

func (s *currentSourceStream) saveKeyArrayWithReadGuard(keys []KFKey, mode uint32, dimension int, guard func() error) error {
	if mode != 1 && mode != 2 && mode != 3 && mode != 5 {
		return unsupportedCurrent("SOURCE key Save mode%d dimension%d is not qualified", mode, dimension)
	}
	for i := range keys {
		key := &keys[i]
		if guard != nil {
			if err := guard(); err != nil {
				return err
			}
		}
		if err := s.saveFloat(key.Time); err != nil {
			return err
		}
		if dimension == 4 {
			if err := s.saveQuaternionWithReadGuard(&key.Value, guard); err != nil {
				return err
			}
		} else {
			for j := 0; j < dimension; j++ {
				if guard != nil {
					if err := guard(); err != nil {
						return err
					}
				}
				if err := s.saveFloat(key.Value[j]); err != nil {
					return err
				}
			}
		}

		if mode == 2 && dimension != 4 {
			for j := 0; j < dimension; j++ {
				if guard != nil {
					if err := guard(); err != nil {
						return err
					}
				}
				if err := s.saveFloat(key.In[j]); err != nil {
					return err
				}
			}
			for j := 0; j < dimension; j++ {
				if guard != nil {
					if err := guard(); err != nil {
						return err
					}
				}
				if err := s.saveFloat(key.Out[j]); err != nil {
					return err
				}
			}
		}
		if mode == 3 {
			order := [3]int{0, 1, 2}
			if dimension == 4 {
				order = [3]int{0, 2, 1}
			}
			for _, j := range order {
				if guard != nil {
					if err := guard(); err != nil {
						return err
					}
				}
				if err := s.saveFloat(key.TCB[j]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (s *currentSourceStream) saveTrack(track *KFTrack, dimension int) error {
	if uint64(len(track.Keys)) > math.MaxUint32 {
		return unsupportedCurrent("SOURCE key Save exceeds its DWORD count")
	}
	if err := s.saveU32(uint32(len(track.Keys))); err != nil {
		return err
	}
	if len(track.Keys) == 0 {
		return nil
	}
	if err := s.saveU32(track.Mode); err != nil {
		return err
	}
	return s.saveKeyArray(track.Keys, track.Mode, dimension)
}
