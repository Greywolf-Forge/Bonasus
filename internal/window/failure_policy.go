// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/presentationdiag"

type FailurePolicy = presentationdiag.Policy

const (
	Strict  = presentationdiag.Strict
	Degrade = presentationdiag.Degrade
)

func ParseFailurePolicy(value string) (FailurePolicy, error) {
	return presentationdiag.ParsePolicy(value)
}
