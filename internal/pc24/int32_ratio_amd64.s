// SPDX-License-Identifier: MIT
#include "textflag.h"

DATA ·signedRatioOne32+0(SB)/4,$0x3f800000
GLOBL ·signedRatioOne32(SB),RODATA|NOPTR,$4

TEXT ·Int32Ratio(SB),NOSPLIT,$40-12
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	MOVL numerator+0(FP),AX
	MOVL AX,32(SP)
	MOVL denominator+4(FP),AX
	MOVL AX,36(SP)
	BYTE $0xdb; BYTE $0x44; BYTE $0x24; BYTE $0x20
	BYTE $0xda; BYTE $0x74; BYTE $0x24; BYTE $0x24
	FMOVFP F0,ret+8(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET

TEXT ·OneMinusInt32Ratio(SB),NOSPLIT,$40-12
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	MOVL numerator+0(FP),AX
	MOVL AX,32(SP)
	MOVL denominator+4(FP),AX
	MOVL AX,36(SP)
	BYTE $0xdb; BYTE $0x44; BYTE $0x24; BYTE $0x20
	BYTE $0xda; BYTE $0x74; BYTE $0x24; BYTE $0x24
	FSUBRF ·signedRatioOne32(SB),F0
	FMOVFP F0,ret+8(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
