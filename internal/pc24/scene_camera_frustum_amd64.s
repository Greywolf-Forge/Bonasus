// SPDX-License-Identifier: MIT
#include "textflag.h"

DATA ·sceneCameraHalf32+0(SB)/4,$0x3f000000
GLOBL ·sceneCameraHalf32(SB),RODATA|NOPTR,$4
DATA ·sceneCameraDegrees64+0(SB)/8,$0x3f91df46a2529d39
GLOBL ·sceneCameraDegrees64(SB),RODATA|NOPTR,$8



TEXT ·SceneCameraFrustumExtents(SB),NOSPLIT,$48-24
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF diagonalDegrees+0(FP),F0
	FMULF ·sceneCameraHalf32(SB),F0
	FMULD ·sceneCameraDegrees64(SB),F0
	BYTE $0xd9; BYTE $0xf2
	BYTE $0xdd; BYTE $0xd8
	FMOVFP F0,32(SP)
	BYTE $0xd9; BYTE $0xe8
	FDIVF aspect+4(FP),F0
	BYTE $0xd9; BYTE $0xe8
	FPATAN
	FMOVF F0,36(SP)
	BYTE $0xd9; BYTE $0xff
	FMULF 32(SP),F0
	FMOVF 36(SP),F0
	BYTE $0xd9; BYTE $0xfe
	FMULF 32(SP),F0
	BYTE $0xd9; BYTE $0xc1
	BYTE $0xd9; BYTE $0xe0
	FMOVFP F0,left+8(FP)
	BYTE $0xd9; BYTE $0xc9
	FMOVFP F0,right+12(FP)
	FMOVF F0,top+16(FP)
	BYTE $0xd9; BYTE $0xe0
	FMOVFP F0,bottom+20(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
