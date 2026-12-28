// SPDX-License-Identifier: MIT
#include "textflag.h"

TEXT ·RoundCameraMaximum(SB),NOSPLIT,$32-28
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF right+4(FP),F0
	FSUBF left+0(FP),F0
	FMOVF top+8(FP),F0
	FSUBF bottom+12(FP),F0
	BYTE $0xd9; BYTE $0xc0
	BYTE $0xd8; BYTE $0xc9
	BYTE $0xd9; BYTE $0xc2
	BYTE $0xd8; BYTE $0xcb
	BYTE $0xde; BYTE $0xc1
	BYTE $0xd9; BYTE $0xfa
	BYTE $0xdd; BYTE $0xda
	BYTE $0xdd; BYTE $0xd8
	FMULF ·diagonalFieldHalf32(SB),F0
	BYTE $0xd9; BYTE $0xe8
	FPATAN
	BYTE $0xdc; BYTE $0xc0
	FMULD ·diagonalFieldDegrees64(SB),F0
	FMULF fader+16(FP),F0
	FMULF ·diagonalFieldHalf32(SB),F0
	FMULD ·diagonalLensDegrees64(SB),F0
	BYTE $0xd9; BYTE $0xf2
	BYTE $0xdd; BYTE $0xd8
	FDIVRF radius+20(FP),F0
	FMOVFP F0,ret+24(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
