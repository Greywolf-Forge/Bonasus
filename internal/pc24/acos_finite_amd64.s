// SPDX-License-Identifier: MIT
#include "textflag.h"



TEXT ·AcosFinite32(SB),NOSPLIT,$56-12
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF w+0(FP),F0
#include "ciacos_finite_amd64.h"
	FMOVFP F0,angle+8(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
