// SPDX-License-Identifier: MIT

#include "textflag.h"

DATA ·globePi64+0(SB)/8,$0x400921fb54442d18
GLOBL ·globePi64(SB),RODATA,$8
DATA ·globeTwoPi64+0(SB)/8,$0x401921fb54442d18
GLOBL ·globeTwoPi64(SB),RODATA,$8
DATA ·globeHalf64+0(SB)/8,$0x3fe0000000000000
GLOBL ·globeHalf64(SB),RODATA,$8
DATA ·globeOne64+0(SB)/8,$0x3ff0000000000000
GLOBL ·globeOne64(SB),RODATA,$8

TEXT ·GlobeChordRadius(SB),NOSPLIT,$32-20
 BYTE $0xd9; BYTE $0x34; BYTE $0x24
 MOVW $0x007f,28(SP)
 FLDCW 28(SP)
 FMOVF angle+0(FP),F0
 FDIVRD ·globeTwoPi64(SB),F0
 FDIVRD ·globePi64(SB),F0
 FSIN
 FDIVRD ·globeOne64(SB),F0
 FMULF spacing+4(FP),F0
 FMULD ·globeHalf64(SB),F0
 FMULD aspect+8(FP),F0
 FMOVFP F0,ret+16(FP)
 BYTE $0xd9; BYTE $0x24; BYTE $0x24
 RET

TEXT ·globeSineRowSum(SB),NOSPLIT,$40-16
 BYTE $0xd9; BYTE $0x34; BYTE $0x24
 MOVW $0x007f,28(SP)
 FLDCW 28(SP)
 MOVL count+0(FP),AX
 MOVL AX,32(SP)
 BYTE $0xdb; BYTE $0x44; BYTE $0x24; BYTE $0x20
 FMOVF angle+4(FP),F0
 FMULD ·globeHalf64(SB),F0
 BYTE $0xd9; BYTE $0xc1
 FADDD ·globeOne64(SB),F0
 FMULF angle+4(FP),F0
 FMULD ·globeHalf64(SB),F0
 FSIN
 FMOVF angle+4(FP),F0
 BYTE $0xd8; BYTE $0xcb
 FMULD ·globeHalf64(SB),F0
 FSIN
 BYTE $0xde; BYTE $0xc9
 BYTE $0xd9; BYTE $0xc9
 FSIN
 BYTE $0xde; BYTE $0xf9
 BYTE $0xdd; BYTE $0xd9
 FMOVDP F0,ret+8(FP)
 BYTE $0xd9; BYTE $0x24; BYTE $0x24
 RET
