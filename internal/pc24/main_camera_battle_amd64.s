// SPDX-License-Identifier: MIT
#include "textflag.h"




TEXT ·MainCameraBattleDirection(SB),NOSPLIT,$72-20
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	MOVL x+0(FP),AX
	MOVL AX,56(SP)
	MOVL y+4(FP),AX
	MOVL AX,60(SP)
	MOVL z+8(FP),AX
	MOVL AX,64(SP)
	MOVL $0,64(SP)
	FMOVF 64(SP),F0
	FMOVF 60(SP),F0
	FMOVF 56(SP),F0
	BYTE $0xd9; BYTE $0xc0
	BYTE $0xd8; BYTE $0xc9
	BYTE $0xd9; BYTE $0xc2
	BYTE $0xd8; BYTE $0xcb
	BYTE $0xde; BYTE $0xc1
	BYTE $0xd9; BYTE $0xc3
	BYTE $0xd8; BYTE $0xcc
	BYTE $0xde; BYTE $0xc1
	FSQRT
	BYTE $0xdd; BYTE $0xdb
	BYTE $0xdd; BYTE $0xd8
	BYTE $0xdd; BYTE $0xd8
	MOVL $0x358637bd,68(SP)
	BYTE $0xd8; BYTE $0x54; BYTE $0x24; BYTE $0x44
	BYTE $0xdf; BYTE $0xe0
	TESTB $0x41,AH
	JNZ battle_direction_short
	FMOVF ·mainCameraDirectionOne32(SB),F0
	BYTE $0xd8; BYTE $0xf1
	BYTE $0xd9; BYTE $0xc0
	FMULF 56(SP),F0
	FMOVFP F0,56(SP)
	BYTE $0xd9; BYTE $0xc0
	FMULF 60(SP),F0
	FMOVFP F0,60(SP)
	FMULF 64(SP),F0
	FMOVFP F0,64(SP)
	JMP battle_direction_normalized
battle_direction_short:
	BYTE $0xdd; BYTE $0xd8
	FMOVF ·mainCameraDirectionZero32(SB),F0
	MOVL $0,56(SP)
	MOVL $0,60(SP)
	MOVL $0,64(SP)
battle_direction_normalized:
	BYTE $0xdd; BYTE $0xd8
	FMOVF 56(SP),F0
	FADDF 64(SP),F0
	FMULF ·mainCameraDirectionZero32(SB),F0
	FADDF 60(SP),F0
#include "ciacos_finite_amd64.h"
	FMULD ·mainCameraDirectionDegrees64(SB),F0
	FMOVF 60(SP),F0
	FMULF ·mainCameraDirectionZero32(SB),F0
	FSUBRF 56(SP),F0
	MOVL $0,68(SP)
	BYTE $0xd8; BYTE $0x5c; BYTE $0x24; BYTE $0x44
	BYTE $0xdf; BYTE $0xe0
	TESTB $5,AH
	JPS battle_direction_negative
	FMULF ·mainCameraDirectionOne32(SB),F0
	JMP battle_direction_store
battle_direction_negative:
	FMULF ·mainCameraDirectionMinusOne32(SB),F0
battle_direction_store:
	FMOVFP F0,ret+16(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET

DATA ·mainCameraDirectionZero32+0(SB)/4,$0x00000000
GLOBL ·mainCameraDirectionZero32(SB),RODATA,$4
DATA ·mainCameraDirectionOne32+0(SB)/4,$0x3f800000
GLOBL ·mainCameraDirectionOne32(SB),RODATA,$4
DATA ·mainCameraDirectionMinusOne32+0(SB)/4,$0xbf800000
GLOBL ·mainCameraDirectionMinusOne32(SB),RODATA,$4
DATA ·mainCameraDirectionDegrees64+0(SB)/8,$0x404ca5dc1a63c1f8
GLOBL ·mainCameraDirectionDegrees64(SB),RODATA,$8
