package save

import (
	"errors"
	"fmt"
)

type InitLayout struct {
	MapFlagSince uint32
	LastVersion  uint32
	ModuleNames  bool
}

func (l InitLayout) AdmitAllocations(b []byte) error {
	r := NewReader(b)
	version, err := r.Word()
	if err != nil {
		return err
	}
	if l.LastVersion != 0 && version > l.LastVersion {
		return fmt.Errorf("unsupported InitCore version %d (maximum %d)", version, l.LastVersion)
	}
	if l.ModuleNames {
		n, err := r.Word()
		if err != nil {
			return err
		}
		if int32(n) < 0 || uint64(n)*4 > uint64(r.Left()) {
			return errors.New("invalid module name count")
		}
		for i := uint32(0); i < n; i++ {
			if _, err := r.StringBytes(false); err != nil {
				return fmt.Errorf("module name %d: %w", i, err)
			}
		}
	}
	if _, err := r.Word(); err != nil {
		return err
	}
	for i := 0; i < 4; i++ {
		if _, err := r.StringBytes(true); err != nil {
			return err
		}
	}
	var flags uint64 = 1
	if l.MapFlagSince != 0 && version >= l.MapFlagSince {
		flags++
	}
	if _, err := r.Take(flags + 7*4); err != nil {
		return err
	}
	options, err := r.Word()
	if err != nil {
		return err
	}
	if _, err := r.Word(); err != nil {
		return err
	}
	if int32(options) < 0 {
		return errors.New("negative custom map option count")
	}
	if _, err := r.Take(uint64(options) * 4); err != nil {
		return fmt.Errorf("custom map option extent: %w", err)
	}
	victories, err := r.Word()
	if err != nil {
		return err
	}
	if int32(victories) < 0 {
		return errors.New("negative victory count")
	}
	if _, err := r.Take(uint64(victories)); err != nil {
		return fmt.Errorf("victory extent: %w", err)
	}
	return nil
}
