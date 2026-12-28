package gfc

import "errors"

const (
	ManagerFilterConsume uint32 = 0x00100000
	ManagerFilterStop    uint32 = 0x00200000
	ManagerFilterEmpty   uint32 = 0x01000000
	ManagerFilterCopy    uint32 = 0x02000000
)

type ManagerFilterInput struct {
	Event   uint16
	Payload [6]uint32
}

type ManagerFilterRecordFor[T comparable] struct {
	Output           uint16
	Receiver, Target T
	Flags            uint32
	Pattern          ManagerFilterInput
}

func managerFilterPair(flags, equalBit uint32, same bool) bool {
	if flags&equalBit != 0 {
		return same
	}
	return flags&(equalBit<<1) == 0 || !same
}

func (f ManagerFilterRecordFor[T]) Matches(target T, input ManagerFilterInput) bool {
	if !managerFilterPair(f.Flags, 1, f.Pattern.Event == input.Event) ||
		!managerFilterPair(f.Flags, 4, f.Target == target) {
		return false
	}
	if f.Flags&0xfff00 == 0 {
		return true
	}
	for i := 0; i < 2; i++ {
		if !managerFilterPair(f.Flags, uint32(0x100)<<(2*i), f.Pattern.Payload[i] == input.Payload[i]) {
			return false
		}
	}

	if f.Flags&0x7f800 == 0 {
		return true
	}
	for i := 2; i < 6; i++ {
		if !managerFilterPair(f.Flags, uint32(0x100)<<(2*i), f.Pattern.Payload[i] == input.Payload[i]) {
			return false
		}
	}
	return true
}

type ManagerFilterTransport uint8

const (
	ManagerFilterOnFilter ManagerFilterTransport = iota
	ManagerFilterTransportEmpty
	ManagerFilterTransportCopy
)

func (f ManagerFilterRecordFor[T]) Transport() ManagerFilterTransport {
	if f.Flags&ManagerFilterCopy != 0 {
		return ManagerFilterTransportCopy
	}
	if f.Flags&ManagerFilterEmpty != 0 {
		return ManagerFilterTransportEmpty
	}
	return ManagerFilterOnFilter
}

var (
	ErrManagerFilterBorrow = errors.New("GFC manager filter growth would invalidate a live slot borrow")
	ErrManagerFilterHooks  = errors.New("GFC manager filter walk requires original-input, send, handled and fallback hooks")
)

type ManagerFiltersFor[T comparable] struct {
	records []ManagerFilterRecordFor[T]
	borrows int
}

type ManagerFilterRecord = ManagerFilterRecordFor[ActivityRef]
type ManagerFilterHooks = ManagerFilterHooksFor[ActivityRef]
type ManagerFilters = ManagerFiltersFor[ActivityRef]

func NewManagerFilters(reserve int) (*ManagerFilters, error) {
	return NewManagerFiltersFor[ActivityRef](reserve)
}

func NewManagerFiltersFor[T comparable](reserve int) (*ManagerFiltersFor[T], error) {
	if reserve < 0 {
		return nil, errors.New("negative GFC manager filter reserve")
	}
	return &ManagerFiltersFor[T]{records: make([]ManagerFilterRecordFor[T], 0, reserve)}, nil
}

func (f *ManagerFiltersFor[T]) Len() int {
	if f == nil {
		return 0
	}
	return len(f.records)
}

func (f *ManagerFiltersFor[T]) Records() []ManagerFilterRecordFor[T] {
	if f == nil {
		return nil
	}
	return append([]ManagerFilterRecordFor[T](nil), f.records...)
}

func (f *ManagerFiltersFor[T]) Append(record ManagerFilterRecordFor[T]) error {
	if f.borrows != 0 && len(f.records) == cap(f.records) {
		return ErrManagerFilterBorrow
	}
	f.records = append(f.records, record)
	return nil
}

func (f *ManagerFiltersFor[T]) Remove(output uint16, receiver T) bool {
	for i := range f.records {
		if f.records[i].Output == output && f.records[i].Receiver == receiver {
			copy(f.records[i:], f.records[i+1:])
			last := len(f.records) - 1
			flags := f.records[last].Flags
			f.records[last] = ManagerFilterRecordFor[T]{Flags: flags}
			f.records = f.records[:last]
			return true
		}
	}
	return false
}

type ManagerFilterReply struct {
	Value   uint32
	Handled bool
	Cleanup func() error
}

type ManagerFilterHooksFor[T comparable] struct {
	OnFilterEvent uint16
	Current       func() (bool, error)
	Read          func() (ManagerFilterInput, error)
	Send          func(ManagerFilterRecordFor[T], ManagerFilterTransport) (ManagerFilterReply, error)
	MarkHandled   func()
	Fallback      func() (uint32, error)
}

func managerFilterCurrent[T comparable](h ManagerFilterHooksFor[T]) (bool, error) {
	if h.Current != nil {
		return h.Current()
	}
	return true, nil
}

func managerFilterFallback[T comparable](h ManagerFilterHooksFor[T]) (uint32, bool, error) {
	live, err := managerFilterCurrent(h)
	if err != nil || !live {
		return 0, false, err
	}
	value, err := h.Fallback()
	live, after := managerFilterCurrent(h)
	err = errors.Join(err, after)
	return value, live && err == nil, err
}

func (f *ManagerFiltersFor[T]) call(slot *ManagerFilterRecordFor[T], h ManagerFilterHooksFor[T]) (reply ManagerFilterReply, stop, live bool, err error) {
	f.borrows++
	defer func() { f.borrows-- }()
	reply, err = h.Send(*slot, slot.Transport())
	live, after := managerFilterCurrent(h)
	err = errors.Join(err, after)
	if err != nil || !live {
		return
	}
	if reply.Handled {
		h.MarkHandled()
	}
	stop = slot.Flags&ManagerFilterStop != 0
	return
}

func (f *ManagerFiltersFor[T]) Walk(target T, h ManagerFilterHooksFor[T]) (value uint32, completed bool, err error) {
	if h.Fallback == nil ||
		(f.Len() != 0 && (h.Read == nil || h.Send == nil || h.MarkHandled == nil)) {
		return 0, false, ErrManagerFilterHooks
	}
	if f.Len() == 0 {
		return managerFilterFallback(h)
	}
	consume := false
	var absent T
	for i := 0; i < len(f.records); i++ {
		live, before := managerFilterCurrent(h)
		if before != nil || !live {
			return value, false, before
		}
		input, readErr := h.Read()
		if readErr != nil {
			return value, false, readErr
		}
		slot := &f.records[i]
		if !slot.Matches(target, input) || slot.Receiver == absent ||
			(input.Event == h.OnFilterEvent && slot.Receiver == target) {
			continue
		}
		consume = slot.Flags&ManagerFilterConsume != 0
		reply, stop, live, callErr := f.call(slot, h)
		value = reply.Value
		if reply.Handled && live && callErr == nil {
			consume = true
		}
		var cleanupErr error
		if reply.Cleanup != nil {
			cleanupErr = reply.Cleanup()
		}
		afterLive, afterErr := managerFilterCurrent(h)
		err = errors.Join(callErr, cleanupErr, afterErr)
		if err != nil || !live || !afterLive {
			return value, false, err
		}
		if stop {
			break
		}
	}
	if consume {
		return value, true, nil
	}
	return managerFilterFallback(h)
}
