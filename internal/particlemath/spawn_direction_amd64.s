// SPDX-License-Identifier: MIT
#include "textflag.h"




TEXT ·SpawnDirection(SB),NOSPLIT,$32-28
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVD phi+8(FP),F0
	FMOVF theta+0(FP),F0
	FSIN
	BYTE $0xd9; BYTE $0xc1
	FCOS
	BYTE $0xd8; BYTE $0xc9
	FMOVFP F0,x+16(FP)
	FXCHD F0,F1
	FSIN
	BYTE $0xd8; BYTE $0xc9
	FMOVFP F0,y+20(FP)
	BYTE $0xdd; BYTE $0xd8
	FMOVF theta+0(FP),F0
	FCOS
	FMOVFP F0,z+24(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
