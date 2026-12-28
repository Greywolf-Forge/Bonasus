// SPDX-License-Identifier: MIT
#include "textflag.h"

TEXT ·MulInt32F32(SB),NOSPLIT,$40-12
 BYTE $0xd9; BYTE $0x34; BYTE $0x24
 MOVW $0x007f,28(SP)
 FLDCW 28(SP)
 MOVL integer+0(FP),AX
 MOVL AX,32(SP)
 BYTE $0xdb; BYTE $0x44; BYTE $0x24; BYTE $0x20
 FMULF factor+4(FP),F0
 FMOVFP F0,ret+8(FP)
 BYTE $0xd9; BYTE $0x24; BYTE $0x24
 RET

TEXT ·AtanRatioMul2(SB),NOSPLIT,$32-20
 BYTE $0xd9; BYTE $0x34; BYTE $0x24
 MOVW $0x007f,28(SP)
 FLDCW 28(SP)
 FMOVF numerator+0(FP),F0
 FDIVF denominator+4(FP),F0
 BYTE $0xd9; BYTE $0xe8
 FPATAN
 FMULF firstScale+8(FP),F0
 FMULF secondScale+12(FP),F0
 FMOVFP F0,ret+16(FP)
 BYTE $0xd9; BYTE $0x24; BYTE $0x24
 RET
