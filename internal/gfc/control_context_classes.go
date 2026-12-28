package gfc

func RegisterControlContextClasses(properties *PropertyIDs) error {
	if properties == nil {
		return ErrPropertyIDOwner
	}
	type base struct {
		name   string
		offset uint32
	}
	declarations := []struct {
		name  string
		bases []base
	}{
		{"GInterface", nil},
		{"GObject", []base{{"GInterface", 0}}},
		{"GFolderObject", []base{{"GObject", 0}}},
		{"GAliasObject", []base{{"GObject", 0}}},
		{"GMessageTarget", []base{{"GObject", 0}}},
		{"GPropertyInterface", []base{{"GInterface", 0}}},
		{"GCtrlContainer", []base{{"GPropertyInterface", 0}}},
		{"GCtrl", []base{{"GMessageTarget", 0}, {"GCtrlContainer", 0x24}}},
		{"GFormCtrl", []base{{"GCtrl", 0}}},
		{"CvGSurfaceCtrl", []base{{"GFormCtrl", 0}}},
		{"GWindowCtrl", []base{{"GCtrl", 0}}},
		{"CvGInterfaceScreenWindow", []base{{"GWindowCtrl", 0}}},
		{"GTableCtrl", []base{{"GCtrl", 0}}},
		{"SimpleTableCtrl", []base{{"GTableCtrl", 0}}},
		{"CvTableCtrl", []base{{"SimpleTableCtrl", 0}}},
		{"SimpleListCtrl", []base{{"GTableCtrl", 0}}},
		{"GMessageTargetList", []base{{"GInterface", 0}}},
		{"GMessageSource", []base{{"GMessageTarget", 0}, {"GMessageTargetList", 0x24}}},
		{"GAcquireInterface", []base{{"GInterface", 0}}},
		{"GWaitable", []base{{"GInterface", 0}}},
		{"GMessageQueue", []base{{"GMessageSource", 0}, {"GAcquireInterface", 0x38}, {"GWaitable", 0x3c}}},
		{"GCtrlManager", []base{{"GMessageQueue", 0}, {"GCtrlContainer", 0xbc}}},
	}
	properties.types.init()

	for _, declaration := range declarations {
		if _, err := properties.types.class(declaration.name); err != nil {
			return err
		}
	}

	for _, declaration := range declarations {
		class, ok := properties.LookupClass(declaration.name)
		if !ok {
			return ErrPropertyClassBinding
		}
		if existing := class.bare.class.interfaces; existing != nil {
			if !existing.complete {
				return ErrPropertyClassBinding
			}
			continue
		}
		metadata := &propertyClassMetadata{entries: []propertyClassOffset{{class.bare, 0}}}
		for _, b := range declaration.bases {
			parent, ok := properties.LookupClass(b.name)
			if !ok || parent.bare.class.interfaces == nil || !parent.bare.class.interfaces.complete {
				return ErrPropertyClassBinding
			}
			metadata.bases = append(metadata.bases, propertyClassOffset{parent.bare, b.offset})
			for _, entry := range parent.bare.class.interfaces.entries {
				metadata.entries = append(metadata.entries, propertyClassOffset{entry.class, entry.offset + b.offset})
			}
		}
		metadata.complete = true
		class.bare.class.interfaces = metadata
	}
	return nil
}
