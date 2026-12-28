// SPDX-License-Identifier: MIT
#include "textflag.h"



TEXT ·RotateAddXY(SB),NOSPLIT,$40-32
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	CMPB wide+20(FP),$0
	JE ready
	MOVW $0x027f,28(SP)
ready:
	FLDCW 28(SP)
	FMOVF angle+16(FP),F0
	BYTE $0xd9; BYTE $0xfe
	FMOVF angle+16(FP),F0
	BYTE $0xd9; BYTE $0xff
	FMOVF x+0(FP),F0
	BYTE $0xd8; BYTE $0xc9
	BYTE $0xd9; BYTE $0xc2
	FMULF y+4(FP),F0
	BYTE $0xde; BYTE $0xc1
	FMOVFP F0,32(SP)
	FMULF y+4(FP),F0
	BYTE $0xd9; BYTE $0xc9
	FMULF x+0(FP),F0
	BYTE $0xde; BYTE $0xe9
	FMOVF ox+8(FP),F0
	FADDF 32(SP),F0
	FMOVFP F0,rx+24(FP)
	FADDF oy+12(FP),F0
	FMOVFP F0,ry+28(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
