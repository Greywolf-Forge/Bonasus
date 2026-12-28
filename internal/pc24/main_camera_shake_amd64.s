// SPDX-License-Identifier: MIT
#include "textflag.h"


TEXT ·MainCameraShakeEnvelope(SB),NOSPLIT,$32-20
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF time+0(FP),F0
	FMULF frequency+4(FP),F0
	FSIN
	FMULF amplitude+8(FP),F0
	FMULF time+0(FP),F0
	FMOVFP F0,ret+16(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
