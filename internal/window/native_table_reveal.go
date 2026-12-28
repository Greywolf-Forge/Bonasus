//go:build libgodot && linux && amd64 && cgo

package window

import "errors"

func (d *nativeTable) EnsureRow(row int32) (bool, error) {
	if _, err := d.current(); err != nil {
		return false, err
	}
	st := d.view.scrollState
	if st == nil || d.view.dirty || d.view.refreshing || !d.scrollPresentation.ready {
		return false, errors.New("native Table ensure-row requires its current settled source layout")
	}
	next, changed, err := st.rows.EnsureRow(st.position, row)
	if err != nil || !changed {
		return false, err
	}

	r := d.scrollPresentation.rangeState
	if err = r.SetValue(next.Offset); err != nil {
		return false, err
	}
	if err = st.publishRange(r, next); err != nil {
		return false, err
	}
	return true, nil
}
