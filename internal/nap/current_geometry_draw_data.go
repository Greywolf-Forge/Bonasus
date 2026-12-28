// SPDX-License-Identifier: MIT
package nap

import "errors"

var ErrCurrentGeometryDrawRetired = errors.New("CURRENT GeometryData draw passed its renderer retirement")

type CurrentGeometryDataDrawBorrow struct{ data *CurrentGeometryData }

func (d *CurrentGeometryData) DrawBorrow() (CurrentGeometryDataDrawBorrow, error) {
	physical := d
	if d != nil && d.snapshot {
		physical = d.rendererSource
	}
	borrow := CurrentGeometryDataDrawBorrow{data: physical}
	if err := borrow.Admit(); err != nil {
		return CurrentGeometryDataDrawBorrow{}, err
	}
	return borrow, nil
}

func (b CurrentGeometryDataDrawBorrow) IsNull() bool { return b.data == nil }
func (b CurrentGeometryDataDrawBorrow) SameOwner(other CurrentGeometryDataDrawBorrow) bool {
	return b.data != nil && b.data == other.data
}

func (b CurrentGeometryDataDrawBorrow) NamesPhysicalData(data *CurrentGeometryData) bool {
	return data != nil && !data.snapshot && b.data == data
}

func (b CurrentGeometryDataDrawBorrow) Admit() error {
	if b.data == nil || b.data.current == nil || b.data.snapshot {
		return unsupportedCurrent("Geometry draw borrow lacks its physical Data constructor")
	}
	if b.data.current.rendererDrawClosed.Load() {
		return ErrCurrentGeometryDrawRetired
	}
	return nil
}

func (b CurrentGeometryDataDrawBorrow) RendererData() (GeometryResident, error) {
	if b.data == nil {
		return nil, b.Admit()
	}
	b.data.lockRendererData()
	defer b.data.unlockRendererData()
	if err := b.Admit(); err != nil {
		return nil, err
	}
	return b.data.resident, nil
}

func (b CurrentGeometryDataDrawBorrow) AttachType1RendererData(resident GeometryResident) error {
	if b.data == nil {
		return b.Admit()
	}
	b.data.lockRendererData()
	defer b.data.unlockRendererData()
	return b.attachType1RendererDataLocked(resident)
}

func (b CurrentGeometryDataDrawBorrow) attachType1RendererDataLocked(resident GeometryResident) error {
	if err := b.Admit(); err != nil {
		return err
	}
	if resident == nil || b.data.resident != nil {
		return unsupportedCurrent("Type1 Geometry attach requires its actual cold Data+3C and descriptor")
	}
	b.data.resident = resident
	b.data.current.rendererType1 = true
	return nil
}

func (b CurrentGeometryDataDrawBorrow) AttachType2RendererData(resident GeometryResident) error {
	if b.data == nil {
		return b.Admit()
	}
	b.data.lockRendererData()
	defer b.data.unlockRendererData()
	if err := b.Admit(); err != nil {
		return err
	}
	if resident == nil || b.data.resident != nil {
		return unsupportedCurrent("Geometry renderer attach requires its actual cold +3C and descriptor")
	}
	b.data.resident = resident
	b.data.current.rendererType2 = true
	return nil
}

func (d *CurrentGeometryData) RendererDataForRetirement() (GeometryResident, error) {
	if err := d.CheckRendererRetirement(); err != nil {
		return nil, err
	}
	d.lockRendererData()
	defer d.unlockRendererData()
	d.current.rendererDrawClosed.Store(true)
	return d.resident, nil
}

func (d *CurrentGeometryData) ClearType1RendererDataAfterRetirement() error {
	if err := d.CheckRendererRetirement(); err != nil {
		return err
	}
	if !d.current.rendererType1 {
		return unsupportedCurrent("Type1 Geometry clear lacks its actual descriptor classification")
	}
	return d.clearRendererDataAtRetirement()
}

func (d *CurrentGeometryData) ClearRendererDataAfterRetirement() error {
	if err := d.CheckRendererRetirement(); err != nil {
		return err
	}
	return d.clearRendererDataAtRetirement()
}

func (d *CurrentGeometryData) clearRendererDataAtRetirement() error {
	if !d.current.rendererDrawClosed.Load() {
		return unsupportedCurrent("Geometry renderer clear has not reached its actual +9C endpoint")
	}
	resident := d.Resident()

	if resident != nil && resident.GeometryReady() {
		return unsupportedCurrent("Geometry renderer clear still has a live backend allocation")
	}
	d.setRendererData(nil)
	return nil
}

func (d *CurrentGeometryData) finishRendererDataRetirement() error {
	d.lockRendererData()
	defer d.unlockRendererData()
	d.current.rendererDrawClosed.Store(true)

	_, skinType2 := d.resident.(SkinCPUStreamResident)
	if d.resident != nil && (d.current.rendererType2 || skinType2) {
		return unsupportedCurrent("Type2 Geometry retirement left Data+3C attached")
	}
	if d.resident != nil && d.current.commonContour {
		return unsupportedCurrent("common contour Type1 retirement left Data+3C attached")
	}
	if d.resident != nil && d.current.rendererContourType1 {
		return unsupportedCurrent("contour Type1 retirement left Data+3C attached")
	}
	if d.resident != nil && d.current.rendererType1 {
		return unsupportedCurrent("Type1 Geometry retirement left Data+3C attached")
	}
	return nil
}
