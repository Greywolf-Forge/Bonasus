package gfc

import "errors"

var (
	ErrControlMessageMapAdapter = errors.New("Control message map has no admitted physical adapter")
	ErrControlMessageMapProfile = errors.New("Control message map is outside the admitted synchronous profile")
)

type ControlMessageMap struct {
	Flags        uint32
	Pattern      ControlPendingLocalMessage
	Output       ControlPendingLocalMessage
	Path         string
	CachedTarget ControlMessageMapTarget
}

type ControlMessageMapTarget interface {
	Retain() error
	Release() error
	SendControlMessage(*ControlPendingLocalMessage) (uint32, error)
}

type ControlMessageMapsHost interface {
	Current() (bool, error)
	MessageMapCount() int
	MessageMapAt(int) *ControlMessageMap
	ResolveMessageMapTarget(path string) (ControlMessageMapTarget, error)
	RetainMessageMapPayload(uint32) error
	ReleasePendingLocalPayload(uint32) error
}

type ControlMessageMapResult struct {
	Matched   bool
	Consumed  bool
	Invoked   bool
	Completed bool
}

func ApplyControlMessageMaps(host ControlMessageMapsHost, incoming *ControlPendingLocalMessage) (result ControlMessageMapResult, err error) {
	if host == nil || incoming == nil {
		return result, ErrControlMessageMapAdapter
	}
	live, err := host.Current()
	if err != nil || !live {
		return result, err
	}
	defer func() {
		live, after := host.Current()
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()

	count := host.MessageMapCount()
	if count < 0 {
		return result, ErrControlMessageMapAdapter
	}
	for index := 0; index < count; index++ {
		record := host.MessageMapAt(index)
		if record == nil {
			return result, ErrControlMessageMapAdapter
		}
		flags := record.Flags
		if err = controlMessageMapProfile(record, flags); err != nil {
			return result, err
		}
		if !controlMessageMapMatches(record, flags, incoming) {
			continue
		}
		result.Matched = true
		result.Consumed = flags&0x00400000 != 0
		err = applyControlMessageMap(host, record, index, count, flags, incoming, &result)
		result.Completed = err == nil
		return result, err
	}
	result.Completed = true
	return result, nil
}

func controlMessageMapProfile(record *ControlMessageMap, flags uint32) error {
	switch flags {
	case 0x0447eb1a:
		return nil
	case 0x00000b00:
		if record.Output.Flags == 4 {
			return nil
		}
	case 0x04000002, 0x0c400000:
		if record.Output.Flags == 0 {
			return nil
		}
	}
	return ErrControlMessageMapProfile
}

func controlMessageMapMatches(record *ControlMessageMap, flags uint32, incoming *ControlPendingLocalMessage) bool {
	if incoming.Event != record.Pattern.Event {
		return false
	}
	for i := range incoming.P {
		if flags&(uint32(0x04000000)<<uint(i)) != 0 && incoming.P[i] != record.Pattern.P[i] {
			return false
		}
	}
	return true
}

func applyControlMessageMap(host ControlMessageMapsHost, record *ControlMessageMap, index, count int, flags uint32, incoming *ControlPendingLocalMessage, result *ControlMessageMapResult) (err error) {

	var outgoing ControlPendingLocalMessage
	var target ControlMessageMapTarget
	localHeld, cacheUnpublished, temporaryCache := false, false, false
	defer func() {

		if temporaryCache {
			present, membershipErr := controlMessageMapPresent(host, record, index, count)
			err = errors.Join(err, membershipErr)
			if present {
				current := record.CachedTarget
				if current != nil {
					err = errors.Join(err, current.Release())
				}
				record.CachedTarget = nil
			}
		}

		if cacheUnpublished {
			err = errors.Join(err, target.Release())
		}
		if localHeld {
			err = errors.Join(err, target.Release())
		}

		if outgoing.Flags&0x24924 != 0 {
			err = errors.Join(err, releaseControlPendingLocalPayloads(host, &outgoing))
		}
	}()

	target = record.CachedTarget
	if target != nil {
		if err = target.Retain(); err != nil {
			return err
		}
		localHeld = true
	} else {
		target, err = host.ResolveMessageMapTarget(record.Path)
		if err != nil || target == nil {
			return err
		}
		if err = target.Retain(); err != nil {
			return err
		}
		localHeld = true
		if err = target.Retain(); err != nil {
			return err
		}
		cacheUnpublished = true

		if old := record.CachedTarget; old != nil {
			releaseErr := old.Release()
			record.CachedTarget = nil
			if releaseErr != nil {
				return releaseErr
			}
		}
		record.CachedTarget = target
		cacheUnpublished, temporaryCache = false, true
	}

	if flags&0x001c0000 == 0x00040000 {
		outgoing.Event = incoming.Event
	} else {
		outgoing.Event = record.Output.Event
	}
	for i := range outgoing.P {
		source, sourceIndex := &record.Output, i
		if selector := (flags >> uint(3*i)) & 7; selector != 0 {
			source, sourceIndex = incoming, int(selector-2)
		}
		shift := uint(3 * i)
		tag := (source.Flags >> uint(3*sourceIndex)) & 7
		value := source.P[sourceIndex]
		outgoing.P[i] = value
		outgoing.Flags |= tag << shift
		if tag == 4 && value != 0 {
			if err = host.RetainMessageMapPayload(value); err != nil {

				outgoing.Flags &^= uint32(7) << shift
				return err
			}
		}
	}

	result.Invoked = true
	_, err = target.SendControlMessage(&outgoing)
	count = host.MessageMapCount()
	if count < 0 {
		err = errors.Join(err, ErrControlMessageMapAdapter)
	}
	if outgoing.Flags&0x00100000 != 0 {
		incoming.Flags |= 0x00100000
		result.Consumed = true
	}
	return err
}

func controlMessageMapPresent(host ControlMessageMapsHost, record *ControlMessageMap, index, count int) (bool, error) {
	if count < 0 {
		return false, ErrControlMessageMapAdapter
	}
	if index < count && host.MessageMapAt(index) == record {
		return true, nil
	}
	for i := 0; i < count; i++ {
		if host.MessageMapAt(i) == record {
			return true, nil
		}
	}
	return false, nil
}
