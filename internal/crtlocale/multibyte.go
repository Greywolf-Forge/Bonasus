// SPDX-License-Identifier: MIT
package crtlocale

import "bonasusx5/internal/fstring"

func (p *Process) BorrowMultibyteConversionState() (fstring.MultibyteConversionState, error) {
	thread, err := p.CurrentThread()
	if err != nil {
		return nil, err
	}
	return thread.BorrowMultibyteConversionState()
}
