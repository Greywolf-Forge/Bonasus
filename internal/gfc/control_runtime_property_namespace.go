package gfc

type controlRuntimePropertyNamespaceSet interface {
	RuntimePropertyNamespaceEnd8() (uint32, error)
	RuntimePropertyNamespaceBegin4() (uint32, error)
	ReadRuntimePropertyNamespaceWORD(address uint32) (uint16, error)
}

type controlRuntimePropertyNamespaceNeedle interface {
	ReadRuntimePropertyNamespaceNeedleWORD() (uint16, error)
}
type controlRuntimePropertyNamespaceLocalWORD uint16

func (w controlRuntimePropertyNamespaceLocalWORD) ReadRuntimePropertyNamespaceNeedleWORD() (uint16, error) {
	return uint16(w), nil
}

func lowerBoundControlRuntimePropertyNamespace(set controlRuntimePropertyNamespaceSet, begin, end uint32, needle controlRuntimePropertyNamespaceNeedle) (uint32, error) {
	count := int32(end-begin) >> 1
	position := begin
	if count <= 0 {
		return position, nil
	}
	if set == nil || needle == nil {
		return 0, errControlRuntimePropertyMetadata
	}
	value, err := needle.ReadRuntimePropertyNamespaceNeedleWORD()
	if err != nil {
		return 0, err
	}
	for count > 0 {
		half := count / 2
		middle := position + uint32(half)*2
		current, err := set.ReadRuntimePropertyNamespaceWORD(middle)
		if err != nil {
			return 0, err
		}
		if current < value {
			position = middle + 2
			count = count - half - 1
		} else {
			count = half
		}
	}
	return position, nil
}

func queryControlRuntimePropertyNamespace(host controlRuntimePropertyRegistryHost, property, namespace uint16) (uint8, error) {
	record, err := readControlRuntimePropertyRecord(host, property)
	if err != nil {
		return 0, err
	}
	set, err := record.RuntimePropertyNamespace10()
	if err != nil || set == nil {
		return 0, err
	}
	end, err := set.RuntimePropertyNamespaceEnd8()
	if err != nil {
		return 0, err
	}
	begin, err := set.RuntimePropertyNamespaceBegin4()
	if err != nil {
		return 0, err
	}
	needle := controlRuntimePropertyNamespaceLocalWORD(namespace)
	position, err := lowerBoundControlRuntimePropertyNamespace(set, begin, end, needle)
	if err != nil || position == end {
		return 0, err
	}
	value, err := needle.ReadRuntimePropertyNamespaceNeedleWORD()
	if err != nil {
		return 0, err
	}
	found, err := set.ReadRuntimePropertyNamespaceWORD(position)
	if err != nil {
		return 0, err
	}
	if value < found {
		return 0, nil
	}
	return 1, nil
}
