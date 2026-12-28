// SPDX-License-Identifier: MIT
#include "textflag.h"

DATA ·diagonalLensHalf32+0(SB)/4,$0x3f000000
GLOBL ·diagonalLensHalf32(SB),RODATA|NOPTR,$4
DATA ·diagonalLensDegrees64+0(SB)/8,$0x3f91df46a2529d39
GLOBL ·diagonalLensDegrees64(SB),RODATA|NOPTR,$8

TEXT ·DiagonalLensExtents(SB),NOSPLIT,$32-16
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF fov+0(FP),F0
	FMULF ·diagonalLensHalf32(SB),F0
	FMULD ·diagonalLensDegrees64(SB),F0
	BYTE $0xd9; BYTE $0xf2
	BYTE $0xdd; BYTE $0xd8
	BYTE $0xd9; BYTE $0xe8
	FDIVF aspect+4(FP),F0
	BYTE $0xd9; BYTE $0xe8
	BYTE $0xd9; BYTE $0xf3
	BYTE $0xd9; BYTE $0xc0
	BYTE $0xd9; BYTE $0xff
	BYTE $0xd8; BYTE $0xca
	FMOVFP F0,halfX+8(FP)
	BYTE $0xd9; BYTE $0xfe
	BYTE $0xd8; BYTE $0xc9
	FMOVFP F0,halfY+12(FP)
	BYTE $0xdd; BYTE $0xd8
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET

TEXT ·DegreesToRadians(SB),NOSPLIT,$32-12
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF degrees+0(FP),F0
	FMULD ·diagonalLensDegrees64(SB),F0
	FMOVFP F0,ret+8(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
