// SPDX-License-Identifier: MIT
#include "textflag.h"

TEXT ·SinCos(SB),NOSPLIT,$32-16
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVD angle+0(FP),F0
	BYTE $0xd9; BYTE $0xfb
	FMOVFP F0,cos+12(FP)
	FMOVFP F0,sin+8(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
