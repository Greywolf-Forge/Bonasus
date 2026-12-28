//go:build amd64

// SPDX-License-Identifier: MIT
#include "textflag.h"



TEXT ·d3dxReciprocalSSE(SB),NOSPLIT,$0-8
	MOVQ value+0(FP), AX
	MOVSS (AX), X0
	RCPSS X0, X0
	MOVSS X0, (AX)
	RET
