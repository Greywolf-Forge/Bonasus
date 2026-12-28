package gfc

import "errors"

var errControlRuntimePropertyMetadata = errors.New("Control property metadata requires the existing live registry, descriptor and namespace storage")

type controlRuntimePropertyRegistryHost interface {
	RuntimePropertyRegistry() (controlRuntimePropertyRegistryRoot, error)
}
type controlRuntimePropertyRegistryRoot interface {
	RuntimePropertyDirectory0() (controlRuntimePropertyRegistryDirectory, error)
}
type controlRuntimePropertyRegistryDirectory interface {
	RuntimePropertyPage(index uint32) (controlRuntimePropertyRegistryPage, error)
}
type controlRuntimePropertyRegistryPage interface {
	RuntimePropertyRecord20(byteOffset uint32) (controlRuntimePropertyRegistryRecord, error)
}
type controlRuntimePropertyRegistryRecord interface {
	RuntimePropertyType0C() (controlRuntimePropertyType, error)
	RuntimePropertyNamespace10() (controlRuntimePropertyNamespaceSet, error)
}

type controlRuntimePropertyType interface {
	RuntimePropertyTypeTag0() (uint8, error)
	RuntimePropertyTypeCount4() (uint32, error)
	RuntimePropertyTypeElement8() (controlRuntimePropertyType, error)
	RuntimePropertyTypeDescriptor4() (controlRuntimePropertyTypeDescriptor, error)
}
type controlRuntimePropertyTypeDescriptor interface {
	RuntimePropertyTypeRecord10() (controlRuntimePropertyTypeRecord, error)
}
type controlRuntimePropertyTypeRecord interface {
	RuntimePropertyTypeWord0() (uint32, error)
}
type controlRuntimePropertyTypeSizeHost interface {
	controlRuntimePropertyRegistryHost

	RuntimePropertyTypeSizeTableDWORD(index uint32) (uint32, error)
}

func readControlRuntimePropertyRecord(host controlRuntimePropertyRegistryHost, property uint16) (controlRuntimePropertyRegistryRecord, error) {
	if host == nil {
		return nil, errControlRuntimePropertyMetadata
	}
	root, err := host.RuntimePropertyRegistry()
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errControlRuntimePropertyMetadata
	}
	directory, err := root.RuntimePropertyDirectory0()
	if err != nil {
		return nil, err
	}
	if directory == nil {
		return nil, errControlRuntimePropertyMetadata
	}
	page, err := directory.RuntimePropertyPage(uint32(property) >> 9)
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, errControlRuntimePropertyMetadata
	}
	record, err := page.RuntimePropertyRecord20((uint32(property) & 0x1ff) * 20)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, errControlRuntimePropertyMetadata
	}
	return record, nil
}

func queryControlRuntimePropertyTypeSize(host controlRuntimePropertyTypeSizeHost, property uint16) (uint32, error) {
	record, err := readControlRuntimePropertyRecord(host, property)
	if err != nil {
		return 0, err
	}
	node, err := record.RuntimePropertyType0C()
	if err != nil || node == nil {
		return 0, err
	}
	return sizeControlRuntimePropertyType(host, node)
}

func sizeControlRuntimePropertyType(host controlRuntimePropertyTypeSizeHost, node controlRuntimePropertyType) (uint32, error) {
	if host == nil || node == nil {
		return 0, errControlRuntimePropertyMetadata
	}
	raw, err := node.RuntimePropertyTypeTag0()
	if err != nil {
		return 0, err
	}
	tag := uint32(raw & 0x7f)
	if tag <= 0x17 && tag != 0x0f {
		return host.RuntimePropertyTypeSizeTableDWORD(tag)
	}
	if tag == 0x0f {
		element, err := node.RuntimePropertyTypeElement8()
		if err != nil {
			return 0, err
		}
		size, err := sizeControlRuntimePropertyType(host, element)
		if err != nil {
			return 0, err
		}
		count, err := node.RuntimePropertyTypeCount4()
		if err != nil {
			return 0, err
		}
		return size * count, nil
	}
	if tag != 0x18 {
		return 0, nil
	}
	descriptor, err := node.RuntimePropertyTypeDescriptor4()
	if err != nil {
		return 0, err
	}
	if descriptor == nil {
		return 0, errControlRuntimePropertyMetadata
	}
	record, err := descriptor.RuntimePropertyTypeRecord10()
	if err != nil || record == nil {
		return 0, err
	}
	word, err := record.RuntimePropertyTypeWord0()
	return word & 0x07ffffff, err
}
