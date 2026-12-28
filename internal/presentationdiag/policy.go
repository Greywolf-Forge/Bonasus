// SPDX-License-Identifier: MIT
package presentationdiag

import "fmt"

type Policy uint8

const (
	Strict Policy = iota
	Degrade
)

func (p Policy) Validate() error {
	if p != Strict && p != Degrade {
		return fmt.Errorf("invalid presentation failure policy %d", p)
	}
	return nil
}

func (p Policy) String() string {
	switch p {
	case Strict:
		return "strict"
	case Degrade:
		return "degrade"
	default:
		return fmt.Sprintf("invalid(%d)", p)
	}
}

func ParsePolicy(value string) (Policy, error) {
	switch value {
	case "strict":
		return Strict, nil
	case "degrade":
		return Degrade, nil
	default:
		return Strict, fmt.Errorf("unknown presentation failure policy %q", value)
	}
}
