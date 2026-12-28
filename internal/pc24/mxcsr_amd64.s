//go:build amd64

// SPDX-License-Identifier: MIT
#include "textflag.h"

TEXT ·ReadMXCSR(SB),NOSPLIT,$0-4
	STMXCSR raw+0(FP)
	RET
