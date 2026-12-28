// SPDX-License-Identifier: MIT
package lsystem

import "fmt"

func (o *InstanceOwner) EnumerateInstances() ([]*Instance, error) {
	if o == nil || o.pool == nil || o.definition == nil {
		return nil, fmt.Errorf("instance enumeration lacks its constructed owner")
	}
	if o.failure != nil {
		return nil, o.failure
	}

	const maxCount = 0x3fffffff
	work := []*Instance{o.Root}
	if len(o.detached) > maxCount-len(work) {
		return nil, o.fail(fmt.Errorf("instance enumeration work count exceeds native list domain"))
	}
	work = append(work, o.detached...)
	var out []*Instance
	for len(work) != 0 {
		instance := work[0]
		work[0] = nil
		work = work[1:]
		if instance == nil {
			continue
		}
		if err := o.admit(instance); err != nil {
			return nil, err
		}
		if instance.Excluded {
			if len(out) == maxCount {
				return nil, o.fail(fmt.Errorf("instance enumeration output count exceeds native list domain"))
			}
			out = append(out, instance)
			continue
		}
		if len(instance.Children) > maxCount-len(work) {
			return nil, o.fail(fmt.Errorf("instance enumeration work count exceeds native list domain"))
		}
		work = append(work, instance.Children...)
	}
	return out, nil
}
